package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/assurrussa/goauth"
	uploadhost "github.com/assurrussa/gouploads/host"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/features/mcp"
	"github.com/assurrussa/goadmin/features/users"
	"github.com/assurrussa/goadmin/host"
	"github.com/assurrussa/goadmin/migrations"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pgDSN, err := databaseDSN()
	if err != nil {
		return err
	}
	selected := map[string]bool{}
	for _, key := range strings.Split(os.Getenv("ADMIN_MODULES"), ",") {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		switch key {
		case "users", "access", "jobs", "uploads", "queues", "notifications", "realtime", "authmail", "requests", "products", "product-events", "product-events-mcp", "products-mcp", "requests-mcp", "mcp-connections", remoteMCPModuleKey, unpublishModuleKey, requestApproveModuleKey, productDraftModuleKey, productImageModuleKey, remoteImageModuleKey:
			selected[key] = true
		default:
			return fmt.Errorf("unknown admin module %q", key)
		}
	}
	for _, dependency := range [][2]string{
		{"product-events-mcp", "product-events"},
		{unpublishModuleKey, "products"},
		{requestApproveModuleKey, "requests"},
		{productDraftModuleKey, "products"},
		{productDraftModuleKey, "mcp-connections"},
		{productImageModuleKey, productDraftModuleKey},
		{productImageModuleKey, "uploads"},
		{remoteImageModuleKey, productImageModuleKey},
		{remoteImageModuleKey, remoteMCPModuleKey},
		{"products-mcp", "products"},
		{"requests-mcp", "requests"},
		{remoteMCPModuleKey, "mcp-connections"},
	} {
		if selected[dependency[0]] && !selected[dependency[1]] {
			return fmt.Errorf("%s requires explicit %s module", dependency[0], dependency[1])
		}
	}
	baseURL, err := required("ADMIN_URL")
	if err != nil {
		return err
	}
	parsedURL, err := url.Parse(baseURL)
	if err != nil || parsedURL.Host == "" || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
		return errors.New("ADMIN_URL must be an absolute http(s) URL")
	}
	trustedProxyValue := ""
	if selected["product-events-mcp"] || selected[unpublishModuleKey] || selected[requestApproveModuleKey] || selected[productDraftModuleKey] || selected["products-mcp"] || selected["requests-mcp"] {
		trustedProxyValue = os.Getenv("MCP_PAIRING_TRUSTED_PROXY_IP")
	}
	trustedProxy, err := mcp.ParseTrustedProxy(trustedProxyValue)
	if err != nil {
		return fmt.Errorf("MCP_PAIRING_TRUSTED_PROXY_IP: %w", err)
	}
	agentConfig := mcp.Config{Origin: baseURL, TrustedProxy: trustedProxy}
	if selected["mcp-connections"] {
		agentConfig.Catalog, err = mcp.NewCatalog(baseURL)
		if err != nil {
			return err
		}
	}
	var agentAdapter *crud.ReadOnlyAdapter
	if selected["product-events-mcp"] {
		adapterConfig := agentConfig
		if adapterConfig.Catalog != nil {
			adapterConfig.CatalogOwnerModule = "crud.product-events"
		}
		adapter, err := mcp.Adapter(adapterConfig, productEventsResource())
		if err != nil {
			return err
		}
		agentAdapter = &adapter
	}
	csrfSecret, err := required("CSRF_SECRET")
	if err != nil {
		return err
	}
	if len(csrfSecret) < 32 {
		return errors.New("CSRF_SECRET must contain at least 32 bytes")
	}
	setupRaw, err := required("FIRST_ADMIN_SETUP_TOKEN")
	if err != nil {
		return err
	}
	setupToken, err := host.NewFirstAdminSetupToken(setupRaw)
	if err != nil {
		return err
	}

	signing, err := keyRing("GOAUTH_SIGNING_KEY")
	if err != nil {
		return err
	}
	token, err := keyRing("GOAUTH_TOKEN_KEY")
	if err != nil {
		return err
	}
	envelope, err := keyRing("GOAUTH_ENVELOPE_KEY")
	if err != nil {
		return err
	}

	migrationOnly := len(os.Args) > 1 && os.Args[1] == "migrate"
	migrate := os.Getenv("STARTER_MIGRATE") == "1" || migrationOnly
	if migrate {
		if err := migrations.Migrate(ctx, migrations.DatabaseConfig{DSN: pgDSN}, nil); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	usesProductsDB := selected["products"] || selected["product-events"]
	if usesProductsDB && migrate {
		if err := migrateProducts(ctx, pgDSN); err != nil {
			return fmt.Errorf("products migrate: %w", err)
		}
	}
	if migrate && selected["requests"] {
		if err := migrateRequests(ctx, pgDSN); err != nil {
			return fmt.Errorf("requests migrate: %w", err)
		}
	}
	if migrationOnly {
		return nil
	}

	lg := host.DiscardLogger()
	db, err := host.NewPgsqlClient(ctx, host.PgsqlConfig{DSN: pgDSN}, lg)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	tx := host.NewTxManager(db)
	uploadRoot := os.Getenv("UPLOAD_ROOT")
	if uploadRoot == "" {
		uploadRoot = "/data/uploads"
	}
	const csrfCookieName = "csrf_token"
	adminCfg := starterAdminConfig(parsedURL, host.AdminConfigInput{
		BaseDomain: parsedURL.Hostname(), BaseDomainURL: baseURL,
		Domain: parsedURL.Hostname(), DomainURL: baseURL, Addr: ":8080",
		CSRFTokenName: csrfCookieName, CSRFTokenTTL: 24 * time.Hour,
		SessionInactiveTTL: 24 * time.Hour, SessionTTL: 7 * 24 * time.Hour,
		StaticDataRoot: filepath.Dir(uploadRoot),
	})
	adminCfg.CanonicalSessionBackend = "pgsql"
	deps := host.Dependencies{Database: db, TxManager: tx, Logger: lg}
	if os.Getenv("APP_ADMIN_CANONICAL_SESSION_BACKEND") == "redis" {
		redisDSN, readErr := required("REDIS_DSN")
		if readErr != nil {
			return readErr
		}
		redis, createErr := host.NewRedisClient(ctx, host.RedisConfig{DSN: redisDSN})
		if createErr != nil {
			return createErr
		}
		defer func() { _ = redis.Close() }()
		deps.SessionRedis = redis
		adminCfg.CanonicalSessionBackend = "redis"
	}
	cfg := host.Config{
		Admin: adminCfg, Server: host.ServerConfig{Addr: ":8080", AllowOrigins: []string{baseURL}}, FirstAdminSetupToken: setupToken,
		CSRF: host.CSRFConfig{AppDomain: parsedURL.Hostname(), SecretKey: csrfSecret, AllowedOrigins: []string{baseURL}},
		Auth: goauth.Config{Signing: goauth.SigningConfig{Issuer: baseURL, Audience: "goadmin", Keys: signing}, TokenHMACKeys: token, OutboxAEADKeys: envelope, URLBuilder: goauth.URLBuilderFunc(func(_ context.Context, token string) (string, error) {
			return baseURL + "/auth/reset-password?token=" + url.QueryEscape(token), nil
		})},
	}
	modules := make([]host.Module, 0, len(selected)+1)
	var starterDB *sql.DB
	if usesProductsDB || selected["requests"] {
		starterDB, err = sql.Open("pgx", pgDSN)
		if err != nil {
			return err
		}
		defer starterDB.Close()
	}
	if selected["users"] {
		modules = append(modules, host.FeatureModule(users.NewFeature()))
	}
	if selected["access"] {
		modules = append(modules, host.AccessModule())
	}
	var stream host.EventStream
	if selected["realtime"] {
		stream = host.NewEventStream()
		modules = append(modules, host.RealtimeModule(stream))
	}
	var queue host.OutboxRuntime
	if selected["jobs"] {
		queue, err = host.NewOutboxRuntime(tx, db, lg, host.OutboxConfig{Workers: 2})
		if err != nil {
			return err
		}
		modules = append(modules, host.JobsModule(host.JobsConfig{Owned: queue}))
	}
	var transfer *remoteImageTransfer
	if selected["uploads"] {
		if queue == nil {
			return errors.New("uploads requires explicit jobs module")
		}
		uploads, createErr := host.NewLocalUploads(host.LocalUploadsConfig{Root: uploadRoot, BaseURL: baseURL + "/uploads"}, db, tx, queue, stream, lg)
		if createErr != nil {
			return createErr
		}
		uploadConfig := host.UploadsConfig{Repository: uploads.Repositories.FileRepo, Loader: uploads.Repositories.FileLoader, Uploads: uploads.Uploads, Jobs: uploads.Jobs, URLs: host.URLConfigs{FilesBaseURL: baseURL + "/uploads"}}
		policy := productImageUpload{db: db, enabled: selected[productImageModuleKey]}
		uploadConfig.AuthorizeObject = policy.authorizeObject
		if selected[productImageModuleKey] {
			uploadConfig.Strategies = map[string]host.UploadStrategy{productImageObject: policy}
			uploadConfig.Uploads.Service = productImageUploader{
				TaskUploader: uploads.Uploads.Service, db: db, tx: tx,
			}
		}
		if selected[remoteImageModuleKey] {
			store, storeErr := uploadhost.NewTusStore(uploadhost.StorageConfig{
				Driver: uploadhost.StorageDriverLocal,
				Local:  uploadhost.StorageLocalConfig{Root: filepath.Join(uploadRoot, "tmp", "remote-images")},
			}, db)
			if storeErr != nil {
				return fmt.Errorf("initialize private remote image staging: %w", storeErr)
			}
			transfer = &remoteImageTransfer{
				catalog: agentConfig.Catalog, origin: parsedURL, db: db, tx: tx,
				store: store, uploads: uploadConfig.Uploads.Service, files: uploadConfig.Repository,
			}
			prepare, moduleErr := remoteProductImageModule(agentConfig)
			if moduleErr != nil {
				return moduleErr
			}
			modules = append(modules, transfer.module(), prepare)
		}
		modules = append(modules, host.UploadsModule(uploadConfig))
	}
	if selected["queues"] {
		modules = append(modules, host.QueuesModule())
	}
	mail, configErr := starterMailIntegrations(selected)
	if configErr != nil {
		return configErr
	}
	if selected["notifications"] {
		modules = append(modules, host.NotificationsModule(mail.client))
	}
	if selected["authmail"] {
		modules = append(modules, host.AuthMailModule(host.AuthMailConfig{Sender: mail.auth}))
	}
	if usesProductsDB || selected["requests"] {
		if selected["requests"] {
			requests, moduleErr := requestsModule(starterDB)
			if moduleErr != nil {
				return moduleErr
			}
			modules = append(modules, requests)
		}
		if selected["products"] {
			products, moduleErr := productsModule(starterDB, selected["uploads"])
			if moduleErr != nil {
				return moduleErr
			}
			modules = append(modules, products, productSearchModule(starterDB))
		}
		if selected["products-mcp"] {
			read, moduleErr := mcp.Module(agentConfig, productsResource(), productsReader(productRepo{starterDB}))
			if moduleErr != nil {
				return moduleErr
			}
			modules = append(modules, read)
		}
		if selected["requests-mcp"] {
			read, moduleErr := mcp.Module(agentConfig, requestsResource(), requestsReader(requestRepo{starterDB}))
			if moduleErr != nil {
				return moduleErr
			}
			modules = append(modules, read)
		}
		if selected[requestApproveModuleKey] {
			approve, moduleErr := requestApproveModule(agentConfig)
			if moduleErr != nil {
				return moduleErr
			}
			modules = append(modules, approve)
		}
		if selected[unpublishModuleKey] {
			unpublish, moduleErr := productUnpublishModule(agentConfig, selected["product-events"])
			if moduleErr != nil {
				return moduleErr
			}
			modules = append(modules, unpublish)
		}
		if selected[productDraftModuleKey] {
			readDraft, moduleErr := productDraftReadModule(agentConfig, productRepo{starterDB})
			if moduleErr != nil {
				return moduleErr
			}
			editDraft, moduleErr := productDraftModule(agentConfig)
			if moduleErr != nil {
				return moduleErr
			}
			modules = append(modules, readDraft, editDraft)
		}
		if selected[productImageModuleKey] {
			attachment, moduleErr := productImageModule(agentConfig)
			if moduleErr != nil {
				return moduleErr
			}
			modules = append(modules, attachment)
		}
		if selected["product-events"] {
			events, moduleErr := productEventsModule(starterDB, agentAdapter)
			if moduleErr != nil {
				return moduleErr
			}
			modules = append(modules, events)
		}
	}
	if agentConfig.Catalog != nil {
		catalogModule, moduleErr := agentConfig.Catalog.Module()
		if moduleErr != nil {
			return moduleErr
		}
		modules = append(modules, catalogModule)
	}
	if selected[remoteMCPModuleKey] {
		remoteModule, moduleErr := starterRemoteModule(agentConfig.Catalog)
		if moduleErr != nil {
			return moduleErr
		}
		modules = append(modules, remoteModule)
	}
	modules = append(modules, starterDashboardModules()...)
	var runtime *host.Runtime
	modules = append(modules, host.DefinedFeatureModule(host.ModuleDescriptor{Key: "starter.health", Routes: []string{"GET /healthz"}}, healthFeature{ready: func(ctx context.Context) error {
		if runtime == nil {
			return errors.New("admin is not ready")
		}
		return runtime.Readiness(ctx)
	}}))
	runtime, err = host.New(ctx, cfg, deps, modules...)
	if err != nil {
		return err
	}
	defer func() { _ = runtime.Close() }()
	if transfer != nil {
		maintenanceCtx, cancel := context.WithCancel(ctx)
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			transfer.maintain(maintenanceCtx)
		}()
		defer func() {
			cancel()
			<-stopped
		}()
	}
	return runtime.Run(ctx)
}

func starterAdminConfig(origin *url.URL, input host.AdminConfigInput) host.AdminConfig {
	// Give the native store and the MCP observer the same wire name. GoAdmin
	// preserves an explicit __Host- name when applying its production policy.
	input.Env, input.SessionName = "staging", "goadmin_session"
	if origin.Scheme == "https" {
		input.Env, input.SessionName = "production", "__Host-goadmin_session"
	}
	return host.BuildConfig(input, host.PathDefaults{})
}

func required(name string) (string, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	return value, nil
}

func databaseDSN() (string, error) {
	if override := strings.TrimSpace(os.Getenv("DATABASE_DSN")); override != "" {
		return override, nil
	}
	user, err := required("POSTGRES_USER")
	if err != nil {
		return "", err
	}
	password, ok := os.LookupEnv("POSTGRES_PASSWORD")
	if !ok || password == "" {
		return "", errors.New("POSTGRES_PASSWORD is required")
	}
	database, err := required("POSTGRES_DB")
	if err != nil {
		return "", err
	}
	dsn := url.URL{
		Scheme: "postgres", User: url.UserPassword(user, password), Host: "postgres:5432",
		Path: "/" + database, RawQuery: "sslmode=disable",
	}
	return dsn.String(), nil
}

func keyRing(name string) (goauth.KeyRing, error) {
	raw, err := required(name)
	if err != nil {
		return goauth.KeyRing{}, err
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return goauth.KeyRing{}, fmt.Errorf("%s: base64 decode: %w", name, err)
	}
	return goauth.NewKeyRing("v1", goauth.Key{ID: "v1", Material: key})
}
