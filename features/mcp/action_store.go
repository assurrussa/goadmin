package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	pgstorage "github.com/assurrussa/outbox/backends/pgsql/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/host"
)

const (
	actionPending      = "pending"
	actionSucceeded    = "succeeded"
	actionDeclined     = "declined"
	actionExpired      = "expired"
	actionConflict     = "conflict"
	actionMaxLifetime  = 15 * time.Minute
	pgLockNotAvailable = "55P03"
)

var (
	errActionInvalid      = errors.New("mcp: invalid action request")
	errActionConflict     = errors.New("mcp: action request UUID already has a different payload")
	errActionNotFound     = ErrActionNotFound
	errActionExpired      = errors.New("mcp: action's original binding ended")
	errActionUnauthorized = errors.New("mcp: action authorization unavailable")
	errActionUnknown      = errors.New("mcp: action outcome unknown")
	errActionTransition   = errors.New("mcp: native session transition in progress")
)

type actionStore struct {
	tx        host.StoragePgsqlTxManager
	action    Action
	transport actionTransport
}

type actionTransport uint8

const (
	actionNative actionTransport = iota
	actionRemote
	actionBrowserReview
)

type actionProposal struct {
	RequestID     string
	Input         map[string]json.RawMessage
	BindingID     string
	ExpiresAt     time.Time
	RemoteGrantID uuid.UUID
}

type actionRequest struct {
	RequestID     string
	OwnerAdminID  int64
	Key           string
	Version       string
	Snapshot      ActionSnapshot
	BindingID     string
	CreatedAt     time.Time
	ExpiresAt     time.Time
	DecidedAt     time.Time
	State         string
	Result        map[string]string
	RemoteGrantID uuid.UUID
	remoteSubject string

	input       json.RawMessage
	fingerprint []byte
}

const actionColumns = `request_id::text, actor_admin_id, action_key, action_version,
	input_fingerprint, normalized_input, record_id, record_revision, review_fields,
	binding_id, created_at, expires_at, decided_at, state, result, remote_grant_id, remote_actor_subject_id`

// The marker keeps Remote rows inaccessible to older native-only binaries
// that ignore the new binding columns. It does not change the shared UUID key.
const remoteActionKeyPrefix = "remote:"

const selectActionRequest = "SELECT " + actionColumns + ` FROM admin_confirmed_actions
	WHERE namespace=$1 AND actor_admin_id=$2 AND request_id=$3`

func scanActionRequest(row pgx.Row) (actionRequest, error) {
	var req actionRequest
	var review []storedReviewField
	var binding pgtype.Text
	var decidedAt pgtype.Timestamptz
	var remoteGrant, remoteSubject pgtype.UUID
	err := row.Scan(
		&req.RequestID, &req.OwnerAdminID, &req.Key, &req.Version, &req.fingerprint,
		&req.input, &req.Snapshot.RecordID, &req.Snapshot.Revision, &review, &binding,
		&req.CreatedAt, &req.ExpiresAt, &decidedAt, &req.State, &req.Result, &remoteGrant, &remoteSubject,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return actionRequest{}, errActionNotFound
	}
	for _, field := range review {
		if field.Change != nil {
			req.Snapshot.Changes = append(req.Snapshot.Changes, ReviewChange{
				Label: field.Label, Before: field.Change.Before, After: field.Change.After,
				TranslateValues: field.Change.TranslateValues,
			})
		} else {
			req.Snapshot.Fields = append(req.Snapshot.Fields, field.ReviewField)
		}
	}
	req.BindingID, req.DecidedAt = binding.String, decidedAt.Time
	req.RemoteGrantID, req.remoteSubject = uuid.UUID(remoteGrant.Bytes), remoteSubject.String()
	return req, err
}

// Keep legacy label/value objects readable in the existing JSON array. A
// change adds presentation data without changing the receipt or action version.
type storedReviewField struct {
	ReviewField
	Change *storedReviewChange `json:"change,omitempty"`
}

type storedReviewChange struct {
	Before          string `json:"before"`
	After           string `json:"after"`
	TranslateValues bool   `json:"translateValues,omitempty"`
}

func storedReview(snapshot ActionSnapshot) []storedReviewField {
	fields := make([]storedReviewField, 0, len(snapshot.Fields)+len(snapshot.Changes))
	for _, field := range snapshot.Fields {
		fields = append(fields, storedReviewField{ReviewField: field})
	}
	for _, change := range snapshot.Changes {
		fields = append(fields, storedReviewField{
			ReviewField: ReviewField{Label: change.Label},
			Change: &storedReviewChange{
				Before: change.Before, After: change.After, TranslateValues: change.TranslateValues,
			},
		})
	}
	return fields
}

func remoteConfirmedStorageKey(key string) string {
	digest := sha256.Sum256([]byte(key))
	return remoteActionKeyPrefix + hex.EncodeToString(digest[:])
}

func (s actionStore) requestKeyMatches(req actionRequest) bool {
	if req.isRemote() {
		return req.Key == remoteConfirmedStorageKey(s.action.Key)
	}
	return req.Key == s.action.Key
}

func (s actionStore) withTransport(transport actionTransport) actionStore {
	s.transport = transport
	return s
}

func (s actionStore) acceptsRequest(actor host.Actor, r actionRequest) bool {
	if !r.isRemote() {
		return s.transport != actionRemote
	}
	return s.transport != actionNative && validRemoteGrantActor(actor) && r.remoteSubject == actor.SubjectID
}

func (req actionRequest) isRemote() bool { return req.RemoteGrantID != uuid.Nil }

func actionRequestID(raw string) (string, error) {
	id := strings.ToLower(strings.TrimSpace(raw))
	var uuid pgtype.UUID
	if len(id) != 36 || uuid.Scan(id) != nil || uuid.Bytes == [16]byte{} || uuid.String() != id {
		return "", errActionInvalid
	}
	return id, nil
}

func (s actionStore) propose(
	ctx context.Context, actor host.Actor, proposal actionProposal, authorize func(context.Context, ActionTx) (time.Time, error),
) (actionRequest, error) {
	if actor.AdminID <= 0 || authorize == nil {
		return actionRequest{}, errActionUnauthorized
	}
	if (s.transport == actionRemote) != (proposal.RemoteGrantID != uuid.Nil) ||
		(s.transport == actionRemote && (!validRemoteGrantActor(actor) || proposal.BindingID != proposal.RemoteGrantID.String())) {
		return actionRequest{}, errActionInvalid
	}
	id, err := actionRequestID(proposal.RequestID)
	if err != nil {
		return actionRequest{}, err
	}

	return s.run(ctx, func(ctx context.Context, tx pgx.Tx) (actionRequest, error) {
		// The key omits the action ID so concurrent proposals for distinct
		// actions still contend for the same UUID in this namespace.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", s.lockKey(actor.AdminID, id)); err != nil {
			return actionRequest{}, err
		}
		req, err := scanActionRequest(tx.QueryRow(ctx, selectActionRequest+" FOR UPDATE", s.action.Namespace, actor.AdminID, id))
		if err == nil {
			if !s.acceptsRequest(actor, req) || req.RemoteGrantID != proposal.RemoteGrantID {
				return actionRequest{}, errActionUnknown
			}
			if _, err := authorize(ctx, tx); err != nil {
				return actionRequest{}, err
			}
			return s.replay(ctx, tx, req, proposal.Input)
		}
		if !errors.Is(err, errActionNotFound) {
			return actionRequest{}, err
		}
		return s.create(ctx, tx, actor, id, proposal, authorize)
	})
}

func (s actionStore) replay(
	ctx context.Context, tx pgx.Tx, req actionRequest, input map[string]json.RawMessage,
) (actionRequest, error) {
	if !s.requestKeyMatches(req) {
		return actionRequest{}, errActionConflict
	}
	_, fingerprint, err := s.normalize(req.Version, input)
	if err != nil || !bytes.Equal(fingerprint[:], req.fingerprint) {
		return actionRequest{}, errActionConflict
	}
	if req.State != actionPending {
		return req, nil
	}
	now, err := actionClock(ctx, tx)
	if err != nil {
		return actionRequest{}, err
	}
	if !now.Before(req.ExpiresAt) {
		return s.finish(ctx, tx, req, actionExpired)
	}
	return req, nil
}

func (s actionStore) create(
	ctx context.Context, tx pgx.Tx, actor host.Actor, id string, proposal actionProposal,
	authorize func(context.Context, ActionTx) (time.Time, error),
) (actionRequest, error) {
	if !validActionText(proposal.BindingID, 256) || proposal.ExpiresAt.IsZero() ||
		!validActionParameters(s.action.Parameters, proposal.Input, 0) {
		return actionRequest{}, errActionInvalid
	}
	input, fingerprint, err := s.normalize(s.action.Version, proposal.Input)
	if err != nil {
		return actionRequest{}, err
	}
	snapshot, inspectErr := s.action.Inspect(ctx, tx, actor, input, true)
	deadline, err := authorize(ctx, tx)
	if err != nil {
		return actionRequest{}, err
	}
	if err := s.guardOtherPolicy(ctx, tx, actor, id, PolicyConfirmed); err != nil {
		return actionRequest{}, err
	}
	if actionRecordMissing(inspectErr) {
		return actionRequest{}, errActionNotFound
	}
	if inspectErr != nil {
		return actionRequest{}, inspectErr
	}
	if s.action.LoadReview == nil {
		if err := validateActionSnapshot(snapshot); err != nil {
			return actionRequest{}, err
		}
	} else {
		if !validActionText(snapshot.RecordID, 256) || !validActionText(snapshot.Revision, 256) {
			return actionRequest{}, errors.New("mcp: invalid action snapshot")
		}
		snapshot.Fields = nil
		snapshot.Changes = nil
	}
	now, err := actionClock(ctx, tx)
	if err != nil {
		return actionRequest{}, err
	}
	expires := proposal.ExpiresAt.Truncate(time.Microsecond)
	if !deadline.IsZero() && deadline.Before(expires) {
		expires = deadline.Truncate(time.Microsecond)
	}
	if !now.Before(expires) {
		return actionRequest{}, errActionExpired
	}
	expires = expires.UTC()
	if expires.After(now.Add(actionMaxLifetime)) {
		expires = now.Add(actionMaxLifetime)
	}
	var remoteGrant, remoteSubject any
	key := s.action.Key
	if proposal.RemoteGrantID != uuid.Nil {
		remoteGrant, remoteSubject = proposal.RemoteGrantID, actor.SubjectID
		key = remoteConfirmedStorageKey(key)
	}
	return scanActionRequest(tx.QueryRow(ctx, `
		INSERT INTO admin_confirmed_actions
			(namespace, actor_admin_id, request_id, action_key, action_version, input_fingerprint,
			 normalized_input, record_id, record_revision, review_fields, binding_id, created_at,
			 expires_at, remote_grant_id, remote_actor_subject_id, state)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, 'pending')
		RETURNING `+actionColumns,
		s.action.Namespace, actor.AdminID, id, key, s.action.Version, fingerprint[:],
		input, snapshot.RecordID, snapshot.Revision, storedReview(snapshot), proposal.BindingID,
		now, expires, remoteGrant, remoteSubject,
	))
}

func (s actionStore) status(ctx context.Context, actor host.Actor, requestID string) (actionRequest, error) {
	if actor.AdminID <= 0 {
		return actionRequest{}, errActionUnauthorized
	}
	id, err := actionRequestID(requestID)
	if err != nil {
		return actionRequest{}, err
	}
	return s.run(ctx, func(ctx context.Context, tx pgx.Tx) (actionRequest, error) {
		var ready bool
		query := "SELECT pg_try_advisory_xact_lock_shared(hashtextextended($1, 0))"
		if err := tx.QueryRow(ctx, query, s.lockKey(actor.AdminID, id)).Scan(&ready); err != nil {
			return actionRequest{}, err
		}
		if !ready {
			return actionRequest{}, errActionUnknown
		}
		req, err := scanActionRequest(tx.QueryRow(ctx, selectActionRequest+" FOR SHARE NOWAIT", s.action.Namespace, actor.AdminID, id))
		var dbErr *pgconn.PgError
		if errors.As(err, &dbErr) && dbErr.Code == pgLockNotAvailable {
			return actionRequest{}, errActionUnknown
		}
		if err != nil {
			if errors.Is(err, errActionNotFound) {
				if previous := s.guardOtherPolicy(ctx, tx, actor, id, PolicyConfirmed); previous != nil {
					return actionRequest{}, previous
				}
			}
			return actionRequest{}, err
		}
		if !s.requestKeyMatches(req) || !s.acceptsRequest(actor, req) {
			return actionRequest{}, errActionNotFound
		}
		if req.State == actionPending {
			now, err := actionClock(ctx, tx)
			if err != nil {
				return actionRequest{}, err
			}
			if !now.Before(req.ExpiresAt) {
				req.State = actionExpired
				req.clearReview()
			}
		}
		return req, nil
	})
}

func (s actionStore) decide(
	ctx context.Context, actor host.Actor, requestID string, confirm bool,
	authorize func(context.Context, ActionTx, actionRequest) error,
	recheck func(context.Context) (time.Time, error),
) (actionRequest, error) {
	if actor.AdminID <= 0 || authorize == nil {
		return actionRequest{}, errActionUnauthorized
	}
	id, err := actionRequestID(requestID)
	if err != nil {
		return actionRequest{}, err
	}
	return s.run(ctx, func(ctx context.Context, tx pgx.Tx) (actionRequest, error) {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", s.lockKey(actor.AdminID, id)); err != nil {
			return actionRequest{}, err
		}
		req, err := scanActionRequest(tx.QueryRow(ctx, selectActionRequest, s.action.Namespace, actor.AdminID, id))
		if err != nil {
			return actionRequest{}, err
		}
		if !s.requestKeyMatches(req) || !s.acceptsRequest(actor, req) {
			return actionRequest{}, errActionNotFound
		}
		if req.State != actionPending {
			return authorizeTerminalAction(ctx, tx, req, authorize)
		}
		var current ActionSnapshot
		var inspectErr error
		now, err := actionClock(ctx, tx)
		if err != nil {
			return actionRequest{}, err
		}
		// The pending snapshot is immutable. Lock the product first so a
		// disconnect can retire the request while this confirmation waits.
		if now.Before(req.ExpiresAt) && confirm && req.Version == s.action.Version {
			current, inspectErr = s.action.Inspect(ctx, tx, actor, req.input, true)
		}
		req, err = scanActionRequest(tx.QueryRow(ctx, selectActionRequest+" FOR UPDATE", s.action.Namespace, actor.AdminID, id))
		if err != nil {
			return actionRequest{}, err
		}
		if !s.acceptsRequest(actor, req) {
			return actionRequest{}, errActionNotFound
		}
		if req.State != actionPending {
			return authorizeTerminalAction(ctx, tx, req, authorize)
		}
		return s.decidePending(ctx, tx, actor, req, confirm, current, inspectErr, actionDecisionAuthority{authorize, recheck})
	})
}

func authorizeTerminalAction(
	ctx context.Context, tx ActionTx, req actionRequest, authorize func(context.Context, ActionTx, actionRequest) error,
) (actionRequest, error) {
	if req.isRemote() {
		if err := authorize(ctx, tx, req); err != nil {
			return actionRequest{}, err
		}
	}
	return req, nil
}

type actionDecisionAuthority struct {
	authorize func(context.Context, ActionTx, actionRequest) error
	recheck   func(context.Context) (time.Time, error)
}

func (s actionStore) decidePending(
	ctx context.Context, tx pgx.Tx, actor host.Actor, req actionRequest, confirm bool, current ActionSnapshot, inspectErr error,
	authority actionDecisionAuthority,
) (actionRequest, error) {
	authErr := authority.authorize(ctx, tx, req)
	if authErr != nil && !errors.Is(authErr, errActionExpired) {
		return actionRequest{}, authErr
	}
	now, err := actionClock(ctx, tx)
	if err != nil {
		return actionRequest{}, err
	}
	switch {
	case !now.Before(req.ExpiresAt) || errors.Is(authErr, errActionExpired):
		return s.finish(ctx, tx, req, actionExpired)
	case !confirm:
		return s.finish(ctx, tx, req, actionDeclined)
	case inspectErr != nil && !actionRecordMissing(inspectErr):
		return actionRequest{}, inspectErr
	case req.Version != s.action.Version || inspectErr != nil ||
		req.Snapshot.RecordID != current.RecordID || req.Snapshot.Revision != current.Revision:
		return s.finish(ctx, tx, req, actionConflict)
	}

	// Host work can wait on an audit or outbox row after its record has been
	// locked. Roll back those writes if the receipt misses the original deadline.
	applyTx, err := tx.Begin(ctx)
	if err != nil {
		return actionRequest{}, err
	}
	result, err := s.action.Apply(ctx, applyTx, actor, req.input, req.Snapshot, req.RequestID)
	if err != nil {
		return actionRequest{}, err
	}
	if err := validateActionResult(s.action.ResultFields, result); err != nil {
		return actionRequest{}, err
	}
	if result == nil {
		result = map[string]string{}
	}
	var deadline time.Time
	if authority.recheck != nil {
		deadline, err = authority.recheck(ctx)
	}
	var receipt actionRequest
	if err == nil {
		receipt, err = s.finishAt(ctx, applyTx, req, actionSucceeded, result, deadline)
	}
	if errors.Is(err, errActionExpired) {
		if err := applyTx.Rollback(ctx); err != nil {
			return actionRequest{}, err
		}
		return s.finish(ctx, tx, req, actionExpired)
	}
	if err != nil {
		return actionRequest{}, err
	}
	return receipt, applyTx.Commit(ctx)
}

func (s actionStore) finish(
	ctx context.Context, tx ActionTx, req actionRequest, state string,
) (actionRequest, error) {
	return s.finishAt(ctx, tx, req, state, nil, time.Time{})
}

func (s actionStore) finishAt(
	ctx context.Context, tx ActionTx, req actionRequest, state string, result map[string]string, deadline time.Time,
) (actionRequest, error) {
	var resultValue any
	if result != nil {
		resultValue = result
	}
	expires := pgtype.Timestamptz{Time: deadline.Truncate(time.Microsecond), Valid: !deadline.IsZero()}
	err := tx.QueryRow(ctx, `
		WITH decision AS MATERIALIZED (SELECT clock_timestamp() AS at)
		UPDATE admin_confirmed_actions SET state=$4, result=$5, normalized_input=NULL,
			review_fields=NULL, binding_id=NULL, decided_at=decision.at FROM decision
		WHERE namespace=$1 AND actor_admin_id=$2 AND request_id=$3 AND state='pending'
			AND ($4 <> 'succeeded' OR (expires_at > decision.at AND ($6::timestamptz IS NULL OR $6 > decision.at)))
		RETURNING decided_at`,
		s.action.Namespace, req.OwnerAdminID, req.RequestID, state, resultValue, expires,
	).Scan(&req.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		if state == actionSucceeded {
			return actionRequest{}, errActionExpired
		}
		return actionRequest{}, errActionUnknown
	}
	if err != nil {
		return actionRequest{}, err
	}
	req.State, req.Result = state, result
	req.clearReview()
	return req, nil
}

func (req *actionRequest) clearReview() {
	req.Snapshot.Fields = nil
	req.Snapshot.Changes = nil
	req.input = nil
	req.BindingID = ""
}

func (s actionStore) run(ctx context.Context, run func(context.Context, pgx.Tx) (actionRequest, error)) (actionRequest, error) {
	var req actionRequest
	callbackOK := false
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		tx := pgstorage.GetTx(ctx)
		if tx == nil {
			return errors.New("mcp: transaction manager did not provide a PostgreSQL transaction")
		}
		var err error
		req, err = run(ctx, tx)
		callbackOK = err == nil
		return err
	})
	if err != nil {
		// A broken connection at commit may mean the receipt is already durable.
		if callbackOK && !actionCommitDefinitelyFailed(err) {
			return actionRequest{}, fmt.Errorf("%w: %w", errActionUnknown, err)
		}
		return actionRequest{}, err
	}
	return req, nil
}

func actionCommitDefinitelyFailed(err error) bool {
	if errors.Is(err, pgx.ErrTxCommitRollback) {
		return true
	}
	var dbErr *pgconn.PgError
	return errors.As(err, &dbErr) && (strings.HasPrefix(dbErr.Code, "23") || dbErr.Code == "40001" || dbErr.Code == "40P01")
}

func actionClock(ctx context.Context, tx ActionTx) (time.Time, error) {
	var now time.Time
	err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now)
	return now, err
}

func (s actionStore) lockKey(owner int64, id string) string {
	return fmt.Sprintf("goadmin-confirmed-action/%s/%d/%s", s.action.Namespace, owner, id)
}

func (s actionStore) normalize(version string, raw map[string]json.RawMessage) (json.RawMessage, [sha256.Size]byte, error) {
	input, err := s.action.Normalize(version, raw)
	if err != nil || len(input) > 64<<10 || !utf8.Valid(input) || !json.Valid(input) {
		return nil, [sha256.Size]byte{}, errActionInvalid
	}
	parse := json.NewDecoder(bytes.NewReader(input))
	parse.UseNumber()
	var normalized map[string]any
	if err := parse.Decode(&normalized); err != nil || normalized == nil {
		return nil, [sha256.Size]byte{}, errActionInvalid
	}
	canonical, err := json.Marshal(normalized)
	if err != nil {
		return nil, [sha256.Size]byte{}, errActionInvalid
	}
	return canonical, sha256.Sum256(canonical), nil
}

func actionRecordMissing(err error) bool {
	return errors.Is(err, ErrActionNotFound) || errors.Is(err, crud.ErrNotFound)
}

func validActionText(value string, limit int) bool {
	return value != "" && len(value) <= limit && utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

func validateActionSnapshot(snapshot ActionSnapshot) error {
	if !validActionText(snapshot.RecordID, 256) || !validActionText(snapshot.Revision, 256) {
		return errors.New("mcp: invalid action snapshot")
	}
	return validateReview(snapshot, true)
}

func validateReview(snapshot ActionSnapshot, persisted bool) error {
	count := len(snapshot.Fields) + len(snapshot.Changes)
	if count == 0 || count > 32 {
		return errors.New("mcp: invalid action review")
	}
	total := 0
	fieldOK := func(label string, values ...string) bool {
		if !validActionText(label, 200) {
			return false
		}
		total += len(label)
		for _, value := range values {
			limit := len(value)
			if persisted {
				limit = 256 << 10
			}
			if value != "" && !validActionText(value, limit) {
				return false
			}
			total += len(value)
		}
		return !persisted || total <= 1<<20
	}
	for _, field := range snapshot.Fields {
		if !fieldOK(field.Label, field.Value) {
			return errors.New("mcp: invalid action review field")
		}
	}
	for _, change := range snapshot.Changes {
		if !fieldOK(change.Label, change.Before, change.After) {
			return errors.New("mcp: invalid action review change")
		}
	}
	return nil
}

// extra accounts for the UUID that the stdio input carries next to host parameters.
func validActionParameters(fields []Parameter, input map[string]json.RawMessage, extra int) bool {
	count := extra
	for _, field := range fields {
		if _, valid := field.parse(input[field.Name]); !valid {
			return false
		}
		if _, present := input[field.Name]; present {
			count++
		}
	}
	return count == len(input)
}

func validateActionResult(fields []Field, result map[string]string) error {
	count := 0
	for _, field := range fields {
		value, present := result[field.Key]
		if !present && field.Nullable {
			continue
		}
		if !present || (value != "" && !validActionText(value, 4000)) || (field.Kind == PositiveID && !validPositiveID(value)) {
			return errors.New("mcp: invalid action result field")
		}
		count++
	}
	if count != len(result) {
		return errors.New("mcp: undeclared action result field")
	}
	return nil
}
