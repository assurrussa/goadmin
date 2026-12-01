//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/assurrussa/goauth"
	"github.com/assurrussa/goauth/rbac"
	uploadhost "github.com/assurrussa/gouploads/host"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/host"
)

const (
	imageTestOrigin   = "https://image-test.example.test"
	imageTestClient   = "local-starter-image-test"
	imageTestCallback = "http://127.0.0.1:35672/callback"
	imageTestVerifier = "starter-local-image-test-verifier-only-0123456789abcdef"
)

type imageTestHTTP struct{ unpublishTestHTTP }

func (s imageTestHTTP) send(method, path string, body []byte, jar unpublishTestCookies, headers http.Header, want int) ([]byte, http.Header) {
	s.t.Helper()
	request := httptest.NewRequestWithContext(s.t.Context(), method, s.origin+path, bytes.NewReader(body))
	for _, cookie := range jar {
		request.AddCookie(cookie)
	}
	for key, values := range headers {
		request.Header[key] = values
	}
	response, err := s.do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	defer response.Body.Close()
	for _, updated := range response.Cookies() {
		if jar != nil {
			if updated.MaxAge < 0 {
				delete(jar, updated.Name)
			} else {
				jar[updated.Name] = updated
			}
		}
	}
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	if response.StatusCode != want {
		s.t.Fatalf("%s %s returned HTTP %d, want %d (body length %d)", method, request.URL.Path, response.StatusCode, want, len(raw))
	}
	return raw, response.Header
}

func newRemoteImageTestHTTP(t *testing.T) (imageTestHTTP, *sql.DB, host.Actor, host.LocalUploadsRuntime) {
	t.Helper()
	db, dsn, _ := productTestDatabase(t, "products")
	ctx := t.Context()
	lg := host.DiscardLogger()
	pg, err := host.NewPgsqlClient(ctx, host.PgsqlConfig{DSN: dsn}, lg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close() })
	tx := host.NewTxManager(pg)
	queue, err := host.NewOutboxRuntime(tx, pg, lg, host.OutboxConfig{Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	dataRoot := t.TempDir()
	root := filepath.Join(dataRoot, "uploads")
	uploads, err := host.NewLocalUploads(host.LocalUploadsConfig{Root: root, BaseURL: imageTestOrigin + "/uploads"}, pg, tx, queue, nil, lg)
	if err != nil {
		t.Fatal(err)
	}
	store, err := uploadhost.NewTusStore(uploadhost.StorageConfig{Driver: uploadhost.StorageDriverLocal, Local: uploadhost.StorageLocalConfig{Root: filepath.Join(root, "tmp", "remote-images")}}, pg)
	if err != nil {
		t.Fatal(err)
	}
	policy := productImageUpload{db: pg, enabled: true}
	uploads.Uploads.Service = productImageUploader{TaskUploader: uploads.Uploads.Service, db: pg, tx: tx}
	uploadModule := host.UploadsModule(host.UploadsConfig{
		Repository: uploads.Repositories.FileRepo, Loader: uploads.Repositories.FileLoader, Uploads: uploads.Uploads, Jobs: uploads.Jobs,
		URLs: host.URLConfigs{FilesBaseURL: imageTestOrigin + "/uploads"}, Strategies: map[string]host.UploadStrategy{productImageObject: policy},
		AuthorizeObject: policy.authorizeObject,
	})
	catalog, err := mcp.NewCatalog(imageTestOrigin)
	if err != nil {
		t.Fatal(err)
	}
	cfg := mcp.Config{Origin: imageTestOrigin, Catalog: catalog}
	prepare, err := remoteProductImageModule(cfg)
	if err != nil {
		t.Fatal(err)
	}
	attach, err := productImageModule(cfg)
	if err != nil {
		t.Fatal(err)
	}
	catalogModule, err := catalog.Module()
	if err != nil {
		t.Fatal(err)
	}
	remote, err := mcp.RemoteModule(mcp.RemoteConfig{
		Catalog: catalog, HMACKey: []byte(strings.Repeat("i", 32)),
		Clients: []mcp.RemoteClient{{ID: imageTestClient, RedirectURI: imageTestCallback}},
	})
	if err != nil {
		t.Fatal(err)
	}
	products, err := productsModule(db, true)
	if err != nil {
		t.Fatal(err)
	}
	origin, err := url.Parse(imageTestOrigin)
	if err != nil {
		t.Fatal(err)
	}
	transfer := remoteImageTransfer{catalog: catalog, origin: origin, db: pg, tx: tx, store: store, uploads: uploads.Uploads.Service, files: uploads.Repositories.FileRepo}
	admin := starterAdminConfig(origin, host.AdminConfigInput{
		Domain: origin.Hostname(), DomainURL: imageTestOrigin,
		BaseDomain: origin.Hostname(), BaseDomainURL: imageTestOrigin, Addr: ":8080", StaticDataRoot: dataRoot,
		CSRFTokenName: "csrf_token", CSRFTokenTTL: time.Hour, SessionTTL: time.Hour, SessionInactiveTTL: time.Hour,
	})
	admin.CanonicalSessionBackend = "pgsql"
	hostCfg := host.Config{
		Admin: admin, Server: host.ServerConfig{Addr: ":8080", AllowOrigins: []string{imageTestOrigin}},
		CSRF: host.CSRFConfig{AppDomain: origin.Hostname(), SecretKey: strings.Repeat("c", 32), AllowedOrigins: []string{imageTestOrigin}},
		Auth: goauth.Config{Signing: goauth.SigningConfig{Issuer: imageTestOrigin, Audience: "goadmin"}, NotificationDelivery: goauth.NotificationDeliveryDisabled},
	}
	for name, target := range map[string]*goauth.KeyRing{
		"GOAUTH_SIGNING_KEY": &hostCfg.Auth.Signing.Keys, "GOAUTH_TOKEN_KEY": &hostCfg.Auth.TokenHMACKeys, "GOAUTH_ENVELOPE_KEY": &hostCfg.Auth.OutboxAEADKeys,
	} {
		*target, err = keyRing(name)
		if err != nil {
			t.Fatal(err)
		}
	}
	runtime, err := host.New(ctx, hostCfg, host.Dependencies{Database: pg, TxManager: tx, Logger: lg},
		products, catalogModule, remote, host.JobsModule(host.JobsConfig{Owned: queue}), uploadModule, transfer.module(), prepare, attach)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- queue.Run(workerCtx) }()
	t.Cleanup(func() { cancel(); <-done })

	api := imageTestHTTP{unpublishTestHTTP{t: t, runtime: runtime, origin: imageTestOrigin, do: func(req *http.Request) (*http.Response, error) {
		return runtime.App().Test(req, fiber.TestConfig{Timeout: 15 * time.Second})
	}}}
	return api, db, seedImageTestActor(t, api, db, "image-owner@example.test"), uploads
}

func seedImageTestActor(t *testing.T, s imageTestHTTP, db *sql.DB, email string) host.Actor {
	t.Helper()
	ctx := t.Context()
	account, err := s.runtime.Auth.Runtime().ProvisionTrustedLocalAccount(ctx, goauth.RegisterRequest{Email: email, Password: "Test-only-Pairing-Secret-47!"})
	if err != nil {
		t.Fatal(err)
	}
	actor := host.Actor{SubjectID: account.Subject.ID.String()}
	if err := db.QueryRowContext(ctx, "INSERT INTO administrations(subject_id,uuid) VALUES($1,gen_random_uuid()) RETURNING id", actor.SubjectID).Scan(&actor.AdminID); err != nil {
		t.Fatal(err)
	}
	roles, err := s.runtime.Auth.Runtime().RBAC(nil)
	if err != nil {
		t.Fatal(err)
	}
	permissions := []rbac.PermissionKey{"products:read", "products:update", "uploads:read", "uploads:create"}
	for _, permission := range permissions {
		if _, err := roles.UpsertPermission(ctx, rbac.Permission{Key: permission}); err != nil {
			t.Fatal(err)
		}
	}
	const role = "remote-image-operator"
	if _, err := roles.UpsertRole(ctx, rbac.Role{Slug: role, Name: role}); err != nil {
		t.Fatal(err)
	}
	if err := roles.SetRolePermissions(ctx, role, permissions); err != nil {
		t.Fatal(err)
	}
	if err := roles.AssignRole(ctx, account.Subject.ID, role); err != nil {
		t.Fatal(err)
	}
	return actor
}

func (s imageTestHTTP) consent(jar unpublishTestCookies) string {
	s.t.Helper()
	return s.consentOperations(jar, []string{"starter." + remoteImageOperationKey, "starter.products-attach-image"})
}

func (s imageTestHTTP) consentOperations(jar unpublishTestCookies, operations []string) string {
	s.t.Helper()
	digest := sha256.Sum256([]byte(imageTestVerifier))
	params := url.Values{
		"client_id": {imageTestClient}, "redirect_uri": {imageTestCallback}, "response_type": {"code"},
		"resource": {s.origin + "/mcp"}, "scope": {"write"}, "state": {"starter-image-test-state"},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])},
	}
	authorize := "/mcp/oauth/authorize?" + params.Encode()
	raw := s.request("GET", authorize, nil, jar, http.Header{"X-Inertia": {"true"}}, http.StatusOK)
	var page struct {
		Props struct {
			Intent    string
			SubmitURL string
		}
	}
	if json.Unmarshal(raw, &page) != nil || page.Props.Intent == "" || page.Props.SubmitURL != authorize {
		s.t.Fatal("invalid OAuth consent page")
	}
	approval := map[string]any{"intent": page.Props.Intent, "operations": operations}
	headers := s.formHeaders(jar)
	headers.Set("Accept", "application/json")
	headers.Set("Referer", s.origin+authorize)
	raw = s.request("POST", authorize, approval, jar, headers, http.StatusOK)
	var result struct{ Redirect string }
	if json.Unmarshal(raw, &result) != nil {
		s.t.Fatal("invalid OAuth consent response")
	}
	callback, err := url.Parse(result.Redirect)
	if err != nil || callback.Query().Get("code") == "" {
		s.t.Fatal("OAuth consent did not return its code")
	}
	return s.form("/mcp/oauth/token", url.Values{
		"client_id": {imageTestClient}, "grant_type": {"authorization_code"}, "code": {callback.Query().Get("code")},
		"redirect_uri": {imageTestCallback}, "resource": {s.origin + "/mcp"}, "code_verifier": {imageTestVerifier},
	})
}

func (s imageTestHTTP) form(path string, values url.Values) string {
	s.t.Helper()
	raw, _ := s.send("POST", path, []byte(values.Encode()), nil, http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, http.StatusOK)
	if path == "/mcp/oauth/revoke" {
		return ""
	}
	var result struct {
		Token string `json:"access_token"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Token == "" {
		s.t.Fatal("the OAuth token exchange failed")
	}
	return result.Token
}

func (s imageTestHTTP) call(token, name string, arguments map[string]string) map[string]string {
	s.t.Helper()
	const protocol = "2026-07-28"
	body, err := json.Marshal(map[string]any{"id": 1, "jsonrpc": "2.0", "method": "tools/call", "params": map[string]any{
		"name": name, "arguments": arguments, "_meta": map[string]any{
			"io.modelcontextprotocol/protocolVersion": protocol, "io.modelcontextprotocol/clientCapabilities": map[string]any{},
		},
	}})
	if err != nil {
		s.t.Fatal(err)
	}
	raw, _ := s.send("POST", "/mcp", body, nil, http.Header{
		"Authorization": {"Bearer " + token}, "Content-Type": {"application/json"}, "Accept": {"application/json, text/event-stream"},
		"Mcp-Protocol-Version": {protocol}, "Mcp-Method": {"tools/call"}, "Mcp-Name": {name},
	}, http.StatusOK)
	var output struct {
		Result struct {
			IsError           bool
			StructuredContent map[string]any
		}
	}
	if json.Unmarshal(raw, &output) != nil || output.Result.IsError || output.Result.StructuredContent == nil {
		s.t.Fatalf("MCP %s did not produce a successful receipt (%s)", name, raw)
	}
	result := make(map[string]string)
	for key, value := range output.Result.StructuredContent {
		if field, ok := value.(string); ok {
			result[key] = field
		}
	}
	return result
}

func TestRemoteProductImageResumedUploadAndAttach(t *testing.T) {
	s, db, owner, uploads := newRemoteImageTestHTTP(t)
	ctx := t.Context()
	draft, err := (productRepo{db}).create(ctx, owner, productInput{Name: "Remote image draft"})
	if err != nil {
		t.Fatal(err)
	}
	jar := s.login("image-owner@example.test")
	bearer := s.consent(jar)
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	data := imageBytes.Bytes()
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	requestID := uuid.NewString()
	prepare := map[string]string{
		"request_id": requestID, "product_id": draft.ID, "revision": draft.Revision,
		"byte_count": strconv.Itoa(len(data)), "mime_type": "image/png", "sha256": digest,
	}
	prepared := s.call(bearer, "prepare_draft_product_image_upload", prepare)
	handoff := prepared["handoff_path"]
	if !strings.HasPrefix(handoff, remoteImageTransferPath+"/") || prepared["request_id"] != requestID || prepared["handoff_deadline"] == "" || prepared["handoff_state"] != "awaiting_upload" {
		t.Fatal("prepare did not return its bounded handoff receipt")
	}
	repeated := s.call(bearer, "prepare_draft_product_image_upload", prepare)
	if repeated["handoff_path"] != handoff {
		t.Fatal("prepare retry created a new intent")
	}
	page, _ := s.send("GET", handoff, nil, jar, nil, http.StatusOK)
	if !strings.Contains(string(page), digest) || !strings.Contains(string(page), "/client.js") {
		t.Fatal("owner did not receive the verified upload page")
	}
	seedImageTestActor(t, s, db, "image-other@example.test")
	other := s.login("image-other@example.test")
	s.send("GET", handoff, nil, other, nil, http.StatusNotFound)
	s.request("GET", "/auth/profile/settings", nil, jar, http.Header{"X-Inertia": {"true"}}, http.StatusOK)
	transferHeaders := s.formHeaders(jar)
	transferHeaders.Set("Tus-Resumable", remoteImageTusVersion)
	transferHeaders.Set("Accept", "application/json")
	transferHeaders.Set("Upload-Length", strconv.Itoa(len(data)))
	missingCSRF := transferHeaders.Clone()
	missingCSRF.Del("X-CSRF-Token")
	s.send("POST", handoff, nil, jar, missingCSRF, 419)
	wrongOrigin := transferHeaders.Clone()
	wrongOrigin.Set("Origin", "https://other.example.test")
	s.send("POST", handoff, nil, jar, wrongOrigin, 419)
	_, created := s.send("POST", handoff, nil, jar, transferHeaders, http.StatusCreated)
	_, createdAgain := s.send("POST", handoff, nil, jar, transferHeaders, http.StatusCreated)
	target := handoff + "/tus"
	if created.Get("Location") != target || createdAgain.Get("Location") != target {
		t.Fatal("create did not return the original dedicated route")
	}
	var tusID string
	if err := db.QueryRowContext(ctx, `SELECT tus_id::text FROM starter_remote_product_images WHERE id=$1::text::uuid`, path.Base(handoff)).Scan(&tusID); err != nil {
		t.Fatal(err)
	}
	stagePath := "/uploads/tmp/remote-images/tmp/tus/" + tusID + "/data"
	s.send("GET", stagePath, nil, jar, nil, http.StatusNotFound)
	s.send("GET", stagePath, nil, other, nil, http.StatusNotFound)

	s.send("POST", target+"/complete", nil, jar, transferHeaders, http.StatusConflict)
	parts := transferHeaders.Clone()
	parts.Set("Content-Type", "application/offset+octet-stream")
	parts.Set("Upload-Offset", "0")
	_, progress := s.send("PATCH", target, data[:16], jar, parts, http.StatusNoContent)
	_, offset := s.send("HEAD", target, nil, jar, transferHeaders, http.StatusOK)
	if progress.Get("Upload-Offset") != "16" || offset.Get("Upload-Offset") != "16" {
		t.Fatal("HEAD did not expose the surviving offset")
	}
	s.send("PATCH", target, data[:16], jar, parts, http.StatusConflict)
	parts.Set("Upload-Offset", "16")
	s.send("PATCH", target, data[16:], jar, parts, http.StatusNoContent)
	completion, _ := s.send("POST", target+"/complete", nil, jar, transferHeaders, http.StatusOK)
	var finalized remoteImageResponse
	if json.Unmarshal(completion, &finalized) != nil || finalized.FileID == "" || finalized.SHA256 != digest {
		t.Fatal("completion did not return the confirmed SHA-256 and file ID")
	}
	completion, _ = s.send("POST", target+"/complete", nil, jar, transferHeaders, http.StatusOK)
	var retried remoteImageResponse
	if json.Unmarshal(completion, &retried) != nil || retried.FileID != finalized.FileID || retried.SHA256 != digest {
		t.Fatal("completion retry duplicated or changed the accepted file")
	}
	deadline := time.Now().Add(15 * time.Second)
	for finalized.Status != "ready" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		body, _ := s.send("GET", handoff+"/status", nil, jar, nil, http.StatusOK)
		if json.Unmarshal(body, &finalized) != nil {
			t.Fatal("invalid upload status response")
		}
	}
	if finalized.Status != "ready" {
		t.Fatal("canonical GoUploads worker did not finalize the image")
	}
	fileID, err := strconv.ParseInt(finalized.FileID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	file, err := uploads.Repositories.FileRepo.GetByID(ctx, fileID)
	if err != nil || !host.IsFinalizedUpload(file) {
		t.Fatal("canonical file is missing")
	}
	stored, err := uploads.Storage.Open(ctx, path.Join(file.FolderPath, file.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer stored.Close()
	actual, err := io.ReadAll(stored)
	if err != nil || !bytes.Equal(actual, data) {
		t.Fatal("private storage bytes differ from the verified original")
	}
	filePath := "/uploads/" + path.Join(file.FolderPath, file.FileName)
	s.send("GET", filePath, nil, other, nil, http.StatusNotFound)
	ownerBytes, _ := s.send("GET", filePath, nil, jar, nil, http.StatusOK)
	if !bytes.Equal(ownerBytes, data) {
		t.Fatal("owner-authorized delivery changed the verified original PNG")
	}
	if _, err := db.ExecContext(ctx, `UPDATE files SET data=jsonb_set(data,'{fileUploader,status}','"failed"') WHERE id=$1`, file.ID); err != nil {
		t.Fatal(err)
	}
	failed, _ := s.send("GET", handoff+"/status", nil, jar, nil, http.StatusOK)
	var failure remoteImageResponse
	if json.Unmarshal(failed, &failure) != nil || failure.Status != "failed" || failure.FileID != "" {
		t.Fatal("terminal file error did not prevent a file ID from being exposed for attachment")
	}
	if _, err := db.ExecContext(ctx, `UPDATE files SET data=jsonb_set(data,'{fileUploader,status}','"completed"') WHERE id=$1`, file.ID); err != nil {
		t.Fatal(err)
	}
	attach := map[string]string{"request_id": uuid.NewString(), "product_id": draft.ID, "revision": draft.Revision, "file_id": finalized.FileID}
	result := s.call(bearer, "attach_draft_product_image", attach)
	retry := s.call(bearer, "attach_draft_product_image", attach)
	if result["event_id"] == "" || retry["event_id"] != result["event_id"] {
		t.Fatal("attach retry did not reuse its original audit event")
	}
	var events int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM starter_product_events WHERE product_id=$1 AND action='image-attached'`, draft.ID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("image-attached events = %d (%v)", events, err)
	}

	// A separately admitted intent with a different digest cannot commit a file.
	badDraft, err := (productRepo{db}).create(ctx, owner, productInput{Name: "Incorrect image draft"})
	if err != nil {
		t.Fatal(err)
	}
	prepare["request_id"], prepare["product_id"], prepare["revision"], prepare["sha256"] = uuid.NewString(), badDraft.ID, badDraft.Revision, strings.Repeat("a", 64)
	bad := s.call(bearer, "prepare_draft_product_image_upload", prepare)["handoff_path"]
	s.send("POST", bad, nil, jar, transferHeaders, http.StatusCreated)
	parts.Set("Upload-Offset", "0")
	s.send("PATCH", bad+"/tus", data, jar, parts, http.StatusNoContent)
	for _, attempt := range []struct {
		method, route string
		status        int
	}{
		{"POST", bad + "/tus/complete", http.StatusUnprocessableEntity},
		{"POST", bad + "/tus/complete", http.StatusUnprocessableEntity},
		{"GET", bad + "/status", http.StatusOK},
	} {
		failed, _ := s.send(attempt.method, attempt.route, nil, jar, transferHeaders, attempt.status)
		var rejection remoteImageResponse
		if json.Unmarshal(failed, &rejection) != nil || rejection.Status != "image_mismatch" || rejection.FileID != "" {
			t.Fatal("incorrect digest did not persist its terminal rejection")
		}
	}
	// A PNG header can still decode its dimensions after the body has been truncated.
	truncated := data[:len(data)-10]
	prepare["request_id"], prepare["byte_count"], prepare["sha256"] = uuid.NewString(), strconv.Itoa(len(truncated)), fmt.Sprintf("%x", sha256.Sum256(truncated))
	invalid := s.call(bearer, "prepare_draft_product_image_upload", prepare)["handoff_path"]
	brokenHeaders := transferHeaders.Clone()
	brokenHeaders.Set("Upload-Length", strconv.Itoa(len(truncated)))
	s.send("POST", invalid, nil, jar, brokenHeaders, http.StatusCreated)
	s.send("PATCH", invalid+"/tus", truncated, jar, parts, http.StatusNoContent)
	broken, _ := s.send("POST", invalid+"/tus/complete", nil, jar, brokenHeaders, http.StatusUnprocessableEntity)
	var invalidResult remoteImageResponse
	if json.Unmarshal(broken, &invalidResult) != nil || invalidResult.Status != "invalid_image" || invalidResult.FileID != "" {
		t.Fatal("full decoder did not reject an incomplete PNG with the correct SHA-256")
	}
	s.form("/mcp/oauth/revoke", url.Values{"client_id": {imageTestClient}, "token": {bearer}})
	s.send("HEAD", bad+"/tus", nil, jar, transferHeaders, http.StatusNotFound)
	s.send("POST", bad+"/tus/complete", nil, jar, transferHeaders, http.StatusNotFound)
}
