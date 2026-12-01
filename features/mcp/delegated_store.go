package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/assurrussa/goadmin/host"
)

// Both execution policies share the namespace/actor/UUID advisory lock. An
// old booking stays reserved when the host changes policy. The old policy's
// status tool may be unavailable, so a cross-policy reservation reports unknown.
func (s actionStore) guardOtherPolicy(
	ctx context.Context, tx ActionTx, actor host.Actor, id string, current OperationPolicy,
) error {
	query := "SELECT EXISTS(SELECT 1 FROM admin_delegated_receipts WHERE namespace=$1 AND actor_admin_id=$2 AND request_id=$3)"
	if current == PolicyDelegated {
		query = "SELECT EXISTS(SELECT 1 FROM admin_confirmed_actions WHERE namespace=$1 AND actor_admin_id=$2 AND request_id=$3)"
	}
	var exists bool
	if err := tx.QueryRow(ctx, query, s.action.Namespace, actor.AdminID, id).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return errActionUnknown
	}
	return nil
}

type delegatedStore struct {
	actionStore
	op *DelegatedOperation
}

type admitOperation func(context.Context) error

func (s delegatedStore) receipt(ctx context.Context, tx ActionTx, actor host.Actor, id string) (actionRequest, error) {
	r := actionRequest{RequestID: id, State: actionSucceeded}
	err := tx.QueryRow(ctx, `SELECT action_key, action_version, input_fingerprint, record_id, record_revision, result
		FROM admin_delegated_receipts WHERE namespace=$1 AND actor_admin_id=$2 AND request_id=$3 AND actor_subject_id=$4`,
		s.action.Namespace, actor.AdminID, id, actor.SubjectID).Scan(
		&r.Key, &r.Version, &r.fingerprint, &r.Snapshot.RecordID, &r.Snapshot.Revision, &r.Result,
	)
	return r, err
}

func (s delegatedStore) execute(
	ctx context.Context, actor host.Actor, id string, input map[string]json.RawMessage, admit admitOperation,
) (actionRequest, error) {
	if actor.AdminID <= 0 || actor.SubjectID == "" || admit == nil {
		return actionRequest{}, errActionUnauthorized
	}
	if !canonicalActionID(id) {
		return actionRequest{}, errActionInvalid
	}
	return s.run(ctx, func(ctx context.Context, tx pgx.Tx) (actionRequest, error) {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", s.lockKey(actor.AdminID, id)); err != nil {
			return actionRequest{}, err
		}
		// Grant/RBAC admission follows any wait behind a competing execution.
		// Already admitted work may commit after an acknowledged revocation.
		if err := admit(ctx); err != nil {
			return actionRequest{}, err
		}
		r, err := s.receipt(ctx, tx, actor, id)
		if err == nil {
			return s.replayReceipt(ctx, tx, actor, r, input)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return actionRequest{}, err
		}
		if err := s.guardOtherPolicy(ctx, tx, actor, id, PolicyDelegated); err != nil {
			return actionRequest{}, err
		}
		return s.apply(ctx, tx, actor, id, input)
	})
}

func (s delegatedStore) replayReceipt(
	ctx context.Context, tx ActionTx, actor host.Actor, r actionRequest, input map[string]json.RawMessage,
) (actionRequest, error) {
	if r.Key != s.action.Key {
		return actionRequest{}, errActionConflict
	}
	if err := s.op.AuthorizeReceipt(ctx, tx, actor, r.Snapshot.RecordID); err != nil {
		return actionRequest{}, err
	}
	_, fingerprint, err := s.normalize(r.Version, input)
	if err != nil || !bytes.Equal(fingerprint[:], r.fingerprint) {
		return actionRequest{}, errActionConflict
	}
	return r, nil
}

func (s delegatedStore) apply(
	ctx context.Context, tx ActionTx, actor host.Actor, id string, input map[string]json.RawMessage,
) (actionRequest, error) {
	if !validActionParameters(s.action.Parameters, input, 0) {
		return actionRequest{}, errActionInvalid
	}
	command, fingerprint, err := s.normalize(s.action.Version, input)
	if err != nil {
		return actionRequest{}, err
	}
	result, err := s.op.Apply(ctx, tx, actor, command, id)
	if err != nil {
		return actionRequest{}, err
	}
	if !validActionText(result.RecordID, 256) || !validActionText(result.Revision, 256) {
		return actionRequest{}, errors.New("mcp: delegated receipt requires record and revision")
	}
	if err := validateActionResult(s.action.ResultFields, result.Fields); err != nil {
		return actionRequest{}, err
	}
	if result.Fields == nil {
		result.Fields = map[string]string{}
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_delegated_receipts
			(namespace,actor_admin_id,request_id,action_key,action_version,input_fingerprint,
			 record_id,record_revision,result,actor_subject_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, s.action.Namespace, actor.AdminID, id, s.action.Key,
		s.action.Version, fingerprint[:], result.RecordID, result.Revision, result.Fields, actor.SubjectID)
	return actionRequest{RequestID: id, State: actionSucceeded, Version: s.action.Version, Result: result.Fields}, err
}

func (s delegatedStore) lookup(ctx context.Context, actor host.Actor, id string, admit admitOperation) (actionRequest, error) {
	if actor.AdminID <= 0 || actor.SubjectID == "" || admit == nil {
		return actionRequest{}, errActionUnauthorized
	}
	if !canonicalActionID(id) {
		return actionRequest{}, errActionInvalid
	}
	return s.run(ctx, func(ctx context.Context, tx pgx.Tx) (actionRequest, error) {
		if err := admit(ctx); err != nil {
			return actionRequest{}, err
		}
		// An ordinary MVCC read does not wait for an in-flight receipt.
		// Absence, wrong operation, and an inaccessible object reveal no outcome.
		r, err := s.receipt(ctx, tx, actor, id)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return actionRequest{}, errActionUnknown
		case err != nil:
			return actionRequest{}, err
		case r.Key != s.action.Key:
			return actionRequest{}, errActionUnknown
		}
		if err := s.op.AuthorizeReceipt(ctx, tx, actor, r.Snapshot.RecordID); err != nil {
			return actionRequest{}, errActionUnknown
		}
		return r, nil
	})
}
