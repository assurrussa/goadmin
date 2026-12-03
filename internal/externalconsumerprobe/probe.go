package externalconsumerprobe

import (
	_ "embed"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	DefaultProbeModule      = "example.com/goadminprobe"
	DefaultModulePath       = "github.com/assurrussa/goadmin"
	DefaultGoauthModulePath = "github.com/assurrussa/goauth"
	LocalModuleVersion      = "v0.0.0-local"
)

type Config struct {
	ProbeModule          string
	ModulePath           string
	Version              string
	LocalPath            string
	GoauthModulePath     string
	GoauthVersion        string
	GoauthLocalPath      string
	GouploadsLocalPath   string
	GonotifyLocalPath    string
	GowebsocketLocalPath string
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.Version) == "" && strings.TrimSpace(c.LocalPath) == "" {
		return errors.New("external consumer probe: version or local path is required")
	}
	if strings.TrimSpace(c.Version) != "" && strings.TrimSpace(c.LocalPath) != "" {
		return errors.New("external consumer probe: version and local path are mutually exclusive")
	}
	if strings.TrimSpace(c.GoauthVersion) != "" && strings.TrimSpace(c.GoauthLocalPath) != "" {
		return errors.New("external consumer probe: goauth version and local path are mutually exclusive")
	}

	if strings.TrimSpace(c.LocalPath) == "" && (strings.TrimSpace(c.GoauthLocalPath) != "" ||
		strings.TrimSpace(c.GouploadsLocalPath) != "" || strings.TrimSpace(c.GonotifyLocalPath) != "" ||
		strings.TrimSpace(c.GowebsocketLocalPath) != "") {
		return errors.New("external consumer probe: local dependencies require a local target")
	}

	return nil
}

func (c Config) BuildGoMod() (string, error) {
	cfg := c.normalized()
	if err := cfg.Validate(); err != nil {
		return "", err
	}

	var builder strings.Builder
	_, _ = builder.WriteString("module ")
	_, _ = builder.WriteString(cfg.ProbeModule)
	_, _ = builder.WriteString("\n\ngo 1.27.3\n\ntoolchain go1.27.3\n\nrequire ")
	_, _ = builder.WriteString(cfg.ModulePath)
	_, _ = builder.WriteString(" ")
	_, _ = builder.WriteString(cfg.targetVersion())
	_, _ = builder.WriteString("\n")

	switch {
	case cfg.GoauthVersion != "":
		_, _ = builder.WriteString("require ")
		_, _ = builder.WriteString(cfg.GoauthModulePath)
		_, _ = builder.WriteString(" ")
		_, _ = builder.WriteString(cfg.GoauthVersion)
		_, _ = builder.WriteString("\n")
	case cfg.GoauthLocalPath != "":
		_, _ = builder.WriteString("require ")
		_, _ = builder.WriteString(cfg.GoauthModulePath)
		_, _ = builder.WriteString(" ")
		_, _ = builder.WriteString(LocalModuleVersion)
		_, _ = builder.WriteString("\n")
	}

	if cfg.LocalPath != "" {
		_, _ = builder.WriteString("\nreplace ")
		_, _ = builder.WriteString(cfg.ModulePath)
		_, _ = builder.WriteString(" => ")
		_, _ = builder.WriteString(strconv.Quote(filepath.Clean(cfg.LocalPath)))
		_, _ = builder.WriteString("\n")
	}

	if cfg.GoauthLocalPath != "" {
		_, _ = builder.WriteString("replace ")
		_, _ = builder.WriteString(cfg.GoauthModulePath)
		_, _ = builder.WriteString(" => ")
		_, _ = builder.WriteString(strconv.Quote(filepath.Clean(cfg.GoauthLocalPath)))
		_, _ = builder.WriteString("\n")
	}

	for _, dep := range []struct{ module, path string }{
		{"github.com/assurrussa/gouploads", cfg.GouploadsLocalPath},
		{"github.com/assurrussa/gonotify", cfg.GonotifyLocalPath},
		{"github.com/assurrussa/gowebsocket", cfg.GowebsocketLocalPath},
	} {
		if dep.path != "" {
			_, _ = builder.WriteString("replace " + dep.module + " => " + strconv.Quote(filepath.Clean(dep.path)) + "\n")
		}
	}

	return builder.String(), nil
}

func (c Config) BuildProbeTest() (string, error) {
	cfg := c.normalized()
	if err := cfg.Validate(); err != nil {
		return "", err
	}

	content := strings.ReplaceAll(runnableProbeTest, DefaultModulePath, cfg.ModulePath)
	content = strings.ReplaceAll(content, DefaultGoauthModulePath, cfg.GoauthModulePath)

	return content, nil
}

//go:embed testdata/archive_action_test.go
var archiveActionTest string

func (c Config) BuildArchiveTest() string {
	cfg := c.normalized()
	content := strings.ReplaceAll(archiveActionTest, DefaultModulePath, cfg.ModulePath)
	return strings.ReplaceAll(content, DefaultGoauthModulePath, cfg.GoauthModulePath)
}

const runnableProbeTest = `package probe

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	goauth "github.com/assurrussa/goauth"
	"github.com/assurrussa/goauth/postgres"
	"github.com/gofiber/fiber/v3"

	_ "github.com/assurrussa/goadmin/features/access"
	_ "github.com/assurrussa/goadmin/features/admission"
	_ "github.com/assurrussa/goadmin/features/profile"
 _ "github.com/assurrussa/goadmin/features/sso"
	_ "github.com/assurrussa/goadmin/features/authmail"
	_ "github.com/assurrussa/goadmin/features/jobs"
	adminuploads "github.com/assurrussa/goadmin/features/uploads"
	_ "github.com/assurrussa/goadmin/features/queues"
	_ "github.com/assurrussa/goadmin/features/notifications"
	_ "github.com/assurrussa/goadmin/features/realtime"
	_ "github.com/assurrussa/goadmin/features/operations"
	_ "github.com/assurrussa/goadmin/features/users"
	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/features/mcp"
	adminhost "github.com/assurrussa/goadmin/host"
	adminhosttest "github.com/assurrussa/goadmin/hosttest"
	adminmigrations "github.com/assurrussa/goadmin/migrations"
	"github.com/assurrussa/goadmin/toolkit/datagrid"
	_ "github.com/assurrussa/goadmin/toolkit/formvalidator"
)

func TestReadOnlyMCPAdapter(t *testing.T) {
	resource := mcp.Resource{
		Path: "/agent/events", Name: "events", Description: "Read your activity.", RecordIDDescription: "Event ID.",
		Permission: adminhost.NewPermissionKey("events", "read"),
		Detail: &mcp.Detail{ToolName: "get_event", Description: "Read one event.",
			ID: mcp.Parameter{Name: "event_id", Kind: mcp.PositiveID, Description: "Event ID."},
			Fields: []mcp.Field{{Key: "action", Kind: mcp.Text, Description: "Recorded action."}}},
	}
	adapter, err := mcp.Adapter(mcp.Config{Origin: "http://localhost:8080"}, resource)
	if err != nil || adapter.BasePath != resource.Path || adapter.Build == nil {
		t.Fatalf("assemble read-only MCP: %v", err)
	}
	const origin = "http://localhost:8080"
	catalog, err := mcp.NewCatalog(origin)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := mcp.Adapter(mcp.Config{Origin: origin, Catalog: catalog, CatalogOwnerModule: "crud.journal"}, resource)
	if err != nil || bound.ExpectedOwnerModule != "crud.journal" {
		t.Fatalf("bind read-only MCP to the registered owner: %v", err)
	}
	if _, err := catalog.Module(); err != nil {
		t.Fatal(err)
	}
	if err := mcp.RunStdioWithConfig(t.Context(), mcp.StdioConfig{Origin: origin}); err == nil {
		t.Fatal("an empty resource set must be rejected before opening stdio")
	}
	var _ func(context.Context, string, string) error = mcp.RunStdio
}

func TestWritableFieldConstraints(t *testing.T) {
	name := crud.Field{Key: "name", Label: "Name", Type: "text", Create: true, Update: true, MaxLength: new(2)}
	amount := crud.Field{Key: "amount", Label: "Amount", Type: "number", Create: true, Update: true, Minimum: new(0.5)}
	if err := name.ValidateConstraints("🙂🙂"); err != nil {
		t.Fatal(err)
	}
	if err := amount.ValidateConstraints(0.5); err != nil {
		t.Fatal(err)
	}
	if name.ValidateConstraints("🙂🙂🙂") == nil || amount.ValidateConstraints(0) == nil {
		t.Fatal("constraints must reject values outside their declared bounds")
	}
}

func TestParameterizedActionContract(t *testing.T) {
	type input struct {
		Reason string ` + "`json:\"reason,omitempty\"`" + `
	}
	type row struct{}
	reason := crud.ActionParam{Key: "reason", Label: "Reason", Type: "textarea", Required: true, TrimSpace: true, MaxLength: new(2)}
	action := crud.ActionWithParams[row, input](
		crud.Action[row]{Key: "unpublish", Label: "Unpublish", Permission: adminhost.NewPermissionKey("products", "unpublish")},
		[]crud.ActionParam{reason},
		func(context.Context, adminhost.Actor, string, string, input) error { return nil },
	)
	meta, err := json.Marshal(action)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(meta), "\"trimSpace\":true") || !strings.Contains(string(meta), "\"maxLength\":2") {
		t.Fatalf("unexpected action metadata: %s", meta)
	}
	if value, err := reason.Normalize("\u0085🙂🙂 "); err != nil || value != "🙂🙂" {
		t.Fatalf("unexpected normalized reason %q, %v", value, err)
	}
}

func TestReadWithActionsContract(t *testing.T) {
	type row struct { Subject string ` + "`json:\"subject\"`" + ` }
	type record = crud.Record[row]
	permission := adminhost.NewPermissionKey("requests", "approve")
	var definition = crud.WithActionsDefinition[row]{
		Key: "requests", BasePath: "/requests", Title: "Requests",
		Permission: adminhost.NewPermissionKey("requests", "read"),
		Fields: []crud.Field{{Key: "subject", Label: "Subject", Type: "text", Read: true}},
		ListColumns: []crud.ListColumn{{Key: "subject", Sortable: true}},
		List: func(context.Context, adminhost.Actor, datagrid.Filtered) ([]record, int, error) { return nil, 0, nil },
		Get: func(context.Context, adminhost.Actor, string) (record, error) { return record{}, crud.ErrNotFound },
		Authorize: func(context.Context, adminhost.Actor, crud.Operation, record) error { return crud.ErrDenied },
		Actions: []crud.Action[row]{{Key: "approve", Label: "Approve", Placement: crud.Detail, Permission: permission,
			Run: func(context.Context, adminhost.Actor, string, string) error { return nil }}},
	}
	module, err := crud.NewWithActions(definition)
	if err != nil { t.Fatal(err) }
	if module.Descriptor().Key != "crud.requests" { t.Fatal("unexpected module key") }
}

func TestReadOnlyResourceContract(t *testing.T) {
	type event struct {
		Action string ` + "`json:\"action\"`" + `
	}
	type record = crud.ReadOnlyRecord[event]
	definition := crud.ReadOnlyDefinition[event]{
		Key: "events", BasePath: "/events", Title: "Events",
		Permission: adminhost.NewPermissionKey("events", "read"),
		Fields: []crud.Field{{Key: "action", Label: "Action", Type: "text", Read: true}},
		Columns: []datagrid.Column{{Key: "action", Label: "Action", Type: "text", Sortable: true}},
		List: func(context.Context, adminhost.Actor, datagrid.Filtered) ([]record, int, error) {
			return nil, 0, nil
		},
		Get: func(context.Context, adminhost.Actor, string) (record, error) {
			return record{}, crud.ErrNotFound
		},
		Authorize: func(context.Context, adminhost.Actor, record) error { return crud.ErrDenied },
	}
	module, err := crud.NewReadOnly(definition)
	if err != nil { t.Fatal(err) }
	_, err = crud.NewReadOnlyWithAdapter(definition, crud.ReadOnlyAdapter{
		BasePath: "/agent/events",
		Build: func(*adminhost.App, crud.ReadOnlyReader) (*adminhost.Extension, error) { return adminhost.NewExtension(), nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if module.Descriptor().Key != "crud.events" {
		t.Fatalf("unexpected module key %q", module.Descriptor().Key)
	}
}

func TestHostActorCommandContract(t *testing.T) {
	want := adminhost.Actor{AdminID: 42, SubjectID: "123e4567-e89b-12d3-a456-426614174201"}
	withActor, err := adminhosttest.WithActor(want)
	if err != nil {
		t.Fatal(err)
	}

	harness := adminhosttest.NewApp(t)
	key := adminhost.NewPermissionKey(adminhost.PermissionDomainUsers, adminhost.PermissionActionUpdate)
	guardCalled := false
	harness.ExpertGuard(key.Domain, key.Action, func(c fiber.Ctx) error {
		guardCalled = true
		return c.Next()
	})
	wrapper := adminhost.WrapApp(harness.App)
	type command struct {
		Name string
	}
	var gotActor adminhost.Actor
	var gotName string
	handlers := adminhost.Command(wrapper, key, func(c fiber.Ctx, actor adminhost.Actor, input command) error {
		current, ok := wrapper.CurrentActor(c)
		if !ok || current != actor {
			return fiber.ErrUnauthorized
		}
		gotActor = actor
		gotName = input.Name
		return c.SendStatus(fiber.StatusNoContent)
	})
	app := fiber.New()
	app.Post("/", withActor, handlers[0], handlers[1])
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader("{\"name\":\"updated\"}"))
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusNoContent || !guardCalled || gotActor != want || gotName != "updated" {
		t.Fatalf("unexpected command result: status=%d guard=%v actor=%+v name=%q",
			response.StatusCode, guardCalled, gotActor, gotName)
	}
}

func TestDashboardPublicContract(t *testing.T) {
	loader := func(_ context.Context, actor adminhost.Actor) (adminhost.DashboardContent, error) {
		return adminhost.DashboardContent{
			Metrics: []adminhost.DashboardMetric{{Key: "owner", Label: adminhost.DashboardText{Text: "Owner"}, Value: actor.SubjectID}},
			Status: &adminhost.DashboardStatus{
				Text: adminhost.DashboardText{Text: "Current", RU: "Актуально", EN: "Current"}, Tone: "info",
			},
		}, nil
	}
	extension := adminhost.NewExtension().WithDashboardCards(adminhost.DashboardCard{
		Key: "consumer.summary", Title: adminhost.DashboardText{Text: "Summary"},
		PermissionKey: adminhost.NewPermissionKey("dashboard", "read"),
		Links: []adminhost.DashboardLink{{Label: adminhost.DashboardText{Text: "Profile"}, Href: "/auth/profile"}},
		Load: loader,
	})
	content, err := loader(t.Context(), adminhost.Actor{AdminID: 42, SubjectID: "123e4567-e89b-12d3-a456-426614174201"})
	if extension == nil || err != nil || len(content.Metrics) != 1 || content.Status.Tone != "info" {
		t.Fatal("dashboard registration must use supported facade types only")
	}
}

func TestRecordSearchPublicContract(t *testing.T) {
	extension := adminhost.NewExtension().WithSearchProviders(adminhost.SearchProvider{
		Key: "consumer.reports",
		Title: adminhost.SearchText{Text: "Reports", RU: "Отчёты"},
		PermissionKey: adminhost.NewPermissionKey("reports", "read"),
		Search: func(_ context.Context, actor adminhost.Actor, query string, limit int) ([]adminhost.SearchItem, error) {
			if actor.IsZero() || query == "" || limit == 0 {
				return nil, nil
			}
			return []adminhost.SearchItem{{Key: "weekly", Title: "Weekly report", Href: "/reports/weekly"}}, nil
		},
	})
	if extension == nil {
		t.Fatal("record search must use supported facade types only")
	}
}

func TestHostNavigationContract(t *testing.T) {
	source := adminhost.NavigationSource{Path: "/reports", QueryKeys: []string{"period"}}
	const query = "/reports?period=week"
	if got := source.ReturnHref(query + "&unexpected=1"); got != query {
		t.Fatalf("unexpected normalized return href: %q", got)
	}
	if got := source.WithReturn("/reports/detail/42", query); got != "/reports/detail/42?returnTo=%2Freports%3Fperiod%3Dweek" {
		t.Fatalf("unexpected report detail href: %q", got)
	}
	if got := source.ReturnHref("/other?period=week"); got != "/reports" {
		t.Fatalf("unexpected report fallback: %q", got)
	}
}

func TestMenuAnyPermissionKeysContract(t *testing.T) {
	key := adminhost.NewPermissionKey("users", adminhost.PermissionActionUpdate)
	item := adminhost.Item{Href: "/students", AnyPermissionKeys: []adminhost.PermissionKey{key}}
	if !item.PermissionKey.IsZero() || item.AnyPermissionKeys[0] != key {
		t.Fatal("any-of menu visibility must be additive to the legacy key")
	}
}

func TestHostAuthAdapterAndMigrationContract(t *testing.T) {
	var adapter *adminhost.AuthAdapter
	membershipErr := adapter.RequireActiveAdmin(context.Background(), goauth.SubjectID{})
	if !errors.Is(membershipErr, adminhost.ErrAdminMembershipUnavailable) {
		t.Fatal("uninitialized membership guard must fail closed")
	}
	_, err := adminhost.NewAuthAdapter(adminhost.AuthAdapterConfig{
		Runtime: goauth.Config{}, NotificationSender: goauth.NotificationSenderFunc(nil),
		NotificationWorker: postgres.NotificationWorkerConfig{},
	})
	if err == nil {
		t.Fatal("missing PostgreSQL dependencies must fail closed")
	}
	err = adminmigrations.Reset(
		context.Background(),
		adminmigrations.DatabaseConfig{},
		nil,
		postgres.ResetConfirmation("wrong"),
	)
	if !errors.Is(err, postgres.ErrResetConfirmationRequired) {
		t.Fatalf("unexpected reset validation error: %v", err)
	}

	_, err = adminhost.New(context.Background(), adminhost.Config{}, adminhost.Dependencies{})
	if err == nil {
		t.Fatal("missing admin PostgreSQL must fail closed")
	}
	_ = (*adminhost.Runtime).App
	_ = adminmigrations.Migrate
	// Optional SSO enrollment uses host-owned, read-only canonical status and a
	// separate explicit local-only reauthentication action.
	var _ func(*adminhost.App, fiber.Ctx) (adminhost.IdentityLinkEligibility, error) = (*adminhost.App).LocalIdentityLinkEligibility
	var _ func(*adminhost.App, fiber.Ctx, string, string) (bool, error) = (*adminhost.App).HasExternalAdminIdentity
	var _ func(*adminhost.App, fiber.Ctx) error = (*adminhost.App).LogoutLocalAdminAuth
	if adminhost.IdentityLinkStale == adminhost.IdentityLinkFresh ||
		adminhost.IdentityLinkNotLocal == adminhost.IdentityLinkFresh {
		t.Fatal("identity link eligibility states collapsed")
	}
}

type audioStrategy struct{}

func (audioStrategy) CanUpload(context.Context, adminhost.UploadContext) error {
	return errors.New("compile-only strategy refuses runtime uploads")
}

func (audioStrategy) GetConfig(context.Context, adminhost.UploadContext) *adminhost.FileUploadConfig {
	return &adminhost.FileUploadConfig{
		MaxFileSize: 50 * 1024 * 1024,
		AllowedExtensions: []string{".mp3", ".wav"},
		AllowedMimeTypes: map[string][]string{
			".mp3": {"audio/mpeg"},
			".wav": {"audio/wav", "audio/x-wav", "audio/vnd.wave"},
		},
		UploadDir: "audio",
	}
}

func (audioStrategy) GetAfterJobs(context.Context, adminhost.UploadContext) ([]adminhost.FileEventAfterJob, error) {
	return nil, nil
}

func TestCustomUploadStrategyContract(t *testing.T) {
	var strategy adminhost.UploadStrategy = audioStrategy{}
	module := adminuploads.New(adminuploads.Config{
		Strategies: map[string]adminhost.UploadStrategy{"meditation-audio": strategy},
	})
	if module.Descriptor().Key != "uploads" {
		t.Fatal("custom strategies must use the canonical uploads module")
	}
}
`

func (c Config) normalized() Config {
	cfg := c
	cfg.ProbeModule = strings.TrimSpace(cfg.ProbeModule)
	cfg.ModulePath = strings.TrimSpace(cfg.ModulePath)
	cfg.Version = strings.TrimSpace(cfg.Version)
	cfg.LocalPath = strings.TrimSpace(cfg.LocalPath)
	cfg.GoauthModulePath = strings.TrimSpace(cfg.GoauthModulePath)
	cfg.GoauthVersion = strings.TrimSpace(cfg.GoauthVersion)
	cfg.GoauthLocalPath = strings.TrimSpace(cfg.GoauthLocalPath)
	cfg.GouploadsLocalPath = strings.TrimSpace(cfg.GouploadsLocalPath)
	cfg.GonotifyLocalPath = strings.TrimSpace(cfg.GonotifyLocalPath)
	cfg.GowebsocketLocalPath = strings.TrimSpace(cfg.GowebsocketLocalPath)

	if cfg.ProbeModule == "" {
		cfg.ProbeModule = DefaultProbeModule
	}
	if cfg.ModulePath == "" {
		cfg.ModulePath = DefaultModulePath
	}
	if cfg.GoauthModulePath == "" {
		cfg.GoauthModulePath = DefaultGoauthModulePath
	}

	return cfg
}

func (c Config) targetVersion() string {
	if strings.TrimSpace(c.Version) != "" {
		return strings.TrimSpace(c.Version)
	}

	return LocalModuleVersion
}
