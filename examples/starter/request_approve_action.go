package main

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

const (
	requestApproveModuleKey = "request-approve-mcp"
	requestApproveAgentPath = "/agent/request-approve"
)

type requestApprovalInput struct {
	RecordID string `json:"record_id"`
}

func requestApproveModule(cfg mcp.Config) (host.Module, error) {
	requestsLink := mcp.ReceiptLink{Href: requestsPath, Label: "К списку заявок", Permission: requestPermission("read")}
	return mcp.ConfirmedModule(cfg, mcp.Action{
		Namespace: "starter", Key: "request-approve", Version: "1", Path: requestApproveAgentPath,
		Requires: []string{"crud.requests"}, Title: "Одобрение заявки",
		Description:  "Клиент сможет предложить одобрение заявки. Решение будет записано после вашего подтверждения.",
		ConfirmLabel: "Одобрить заявку", ProposeTool: "propose_request_approval", StatusTool: "get_request_approval",
		Permissions:  []host.PermissionKey{requestPermission("read"), requestPermission("approve")},
		Parameters:   []mcp.Parameter{{Name: "record_id", Kind: mcp.PositiveID, Required: true, Description: "ID of a pending request."}},
		ResultFields: []mcp.Field{{Key: "record_id", Kind: mcp.PositiveID, Description: "ID of the approved request."}},
		Normalize:    normalizeRequestApproval,
		Inspect:      inspectRequestApproval,
		Apply:        applyRequestApproval,
		ReceiptLink:  &requestsLink,
		ParentLink:   &requestsLink,
	})
}

func normalizeRequestApproval(version string, in map[string]json.RawMessage) (json.RawMessage, error) {
	var input requestApprovalInput
	if version != "1" || len(in) != 1 || json.Unmarshal(in["record_id"], &input.RecordID) != nil {
		return nil, crud.ErrInvalidQuery
	}
	if _, ok := parseRequestID(input.RecordID); !ok {
		return nil, crud.ErrInvalidQuery
	}
	return json.Marshal(input)
}

func inspectRequestApproval(ctx context.Context, tx mcp.ActionTx, actor host.Actor, raw json.RawMessage, lock bool) (mcp.ActionSnapshot, error) {
	if actor.AdminID <= 0 {
		return mcp.ActionSnapshot{}, mcp.ErrActionNotFound
	}
	var input requestApprovalInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return mcp.ActionSnapshot{}, err
	}
	query := `SELECT subject,revision::text FROM starter_requests WHERE id=$1::text::bigint AND status='pending'`
	if lock {
		query += " FOR UPDATE"
	}
	var subject, revision string
	err := tx.QueryRow(ctx, query, input.RecordID).Scan(&subject, &revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return mcp.ActionSnapshot{}, mcp.ErrActionNotFound
	}
	if err != nil {
		return mcp.ActionSnapshot{}, err
	}
	return mcp.ActionSnapshot{
		RecordID: input.RecordID, Revision: revision,
		Fields:  []mcp.ReviewField{{Label: "Тема заявки", Value: subject}},
		Changes: []mcp.ReviewChange{{Label: "Статус", Before: "Ожидает решения", After: "Одобрена", TranslateValues: true}},
	}, nil
}

func applyRequestApproval(
	ctx context.Context, tx mcp.ActionTx, actor host.Actor, _ json.RawMessage, snapshot mcp.ActionSnapshot, _ string,
) (map[string]string, error) {
	requestID, ok := parseRequestID(snapshot.RecordID)
	if !ok {
		return nil, crud.ErrConflict
	}
	err := decideRequest(ctx, func(ctx context.Context, query string, args ...any) starterRow {
		return tx.QueryRow(ctx, query, args...)
	}, actor, requestID, snapshot.Revision, "approved", nil)
	if err != nil {
		return nil, err
	}
	return map[string]string{"record_id": snapshot.RecordID}, nil
}
