//go:build integration

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/assurrussa/goauth"
	"github.com/assurrussa/goauth/rbac"
	"github.com/google/uuid"

	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

func TestRequestApproveConfirmedHTTP(t *testing.T) {
	db, dsn, _ := productTestDatabase(t, "requests,request-approve-mcp")
	ctx := t.Context()
	pg, err := host.NewPgsqlClient(ctx, host.PgsqlConfig{DSN: dsn}, host.DiscardLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close() })
	requests, err := requestsModule(db)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := mcp.NewCatalog(imageTestOrigin)
	if err != nil {
		t.Fatal(err)
	}
	action, err := requestApproveModule(mcp.Config{Origin: imageTestOrigin, Catalog: catalog})
	if err != nil {
		t.Fatal(err)
	}
	connections, err := catalog.Module()
	if err != nil {
		t.Fatal(err)
	}
	remote, err := mcp.RemoteModule(mcp.RemoteConfig{
		Catalog: catalog, HMACKey: []byte(strings.Repeat("a", 32)),
		Clients: []mcp.RemoteClient{{ID: imageTestClient, RedirectURI: imageTestCallback}},
	})
	if err != nil {
		t.Fatal(err)
	}
	api := newConfirmedTestHTTP(t, imageTestOrigin, pg, nil, requests, action, connections, remote)
	const email = "requests-operator@example.test"
	account, err := api.runtime.Auth.Runtime().ProvisionTrustedLocalAccount(ctx, goauth.RegisterRequest{
		Email: email, Password: "Test-only-Pairing-Secret-47!",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO administrations(subject_id,uuid) VALUES($1,gen_random_uuid())", account.Subject.ID); err != nil {
		t.Fatal(err)
	}
	roles, err := api.runtime.Auth.Runtime().RBAC(nil)
	if err != nil {
		t.Fatal(err)
	}
	permissions := []rbac.PermissionKey{"requests:read", "requests:approve"}
	for _, permission := range permissions {
		if _, err := roles.UpsertPermission(ctx, rbac.Permission{Key: permission}); err != nil {
			t.Fatal(err)
		}
	}
	const role = "request-confirmer"
	if _, err := roles.CreateRole(ctx, rbac.Role{Slug: role, Name: role}, permissions); err != nil {
		t.Fatal(err)
	}
	if err := roles.AssignRole(ctx, account.Subject.ID, role); err != nil {
		t.Fatal(err)
	}
	jar := api.login(email)
	token := api.pairAt(requestApproveAgentPath, jar)
	agent := http.Header{"Authorization": {"Bearer " + token}}
	type actionResult struct {
		Status     string            `json:"status"`
		ProposalID string            `json:"request_id"`
		RecordID   string            `json:"record_id"`
		ParentLink map[string]string `json:"parentLink"`
	}
	parse := func(raw []byte) actionResult {
		t.Helper()
		var result actionResult
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	propose := func(record string) string {
		t.Helper()
		id := uuid.NewString()
		result := parse(api.request("POST", requestApproveAgentPath+"/propose", map[string]string{"request_id": id, "record_id": record}, nil, agent, http.StatusOK))
		if result.Status != "pending" || result.ProposalID != id {
			t.Fatalf("invalid pending proposal: %+v", result)
		}
		return id
	}
	decide := func(id, decision string, want int) []byte {
		t.Helper()
		return api.request("POST", requestApproveAgentPath+"/requests/"+id, map[string]string{"decision": decision}, jar, api.formHeaders(jar), want)
	}
	assertRecord := func(id, wantStatus string, wantRevision, wantHistory int) {
		t.Helper()
		var status string
		var revision, history int
		err := db.QueryRowContext(ctx, `SELECT r.status,r.revision,
			(SELECT count(*) FROM starter_request_decisions d WHERE d.request_id=r.id AND d.reason IS NULL)
			FROM starter_requests r WHERE r.id::text=$1`, id).Scan(&status, &revision, &history)
		if err != nil || status != wantStatus || revision != wantRevision || history != wantHistory {
			t.Fatalf("request %s: status %s revision %d history %d (%v)", id, status, revision, history, err)
		}
	}
	exec := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}

	declined := parse(decide(propose("1"), "decline", http.StatusOK))
	if declined.Status != "declined" || declined.ParentLink["href"] != requestsPath {
		t.Fatalf("unexpected proposal decline: %+v", declined)
	}
	assertRecord("1", "pending", 1, 0)

	historyFailure := propose("2")
	exec("ALTER TABLE starter_request_decisions ADD CONSTRAINT test_history_failure CHECK (request_id <> 2)")
	decide(historyFailure, "approve", http.StatusServiceUnavailable)
	assertRecord("2", "pending", 1, 0)
	exec("ALTER TABLE starter_request_decisions DROP CONSTRAINT test_history_failure")

	receiptFailure := propose("3")
	exec("ALTER TABLE admin_confirmed_actions ADD CONSTRAINT test_receipt_failure CHECK (state <> 'succeeded')")
	decide(receiptFailure, "approve", http.StatusServiceUnavailable)
	assertRecord("3", "pending", 1, 0)
	exec("ALTER TABLE admin_confirmed_actions DROP CONSTRAINT test_receipt_failure")

	// The failed receipt write left the original proposal pending. A known
	// pending result can be approved explicitly and checked by the same UUID.
	status := func(id string) actionResult {
		t.Helper()
		return parse(api.request("POST", requestApproveAgentPath+"/status", map[string]string{"request_id": id}, nil, agent, http.StatusOK))
	}
	if pending := status(receiptFailure); pending.Status != "pending" {
		t.Fatalf("failed write moved proposal to %q", pending.Status)
	}
	decide(receiptFailure, "approve", http.StatusOK)
	decide(receiptFailure, "approve", http.StatusOK)
	if result := status(receiptFailure); result.RecordID != "3" || result.Status != "succeeded" {
		t.Fatalf("unexpected receipt: %+v", result)
	}
	assertRecord("3", "approved", 2, 1)

	id := propose("4")
	exec("UPDATE starter_requests SET revision=revision+1 WHERE id=4")
	conflict := parse(decide(id, "approve", http.StatusOK))
	if conflict.Status != "conflict" || conflict.ParentLink["href"] != requestsPath {
		t.Fatalf("unexpected conflict: %+v", conflict)
	}
	assertRecord("4", "pending", 2, 0)

	for i, remainingPermission := range permissions {
		record := []string{"5", "6"}[i]
		id := propose(record)
		if err := roles.SetRolePermissions(ctx, role, []rbac.PermissionKey{remainingPermission}); err != nil {
			t.Fatal(err)
		}
		decide(id, "approve", http.StatusForbidden)
		assertRecord(record, "pending", 1, 0)
		if err := roles.SetRolePermissions(ctx, role, permissions); err != nil {
			t.Fatal(err)
		}
		token = api.pairAt(requestApproveAgentPath, jar)
		agent.Set("Authorization", "Bearer "+token)
	}

	competing := [2]string{propose("2"), propose("2")}
	for _, proposalID := range competing {
		if pending := status(proposalID); pending.Status != "pending" {
			t.Fatalf("competing proposal %s started in state %q", proposalID, pending.Status)
		}
	}
	confirmed := map[string]int{}
	for _, body := range confirmCompetingRequestApprovals(t, db, api, jar, "2", competing) {
		confirmed[parse(body).Status]++
	}
	if confirmed["succeeded"] != 1 || confirmed["conflict"] != 1 {
		t.Fatalf("two pending approvals of the same revision produced %v", confirmed)
	}
	assertRecord("2", "approved", 2, 1)

	// A Remote proposal also allows a fresh browser login of the operator
	// while the original OAuth grant is still active.
	remoteClient := imageTestHTTP{api}
	const operation = "starter.request-approve"
	bearer := remoteClient.consentOperations(jar, []string{operation})
	remoteID := uuid.NewString()
	remoteInput := map[string]string{"request_id": remoteID, "record_id": "1"}
	proposal := remoteClient.call(bearer, "propose_request_approval", remoteInput)
	path := requestApproveAgentPath + "/requests/" + remoteID
	if proposal["status"] != "pending" || proposal["review_url"] != imageTestOrigin+path {
		t.Fatalf("unexpected Remote proposal: %+v", proposal)
	}
	fresh := api.login(email)
	page := api.request("GET", path, nil, fresh, http.Header{"X-Inertia": {"true"}}, http.StatusOK)
	var review struct {
		Props struct {
			Changes []mcp.ReviewChange `json:"changes"`
		} `json:"props"`
	}
	if err := json.Unmarshal(page, &review); err != nil {
		t.Fatal(err)
	}
	wantChanges := []mcp.ReviewChange{{
		Label: "Статус", Before: "Ожидает решения", After: "Одобрена", TranslateValues: true,
	}}
	if !slices.Equal(review.Props.Changes, wantChanges) {
		t.Fatalf("unexpected Remote review changes: %+v", review.Props.Changes)
	}
	api.request("POST", path, map[string]string{"decision": "approve"}, fresh, api.formHeaders(fresh), http.StatusOK)
	receipt := remoteClient.call(bearer, "get_request_approval", map[string]string{"request_id": remoteID})
	if receipt["status"] != "succeeded" || receipt["record_id"] != "1" {
		t.Fatalf("unexpected Remote receipt: %+v", receipt)
	}
	assertRecord("1", "approved", 2, 1)
}

// The row lock allows both browser decisions to reach the same record before
// either can commit, so this checks a race between distinct proposal UUIDs.
func confirmCompetingRequestApprovals(
	t *testing.T, db *sql.DB, api unpublishTestHTTP, jar unpublishTestCookies, record string, proposals [2]string,
) [][]byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	lock, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err := lock.ExecContext(ctx, "SELECT id FROM starter_requests WHERE id::text=$1 FOR UPDATE", record); err != nil {
		t.Fatal(err)
	}

	type decisionResponse struct {
		response *http.Response
		err      error
	}
	replies := make(chan decisionResponse, len(proposals))
	for _, id := range proposals {
		path := api.origin + requestApproveAgentPath + "/requests/" + id
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, path, strings.NewReader(`{"decision":"approve"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header = api.formHeaders(jar)
		req.Header.Set("Content-Type", "application/json")
		for _, cookie := range jar {
			req.AddCookie(cookie)
		}
		go func(req *http.Request) {
			response, err := api.do(req)
			replies <- decisionResponse{response, err}
		}(req)
	}

	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	const waiters = `SELECT count(*) FROM pg_stat_activity
		WHERE datname=current_database() AND wait_event_type='Lock'
		AND query LIKE 'SELECT subject,revision::text FROM starter_requests%FOR UPDATE'`
	for {
		var waiting int
		if err := db.QueryRowContext(ctx, waiters).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting == len(proposals) {
			break
		}
		select {
		case early := <-replies:
			if early.response != nil {
				_ = early.response.Body.Close()
			}
			t.Fatalf("decision returned before waiting for the domain row: %v", early.err)
		case <-ctx.Done():
			t.Fatal("both decisions did not reach the same record lock")
		case <-ticker.C:
		}
	}
	if err := lock.Rollback(); err != nil {
		t.Fatal(err)
	}

	bodies := make([][]byte, 0, len(proposals))
	for range proposals {
		select {
		case reply := <-replies:
			if reply.err != nil {
				t.Fatal(reply.err)
			}
			resp := reply.response
			raw, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err != nil || resp.StatusCode != http.StatusOK {
				t.Fatalf("competing confirmation returned HTTP %d (%v): %s", resp.StatusCode, err, raw)
			}
			bodies = append(bodies, raw)
		case <-ctx.Done():
			t.Fatal("competing confirmation did not finish")
		}
	}
	return bodies
}
