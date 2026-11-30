# Releasing goadmin

This module is published as `github.com/assurrussa/goadmin`.

## v0.35.0 design and MCP candidate

The [candidate acceptance record](docs/design-mcp-acceptance.md) maps the
requirements to tests, operator screenshots and measured results.

Run `make publish-readiness VERSION=v0.35.0` on the committed candidate.
Exercise the default and topbar packs with the real starter. Install the
[HTTPS smoke prerequisites](examples/starter/README.md#confirmed-product-withdrawal), then run
`python3 scripts/starter-smoke/confirmed-https.py --candidate --draft-mcp` with the
default PostgreSQL session backend and with `--sessions redis`.

For comparable browser evidence, run
`SMOKE_PRODUCT_EVENTS_MCP=1 SMOKE_DELEGATED_MCP=1 make starter-smoke KEEP=1`. With the printed
run directory in `RUN_DIR`, capture the reference and companion pages in one
authenticated browser session for each pack.

```sh
for pack in default topbar; do
  node scripts/starter-smoke/design-reference.mjs "$RUN_DIR" "$pack" --with-pages
done
```

Compare the measurements with the v0.33.0 budgets in
[the implementation notes](docs/implementation-notes.md#design-and-multi-resource-mcp-candidate).
The design-pages check measures keyboard focus, event listeners and requests
over ten dialog cycles. Keep the run credentials private. Stop the disposable
instances with `make starter-smoke-down RUN_ID=<printed-id>`.

Before tagging, [deploy the starter with Dokploy Compose](examples/starter/README.md#deploy-the-source-starter-on-dokploy)
and verify the candidate through its HTTPS proxy with one active web process.
Record its origin, commit, image digest,
trusted peer, session backend, consent, revocation and original-UUID lookup.
After the tag resolves publicly, use `make release-readiness VERSION=v0.35.0`
and `python3 scripts/starter-smoke/confirmed-https.py --published v0.35.0 --draft-mcp`.
The local proxy uses a private test CA and its results cover local deployment.

## v0.33.0 request review queues

Run `make starter-smoke` on the release candidate. The Chromium scenarios
exercise request decisions, read-only access and stale revisions in both
presentation packs. On the merged release commit, run
`make publish-readiness VERSION=v0.33.0` with the test PostgreSQL and Redis
services described in [local release checks](docs/ci.md). Tag that commit
after the checks pass.

Once the tag resolves through the public Go proxy, run
`make release-readiness VERSION=v0.33.0`. From a clean checkout of that tag,
follow [Review a request](examples/starter/README.md#review-a-request) in
published mode. Approve one request and reject another with a reason. Check
the status and rejection reason on the cards, then return to the filtered queue.
From `examples/starter`, inspect the decisions in the demo database. Match the
IDs from the two card URLs, and check the operator, decision time and reason.

```sh
docker compose exec -T postgres sh -c 'exec psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"' <<'SQL'
SELECT request_id, status, admin_id, decided_at, reason
FROM starter_request_decisions ORDER BY request_id;
SQL
```

## v0.32.1 MCP pairing guidance

See the [v0.32.1 changes](CHANGELOG.md#v0321). Before tagging the reviewed
revision, run the starter's [candidate HTTPS scenarios](examples/starter/README.md#confirmed-product-withdrawal)
with PostgreSQL and Redis sessions. Run `make publish-readiness VERSION=v0.32.1`
on the merged commit and tag that commit when the checks pass.

Once the tag resolves publicly, run `make release-readiness VERSION=v0.32.1`
and `python3 scripts/starter-smoke/confirmed-https.py --published v0.32.1`.
The latter builds the starter and stdio client against the published GoAdmin
module and exercises the browser confirmation flow over HTTPS.

## v0.32.0 candidate

This release adds confirmed actions to the existing `features/mcp` package.
The starter withdraws an owned product and records the operator's reason.
Sportsite publishes a reviewed draft exercise behind an independent flag.

Before creating the single tag, run `make publish-readiness VERSION=v0.32.0`.
Complete the local HTTPS Firefox and stdio scenarios for both hosts. Use a
single application process, canonical PostgreSQL and Redis sessions, and the
same candidate revision for both hosts. The starter commands are in its
[withdrawal guide](examples/starter/README.md#confirmed-product-withdrawal).
Obtain the required GitHub review and verify the merged revision.

After tagging, run `make release-readiness VERSION=v0.32.0` and the starter
HTTPS smoke with `--published v0.32.0`. Pin that published version in
Sportsite, validate with its workspace disabled and deploy with exercise
writes off. Verify Sportsite's actual HTTPS ingress, trusted proxy address,
pairing and native operator login before enabling the write flag.

## Current Baseline

- The [latest GitHub release](https://github.com/assurrussa/goadmin/releases/latest)
  identifies the current published version. Hosts upgrade their module pin and
  rebuild their own application to deploy it.

- Go 1.27.3 is the minimum. Modular host assembly is a breaking source API:
  migrate hosts to `host.New`, explicit modules and `host.AdminConfig`.
- The current root module pins published GoAuth `v0.18.0` (schema 16), including the
  companion MFA and assisted-recovery APIs, without a sibling replacement. Verify the resulting
  natural dependency graph with the release gates below.
- GoNotify v0.5.0 changes `host.NotificationManager` to
  `transport.Transport`; `host.NewNotificationManager` now takes
  `host.NotificationConfig` and returns `(NotificationManager, error)`. Its
  published tag replaces the former local override. Outbox core and
  PostgreSQL backend are aligned at v0.17.0, retaining the API
  supporting no-attempt authorization deferral.
- Apply the additive notification dispatch-key migration before starting jobs.
  Drain legacy external-delivery jobs that lack an email sender; these payloads
  fail permanently under the retry-safe transport contract. Legacy dispatch
  identity falls back to the worker's stable outbox job ID.

- The clean-history baseline was published as v0.7.0.
  Old history, PRs and tags remain in the private history archive; do not move
  or rewrite them. Verify the new remote tag and public module independently.
- Current `go.mod` pins GoAuth v0.18.0, GoNotify v0.6.0 and gossoclient v0.6.1.
  GoInertia v0.11.1 retains protocol v2 by default, matching the embedded v2 frontend. GoCache
  resolves v0.2.2. GoDI resolves v0.11.1; GoLogger retains its existing compatible pin.
- `VERSION` is intentionally unset by default. Pass the exact planned or
  published tag for release gates; do not rewrite existing tags.
- Resource verification requires Node.js 22.13+ on the 22.x line or Node.js
  24+.
- Release readiness requires reachable PostgreSQL and Redis services for the
  `integration`-tagged test suite. Configure the test connection environment
  before running the release gate; it fails when either service is unavailable.
- Release readiness also requires `govulncheck` on `PATH`. Install
  `golang.org/x/vuln/cmd/govulncheck` separately before running the gate.
- Keep module path unchanged: `module github.com/assurrussa/goadmin`.
- The root dependency graph has no local replacements. GoUploads is pinned to
  published v0.13.0 and GoWebSocket to v0.2.1. The nested starter keeps explicit
  source-mode overrides; its published Docker build removes them all.
  Published verification rejects every replacement and legacy shared/Redis module.
- The frontend advisory gate and its current zero-finding result are reviewed
  in [docs/dependency-advisory-review.md](docs/dependency-advisory-review.md).

## v0.30.0 CRUD record editing

- Declarative CRUD edit forms can save and return to the originating list,
  preserving search, filters, sort order, page size and page. Save and Enter
  keep the editor open when the user still has edit access.
- On a revision conflict, the editor combines independent changes and lets the
  user choose a value for each field changed by both writers. The next explicit
  save writes the result. Reusing a write-only value requires confirmation.
- Upgrade the GoAdmin module and rebuild the host to serve the updated embedded
  assets. Hosts that supply their own client bundle must rebuild it against the
  matching CRUD renderer. This release uses the existing host API and schema.

## v0.29.0 navigation and record editing

- Ctrl/Cmd + K opens a searchable list of the signed-in user's sections and
  account links in either bundled layout.
- User and administrator edit forms can return to the originating list after
  a confirmed save, preserving its search, filters, sort, page size and page.
- Collapsed table filters show individually removable, localized labels.
- Upgrade the GoAdmin module and rebuild the host to pick up the embedded
  assets. This version uses the existing host API and database schema.

## v0.28.0 Ocean and compact filters

- The embedded admin defaults to the Ocean gradient for primary actions in
  light and dark modes. Host branding and saved accent choices take precedence.
- Tables keep one filter beside search on wider screens and group multiple
  filters or narrow layouts behind the filters button. An empty search can
  clear search and filters together while preserving sort, page size and columns.
- Hosts receive these changes when rebuilding with the updated Go module.
  The release uses the existing host API and database schema.
- The frontend toolchain pins a patched picomatch fork for its declared
  dependencies. See the [advisory review](docs/dependency-advisory-review.md#picomatch-in-the-v0280-frontend-toolchain)
  for the package origin, compatibility checks and scope.

## v0.26.2 dependency patch

- Updates GoDI to v0.11.1 across root and `examples/starter` (deterministic module
  ordering, eager matching validation, nested `dig.In` cycle guards).
- The committed candidate passed `make check` and clean consumer verification.
  Do not rewrite existing tags.

## v0.26.1 security patch

- Updates the embedded admin build to Vite 6.4.5 and scopes a temporary
  minimatch 11.0.1 override to its three development-tool consumers. See the
  [advisory review](docs/dependency-advisory-review.md) for compatibility and
  exposure limits. Hosts need to update their GoAdmin module and rebuild their
  own bundles to consume the patch; publishing alone changes no running service.
- The committed candidate passed `make publish-readiness VERSION=v0.26.1`;
  the published tag passed `make release-readiness VERSION=v0.26.1`, including
  its anonymous published clean-consumer check. Do not rewrite existing tags.

## PR #85 dependency upgrade preparation — historical

- Root and starter select published GoAuth v0.17.0, including its compatible
  compression fixes: klauspost/compress v1.20.2 and brotli v1.2.7. Rebuild the
  host with Go 1.27.3 or newer. This addresses the dependency behind the called
  GO-2026-6865 finding; the final candidate must pass a fresh vulnerability scan.
- The canonical GoAuth schema advances from 14 through 15 to 16. The existing
  public migration facade delegates these additive migrations to GoAuth before
  GoAdmin storage. Do not copy or edit upstream migration bytes.
- Before migration, verify a recoverable database backup and all existing
  signing, encryption, MFA and notification keys. Stop and join older writers
  and notification workers; migrate once, then start only schema-16-compatible
  writers/workers. Preserve queued envelopes, receipt IDs and original deadlines.
  Do not resend notifications, extend expiry or reset auth state as an upgrade.
- GoAuth v0.15.0/v0.16.0 binaries reject schema 16. A binary-only downgrade is
  not a rollback. Do not use destructive development Reset/Down in production.
  Restoration requires a reviewed pre-upgrade backup plus keys and accounting
  for subsequent writes and external queue ownership.
- New OIDC exact-request MFA step-up remains opt-in. The dependency update alone
  does not enable mandatory MFA, alter host freshness policy or extend password
  auth_time, central session identity or absolute expiry. See the upstream
  [upgrade contract](https://github.com/assurrussa/goauth/blob/v0.17.0/RELEASING.md).
- Apply PR #85's additive branding-gradient migration before the new binary;
  existing installations keep a solid accent until a second color is selected.
- No new GoAdmin release version is selected here. Historical proposed versions
  below are not instructions to reuse an existing tag. Verify remote tags, then
  run the final publish-readiness gate with the exact unused version. Source
  preparation is not publication, downstream acceptance or production rollout.

## v0.21.0 proposed candidate — not published or release-ready

- Includes the merged session-maintenance APIs and browser coordinator for local
  and optional SSO sessions: versioned capability negotiation, rendered-login
  epoch fencing, owner-before-provider renewal, CSRF repair and passive idle
  leases within immutable login limits. Navigation cancels queued commands but
  keeps maintenance running; stale negotiated pages cannot replace the document.
- Host extensions can adopt `adminFetch`, `createAdminAxios` and
  `ensureSessionReady` from `@admin-core/http`. Mutations are not automatically
  replayed after authentication repair. Rebuild extensions from the same source
  version and verify host-specific flows; see
  [client embedding](docs/embedding-client.md) and
  [browser sessions](docs/browser-auth-sessions.md).
- Updates only transitive `qs` 6.16.0 to 6.16.1 within Inertia's declared range,
  with rebuilt embedded assets; see the dated
  [advisory reassessment](docs/dependency-advisory-review.md).
- Requires Go 1.27.3 or newer to address the standard-library `crypto/x509`
  advisory [GO-2026-6809](https://pkg.go.dev/vuln/GO-2026-6809). Hosts on Go
  1.27.2 must upgrade their build toolchain before consuming this candidate;
  rebuild and redeploy existing binaries to receive the standard-library fix.
- This proposal is not publication, release readiness, downstream acceptance or
  deployment. Run `make publish-readiness VERSION=v0.21.0` on the final candidate
  tree and complete review and agreed acceptance before separately authorized
  publication. Then run `make release-readiness VERSION=v0.21.0` against the exact
  immutable published tag. Earlier merged PR checks do not replace these gates.

## v0.20.3 published baseline

- Propagate successfully validated Raw JSON user edits to the host rich-text
  model while leaving controlled external updates silent. Readonly and disabled
  editors reject raw-content mutation; invalid syntax and schema preserve the
  existing document and host model. Raw input must be a document object, not a
  primitive, HTML string, array, or non-document node.
- The regression covers the real `FormRichTextField` save/remount path, normalized
  JSON/HTML empty content, and protected states. Hosts must rebuild their admin
  extension assets and verify their own save/reload persistence workflow.
- This baseline includes Raw JSON model propagation; it does not include the
  proposed v0.21.0 session-maintenance APIs or qs advisory patch. Publication
  does not establish downstream host acceptance or deployment.

## v0.20.2 published baseline

- Includes safe admin navigation continuation after session recovery (PR #71).
  Raw JSON model propagation is not included in this tag.

## v0.20.1 published baseline

- Align optional SSO link and recovery CSRF cookie writes with the native admin
  session cookie domain, path, Secure and SameSite policy. A recovery must replace
  the existing browser proof rather than create a differently scoped duplicate;
  duplicate-cookie rejection and canonical session/RBAC checks remain intact.
- Run `make publish-readiness VERSION=v0.20.1` on the final source tree. After
  the separately authorized tag resolves publicly, run
  `make release-readiness VERSION=v0.20.1` against that exact tag. Library
  publication does not establish downstream host acceptance or deployment.

## v0.20.0 published baseline

- Align root and starter with published GoAuth v0.15.0; align the root SSO SDK
  with published gossoclient v0.6.1. These pins do not enable mandatory MFA
  or change host SSO policy.
- The published tag passed its exact-tag `make release-readiness VERSION=v0.20.0`
  gate. Do not infer deployment from library publication.

## v0.14.0 historical candidate

- Adds the explicit, optional `features/admission` component. Hosts choose
  invitation-only or project-pending mode; no existing host enables it automatically.
- The trusted callback must verify issuer, subject, project and client. Pending
  canonical accounts receive no native admin membership, role or local password.
- Role grants require explicit current operator authority and per-role permission.
  Activation rechecks the grant and role snapshot inside the canonical transaction.
- Adds `20261018100000_create_admin_admissions.sql` to the normal GoAdmin
  migration runner. It creates enrollment, invitation and append-only audit tables;
  it does not modify existing accounts or enable SSO admission. Preserve a
  restorable backup and allow ordinary PostgreSQL DDL locks during migration.
- Requires the strict provisioning API selected for GoAuth `v0.12.0` (schema 14).
  Publication and the final dependency pin were proposed prerequisites; a
  local candidate replacement was development evidence only.
- See [SSO admission](docs/sso-admission.md) for the host-owned proof adapter,
  moderation, invitation binding and off-mode contract. Actual host enrollment
  acceptance is separate from synthetic component tests.
- The candidate prescribed `make publish-readiness VERSION=v0.14.0`, followed
  by the exact published consumer gate. This is historical planning, not
  evidence of publication and not the v0.20.0 gate.

## v0.13.0 historical scope

- Opt-in assisted account recovery with independently verified identity, a
  dedicated canonical permission, fresh operator proof and encrypted delivery.
- Local MFA settings with locally generated QR codes, one-time recovery-code
  display and explicit handling of unavailable or uncertain outcomes.
- Owner-only read-only role preview intersects selected-role permissions with
  actual authority, revalidates canonical ownership and denies mutations.
- Shared Russian/English UI, clearer sidebar parent/child selection and shared
  shell, control and card theme tokens. Compact/comfortable density and optional
  branding examples remain opt-in; see [the branding example](docs/theme-customization.md).
- Replace the GoAuth development pseudo-version with published `v0.11.0`
  (commit `34d747a6134ffe2303785f9f54655fda7b5ef067`). Other dependency pins
  remain unchanged. Rebuild embedded assets and consuming host bundles together.

For hosts on GoAuth schema 13, the canonical migration applies the additive
13→14 assisted-recovery invitation step. Older schemas also require their
intervening GoAuth migrations. The development pseudo-version already used
schema 14; changing that pin does not itself add another schema step. Preserve
published migration bytes, canonical accounts, credentials, projections, audit
history and encryption key rings. Keep a restorable pre-upgrade database backup
with its matching keys. Stop/join older notification workers and coordinate
writers before migration; resume only schema-14-compatible binaries. Mixed older
writers/workers are unsupported. Preserve queued delivery IDs and deadlines.

GoAuth migration does not downgrade storage. Schema-13 GoAuth v0.10.0 rejects
schema 14: rolling back only the GoAdmin binary is insufficient. Use a reviewed
schema-compatible binary or restore the pre-upgrade snapshot and matching keys,
accounting for subsequent writes. Reset/Down is destructive development/test
behavior, never a production rollback. Review adopted MFA/recovery policies and
drain or invalidate affected recovery mail before removing recipient policy.
See [assisted recovery](docs/assisted-recovery.md) and the pinned
[GoAuth upgrade contract](https://github.com/assurrussa/goauth/blob/v0.11.0/RELEASING.md).

The pre-tag gate is `make publish-readiness VERSION=v0.13.0`; the published-tag
consumer gate remains pending until a separately approved publication. Earlier
validation records below retain their original version and source scope.

## Custom upload strategy acceptance

The additive `host.UploadsConfig.Strategies` map and its
`features/uploads.Config` alias must compile in the clean consumer probe.
Verify reserved/invalid names and nil/typed-nil strategies fail assembly, map
mutation cannot alter the module, and bootstrap retains all four built-in
strategies. Client tests must prove audio metadata uses canonical TUS completion
and task status. Built-in policies remain unchanged; full MP3/WAV acceptance
requires the published GoUploads v0.11.0+ dependency and `original_only` mode.
Do not use a candidate replacement as published-release evidence.

## Upload migration upgrades

Starting with v0.9.1, the public `migrations.Migrate` runner installs the
published GoUploads canonical migration filesystem after GoAdmin core, using
`goadmin_uploads_goose_db_version`. It excludes only the base `files` migration
already owned by GoAdmin. No upstream SQL is copied or rewritten. The separate
ledger is required because upstream upload migration versions collide with
unrelated GoAdmin migration versions.

For a normal existing GoAdmin-only installation, pause upload writes/workers,
run the public migration command, and resume traffic only after success. The
canonical SQL creates upload sessions, durable finalization tombstones and
deletion plans, adds lifecycle indexes and a single-active-primary-file index,
and backfills unclassified legacy image/video/document types. Existing IDs,
files, queues and explicit file types (including audio) are retained. Plan for
ordinary PostgreSQL DDL/backfill locks on populated tables.

Duplicate active primary files for one object intentionally fail migration;
resolve the host's intended primary-file assignment explicitly, then retry.
The failing lifecycle migration rolls back its own DDL/backfill; a preceding
session migration may already be committed. Never delete or choose user data
automatically to satisfy this check.

If a host independently installed lifecycle SQL under a different migration
ledger, review and reconcile that history explicitly before adopting this
runner. Object existence is not proof of an equivalent schema, so the runner
does not guess or mark those migrations applied. Public `Reset` remains a
confirmed development/test auth reset and preserves all upload state and its
ledger, allowing a subsequent `Migrate` without replaying lifecycle SQL.

Required regressions cover a fresh public facade, a previous-GoAdmin schema,
repeat migration, reset preservation, duplicate-primary rollback/retry, and
native TUS create/PATCH/complete (including retry) through `NewLocalUploads`
with a custom audio policy. A reader-only upload test cannot establish durable
TUS schema readiness.

## Supported External Surface

The supported embedding surface is intentionally narrow:

- `github.com/assurrussa/goadmin/host`
- `github.com/assurrussa/goadmin/migrations`
- `github.com/assurrussa/goadmin/hosttest`
- `github.com/assurrussa/goadmin/features/operations`
- `github.com/assurrussa/goadmin/features/access`
- `github.com/assurrussa/goadmin/features/admission`
- `github.com/assurrussa/goadmin/features/profile`
- `github.com/assurrussa/goadmin/features/sso`
- `github.com/assurrussa/goadmin/features/jobs`
- `github.com/assurrussa/goadmin/features/uploads`
- `github.com/assurrussa/goadmin/features/queues`
- `github.com/assurrussa/goadmin/features/notifications`
- `github.com/assurrussa/goadmin/features/realtime`
- `github.com/assurrussa/goadmin/features/authmail`
- `github.com/assurrussa/goadmin/features/crud`
- `github.com/assurrussa/goadmin/features/mcp`
- `github.com/assurrussa/goadmin/features/users`
- `github.com/assurrussa/goadmin/toolkit/datagrid`
- `github.com/assurrussa/goadmin/toolkit/formvalidator`

`reference/externalconsumer` is the machine-readable source of truth. Future
feature or toolkit packages must be added there explicitly before they are
stable public SDK.

## Full Run

From the repository root:

```sh
make
```

This runs the mutating preparation phase and then verification:

- `go mod tidy`
- `go generate ./...`
- `go fmt`, `gofumpt`, and `gci`
- `golangci-lint run --fix`
- `python3 scripts/check-doc-snippets.py`
- `go mod tidy -diff`
- non-mutating `gofumpt` and `gci` checks
- `go vet ./...`
- `golangci-lint run`
- one `go test -race -cover -count=1 ./...` pass
- `resources` admin UI check: client-bootstrap and extension-manifest tests,
  Vitest component tests, non-mutating ESLint and Prettier checks, `npm ci`,
  `npm run type-check`, and `npm run build-only`

Consumer validation is explicit. `make externalconsumer-local` uses only the
current GoAdmin replacement and the declared dependencies;
`make externalconsumer-candidates` requires selected dependency paths for
development. Both run with `GOWORK=off` and empty `GOFLAGS`,
so a developer workspace or ambient Go flags cannot satisfy its imports.
The normal `make check` does not require live integration services or online
vulnerability lookups.

Commit the generated `public/dist` output together with admin UI source changes.
Published consumers embed these files and do not run Vite during a Go build.
Use `make resources` to rebuild and verify the client before committing it.

Repeated race stress and HTML coverage artifacts are explicit diagnostics:
`make test-race` and `make cover-html`. Do not stack them onto a successful
`make check` unless a release investigation specifically requires them.

For a non-mutating verification pass after preparation, run:

```sh
make check
```

## Release Readiness

Repository source-policy scans ignore generated caches and dependency trees.
The v0.5 auth and migration boundary was breaking; all published tags remain
immutable. The local starter under `examples/starter` is a source-checkout
smoke path, not a published-consumer check.

Before tagging, run the complete local publish gate:

```sh
make publish-readiness VERSION=<next-goadmin-tag>
```

This release-only gate also requires `externalconsumer-public-deps-local` and
runs the full `integration`-tagged suite, focused
negative secret-handling tests, `govulncheck ./...`, and
`npm audit --audit-level=high`. The integration suite requires reachable test
PostgreSQL and Redis services. The vulnerability and npm advisory checks need
network access. Local verification is the default. The manual-only hosted
workflow can run the canonical checks, live PostgreSQL/Redis integration suite,
and anonymous public-dependency consumer on demand; push and pull-request
events do not launch it. Release security and published-tag checks remain
explicit release gates. See [local checks and manual CI](docs/ci.md).

After that exact tag is published and resolves without local replacements, run:

```sh
make release-readiness VERSION=<tag>
```

If you need to validate a sibling `goauth` checkout before publishing it, use:

```sh
make externalconsumer-candidates GOAUTH_LOCAL_PATH=../goauth GONOTIFY_LOCAL_PATH=../gonotify
```

## Host Consumer Validation

To scan a site checkout as a host consumer from this repo:

```sh
make import-policy-site SITE_REPO="$SITE_REPO"
```

After publishing, host repos should remove local replaces and run their own
published-module gates. The expected site gate is:

```sh
cd "$SITE_REPO"
task platform:published-check GOAUTH_VERSION=<published-goauth-tag> GOADMIN_VERSION=<published-goadmin-tag>
```

## Release-Visible Behavior

- `goadmin/host` is the stable embedding and extension facade.
- `host.NewAuthAdapter` is the only supported auth DI entrypoint. Hosts pass it
  through `Dependencies.Auth`; no host constructs goauth repositories directly.
- `host.WithRolePresets` delegates canonical idempotent role policy seeding to
  `goauth`; feature packages keep ownership of their concrete presets.
- `goadmin/migrations.Migrate` installs canonical goauth storage, the
  complete goadmin host schema, and canonical GoUploads lifecycle storage in order. It never resets a v0.1 schema.
- `goadmin/migrations.Reset` accepts only the typed goauth reset confirmation
  and is restricted to explicit development/test state reset.
- `goadmin/features/users` is optional and must be registered by the host.
- Built-in admin auth, sessions, roles, permissions, handlers, UI assets,
  seeders, and runtime wiring stay goadmin-owned.
- `host.App.CurrentActor` is the narrow request actor accessor; it must not grow
  into a session, role, or permission dump.
- `host.NewSubjectPermissionChecker` is the stable transport-neutral RBAC
  bridge. Reuse it through `Dependencies.SubjectPermissions`; do not
  rebuild goauth role repositories inside external features.
- `host.WithUploadTransport` may use a transport-specific `TusStore`; nil keeps
  the canonical admin store. No transport may inherit generic delete routes.
- The exported rich-text form contract must keep allowlists, typed media
  selection and invalid-content handling source-compatible.
- Tailwind semantic utilities used by embedded features must resolve to the
  active light/dark palette; tablet widths must not hide the rich-text toolbar.
- `host.Extension.WithPublicRegister` is only a mount hook. The registered
  internal route must still perform its own authentication.
- Multi-root admin UI builds must pass source-manifest tests and emit
  `dist/admin-extensions.manifest.json`. Hosts with structured client
  requirements are validated automatically by `host.New` against `Config.Public`.
  Production CSS must include utility classes that occur only in extension
  source roots; the materializer-generated Tailwind sources are part of this
  gate.
- The locked admin dependency graph must pass `npm audit --audit-level=high`
  through the publish/release readiness gates; release readiness does not accept
  known high or critical findings.
- First-admin setup may use an opaque host-configured static token or the
  hash-only generated one-time token flow. Static tokens retain no raw value
  and generated tokens require a secure `/dev/tty`, `0600` file, or protected
  descriptor. An existing canonical local account is reused only after its
  current password is verified; its credentials and security version remain
  unchanged. Nullable optional canonical profile fields must remain valid when
  read through the string-valued admin projection. Release tests must prove raw
  tokens are absent from stdout, stderr, and application logs.
- `NewAdminSeed` requires an explicit `AdminSeedAccount`; no release may restore
  built-in email/password credentials.
- The browser `createInertiaApp` entrypoint is client-only. `renderToString`
  belongs in a separate SSR server entrypoint and must not be configured in
  `resources/src/js/app.ts`.
- A host dev proxy must route `/.admin-extensions/` to the Vite service; a
  backend redirect for that generated module prevents the client graph from
  reaching `app.mount`.

## Notes

- Do not treat `bootstrap`, `adminapp`, `di`, `http/*`, `infrastructure/*`,
  `shared`, or `seeders` as stable public SDK for new host projects.
- Do not treat `features/*` or `toolkit/*` as wildcard support. Only packages
  listed in `reference/externalconsumer` are stable.
- If module publication is not available, stop after publish-readiness and keep
  host consumer switching pending.
- Publish and validate the compatible goauth tag before the goadmin release. Remove
  every local `replace` before committing or tagging. Publication is not a
  production deployment.

## Anonymous dependency acceptance

Use
`make externalconsumer-anonymous-local GOAUTH_LOCAL_PATH=../goauth GONOTIFY_LOCAL_PATH=../gonotify`
for explicitly selected candidate validation. This creates fresh
HOME/module/build caches, disables authentication/workspaces/direct VCS and
uses the public Go proxy. Only GoAdmin and the dependency paths explicitly
passed by the caller are replaced; no sibling paths are selected by default.
The complete declared graph is downloaded and
checked before and after the consumer test; goshared and goredis are forbidden.

Before tagging, `make externalconsumer-public-deps-local` uses the current
GoAdmin checkout as its only replacement. It does not inject a newer GoAuth or
read sibling paths, and checks the natural declared dependency graph. This is
mandatory in `publish-readiness`; a candidate-only graph cannot pass it.
Neither publish nor post-publication release readiness runs the candidate
consumer. Removing development replacements and updating the dependency pins
therefore leaves no implicit sibling-checkout requirement in either gate.

After tags resolve, `make externalconsumer-published VERSION=<tag>` uses the
same isolation with no source replacements and no injected goauth requirement.
The optional probe CLI goauth-version flag is a compatibility diagnostic, not
the publication gate. A blocked public resolution is a failed gate, never a
reason to reuse developer credentials/cache. Publication and visibility changes
are separate maintainer actions after checks pass.

The admin-owned HTTP cutover removes assurrussa/gofiber entirely. Host code
must use host.Server/ServerHandler and construct the signer with
host.NewCSRFService. Its Request/Token/Claims types are available from host.
Generic CSRF middleware and its IsProd/CookieNameCSRFToken/
CookieNameRefreshToken/ExcludePaths config fields are removed; admin cookie
configuration and Origin policy remain in the installed bootstrap. Adapt host
source before publishing the corresponding breaking contract change.

### Hosts that already own upload migrations

`migrations.MigrateWithHostManagedUploads(ctx, cfg, db)` is the explicit facade
for an established host-owned upload schema and ledger. It installs canonical
auth and GoAdmin core, but does not execute, adopt, or stamp GoUploads migrations.
Before calling it, the host must verify and apply every migration from its pinned
GoUploads dependency, including future additions, and serialize its full pack.
The default `migrations.Migrate` remains unchanged and manages uploads itself.
Do not switch an existing canonical upload ledger to host management without a
separate reviewed ownership transition. This API itself moves no data or history.

### Any-of menu visibility acceptance

The additive `host.Item.AnyPermissionKeys` field must compile in the anonymous
consumer probe. Verify empty/one/multiple keys, each allowed action, denied and
zero/partial keys, AND composition with `PermissionKey`, nested and hidden items,
merge/registry isolation, shared breadcrumbs, and menu-based login landing.
Permission fields must stay absent from JSON. This changes navigation only;
endpoint authorization, role grants, existing superadmin/nil-checker behavior,
and explicit deep-link redirects remain unchanged.

## Current-page recovery — released in v0.12.0

Recovery is opt-in through the trusted host endpoint and
`host.EnableExternalAdminRecovery`. It preserves mounted drafts and requires
manual resubmission; no rejected business mutation is retained or replayed.
External bindings reside in the encrypted native journal. Preserve its keys,
owner/version fences and canonical revocation checks. Legacy rows without a
binding require one explicit external login after their proof expires.
Coordinate application-node rollout and rollback with the host endpoint; older
nodes must not overwrite the new journal records. See
[external proof recovery](docs/external-proof-recovery.md) for the full contract.

The v0.12.0 release retains the GoAuth `v0.8.0` pin. These release notes do
not select a newer dependency. Rebuild and verify embedded frontend assets and
the consuming host at the final selected source before release, using the
existing gates above. The optional login-provider slot from
[PR #35](https://github.com/assurrussa/goadmin/pull/35) is included in this
v0.12.0 release. It is unavailable in older v0.11.1 builds. Verify downstream
hosts against the selected published version using the existing gates above.

## External-session admission

The additive host admission/validity API is included in v0.11.1. Its dependency/rollback
contract is described in [external-browser-admission.md](docs/external-browser-admission.md). It retains the pinned GoAuth API, adds no public package/import path,
and does not enable a host SSO mode. Publish GoAdmin only after its exact-candidate
publish-readiness, agreed browser acceptance, and final review pass. Verify the
published tag with release-readiness. Real RP consumer and end-to-end SSO
acceptance follow in consuming projects using the released libraries; library
publication does not establish that acceptance.

Optional SSO enrollment is described in [the admission contract](docs/sso-admission.md).
This candidate needs the matching strict GoAuth provisioning API before activation.

## Optional profile presentation candidate

The supported `github.com/assurrussa/goadmin/features/profile` package adds
explicit per-field SSO presentation, local by default, and a manual-refresh
contract. It is an unreleased candidate; no release readiness is claimed.
See [profile presentation](docs/profile-presentation.md) for source pins,
privacy, migration and host callback/native-login sequencing.

## Optional browser SSO adapter

`github.com/assurrussa/goadmin/features/sso` is an explicitly selected feature.
It uses gossoclient without adding admin concepts to that SDK. No SSO feature
means no provider discovery, SSO routes, new required configuration or migrations.
Local membership and canonical links remain authoritative; email never auto-links.
See `docs/sso-adapter.md` for the integration and verification contract.
