# goadmin Project Context

Last updated: 2026-11-06.

## Current Role

`goadmin` is the standalone embedded admin subsystem for Go hosts. It uses
`github.com/assurrussa/goadmin` as its module path. The current checkout pins
`github.com/assurrussa/goauth v0.18.0` as the canonical auth/RBAC Runtime.
GoAuth resolves published v0.18.0 (schema 16), gossoclient v0.6.1 and
GoNotify v0.6.0 without replacements;
GoUploads resolves published v0.13.0.
GoNotify uses `transport.Transport` and NotifyHub rather than its
removed direct-delivery manager. Core and PostgreSQL Outbox pins are v0.17.0,
including the no-attempt `DeferAt` contract required for authorization outages.
Realtime resolves the
published `gowebsocket v0.2.1` dependency. GoCache resolves v0.2.2. GoInertia
v0.11.2 retains its protocol v2 default, matching the embedded frontend.

The module is intended to be consumed by clean host applications through a small
supported package list. Do not model future host integration as copying
`goadmin` internals into a product repository.

## Stable Public Surface

The machine-readable source of truth is
`reference/externalconsumer.SupportedPackages`.

Stable embedding packages:

- `github.com/assurrussa/goadmin/host`
- `github.com/assurrussa/goadmin/migrations`

Stable test support:

- `github.com/assurrussa/goadmin/hosttest`

`hosttest.WithActor(host.Actor)` returns test-only Fiber middleware and a
validation error. A positive admin ID and a valid nonzero canonical subject ID
are required. It supplies a fresh identity-only session per request for
`CurrentActor` and `Command`, with no roles or permission grants. Test guards
remain explicit; production authentication and RBAC are unchanged.
`WithSessionAdmin` retains its ID-only behavior for existing tests. The generated
clean-consumer probe exercises the actor and typed command using public imports.

Stable reusable feature packages:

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

Stable host-support toolkits:

- `github.com/assurrussa/goadmin/toolkit/datagrid`
- `github.com/assurrussa/goadmin/toolkit/formvalidator`

When this list changes, update `reference/externalconsumer/packages.go`,
`reference/externalconsumer/imports.go`, `README.md`, `RELEASING.md`, and this
file together.

## Host Facade Contract

`host/` is the supported embedding boundary.

`host.New(ctx, Config, Dependencies, modules...)` is the assembly boundary.
`Config.Admin` uses `AdminConfig`; core security config stays separate from
module configuration. A minimal core needs PostgreSQL, signing/token/journal
keys and CSRF config. Optional `Dependencies.Auth`, sessions and clients are
borrowed. A borrowed auth adapter must use the core pool. Empty modules mean
only auth, membership/current RBAC, sessions/CSRF, secure setup, basic profile
and the UI shell.

Module packages access/jobs/uploads/queues/notifications/realtime/authmail
explicitly mount built-in capabilities. Uploads, queues and notifications
require jobs; authmail uses GoAuth's own encrypted queue. `FeatureModule`
adapts existing users/operations/product features. `DefinedFeatureModule`
declares owned routes and literal `RouteNamespaces` for conflict validation.
Namespaces reserve the path and all descendants for every HTTP method. Built-in
access owns `/admins`, `/roles` and `/permissions`; uploads owns `/files` and
`/uploads`, queues owns `/queues`, notifications owns `/notifications`. Core
owns `/public` and `/test` in every environment. Realtime and authmail use
explicit claims. Parameter and catch-all intersections fail preflight
conservatively; GET claims include HEAD ownership. Claims are relative to the
admin mount; namespaces must be literal paths. Duplicate keys, missing/cyclic
dependencies and client bundle drift fail assembly. No dependent module is
implicitly enabled. `Config.Public` defaults to the ready embedded bundle;
custom bundles are verified against feature requirements automatically.

`Runtime.Run` starts server and owned workers once. Unexpected exits cancel,
drain and join sibling workers. `Close` closes only owned wrappers after joining;
`Readiness` checks running state, PostgreSQL and owned queue readiness.
JobsConfig.Borrowed never starts/drains/closes a host queue; JobsConfig.Owned
explicitly transfers worker supervision to Runtime. AuthMailConfig.BorrowedWorker
keeps already supervised host auth delivery external.

Notifications borrow a GoNotify `transport.Transport`. The existing
`host.NotificationManager` alias names this contract; its factory now takes
`host.NotificationConfig` (NotifyHub config) and returns `(NotificationManager,
error)`. Construction validates URL/key/security without contacting the gateway
or starting workers. Remote HTTP requires explicit `AllowInsecureHTTP`; default
remote connections use HTTPS. NotifyHub acceptance confirms persistence, not
provider delivery. Authmail remains independent: its sender must not persist
plaintext auth codes/tokens in a downstream queue.

Admin producers generate a dispatch ID once when staging a job and snapshot the
email sender, recipients and rendered title/body in the payload. Per-recipient,
per-channel gateway keys survive retries. Inbox rows use a unique
`(admin_id, dispatch_key)`; replay returns the existing ID without resetting read
state. GoNotify's job classifies permanent failures, quota `Retry-After`,
no-attempt authorization deferral and transient retry. Legacy jobs without a
dispatch ID use the stable outbox job ID supplied by the worker; execution
without either identity fails before persistence. Old external-delivery payloads
without an email sender fail permanently, so drain those candidate jobs before
upgrading. The payload's
metadata remains in the admin inbox and is not forwarded to NotifyHub.

Realtime authenticates `GET /ws` before HTTP 101 through the current browser
session and a typed `WithUserIDExtractor`. Stream identity is the admin projection
UUID. `realtime.New(nil)` creates an independent stream for each runtime;
shutdown drains its handler, closes that stream, then stops HTTP. A supplied
stream is borrowed. Successful explicit logout closes only the same runtime's
sockets for the verified canonical subject/session pair, fencing concurrent
authentication and delayed upgrades. Browser/token rotation preserves that key;
independent logins stay connected. This adds no cross-replica or global/password/
membership revocation policy; external proof deadlines remain unchanged. `Runtime.Close` also drains realtime when Run never started.
Hosts that stop the server directly use `Server.Shutdown(ctx)` to receive drain
errors; direct Fiber App shutdown invokes a bounded fallback hook.

`ServerConfig.ReadTimeout`, `WriteTimeout` and `IdleTimeout` configure HTTP
deadlines. Zero selects 10s/10s/120s; negative values fail assembly. These do not
replace the WebSocket library's frame, ping/pong and queue limits. The client
uses plain JSON text frames; the exact schemas and close-code contract are in
[`realtime-client.md`](realtime-client.md).

PostgreSQL is the default canonical browser backend and stores both Fiber
sessions and the encrypted owner/version journal. Redis remains explicit.
Session cleanup is bounded and cancellable. No account or module data is reset
when switching backend or disabling modules. GoAuth disabled delivery is explicit:
email/reset routes and controls are absent, password/profile flows retain audit.

The typed SDK exposes canonical Actor, guards, rendering, logger and extensions;
`Command[T]` binds typed commands after current authorization. Business services
belong to feature constructors. Declarative CRUD is available through `features/crud`; see [CRUD resources](crud.md).
Its fields require matching scalar DTO types, and its list/data responses retain
current creation authorization and typed errors. Shared client dependencies use
`FeatureDescriptor.ClientReferences`; unique ownership remains in
`ClientRequirements`.

Writable CRUD fields can declare `MaxLength` for text or `Minimum` for numbers.
The embedded form and the Go write path use those declarations. Reading a
record permits existing values outside a newly introduced write bound.

Hosts can attach typed text parameters to record commands with
`crud.ActionWithParams`. The command dialog and server use the Go parameter
metadata for normalization and validation. The Products starter demonstrates
this contract by recording an unpublish reason in the same transaction as
the conditional status change.

`crud.NewReadOnly` adds a list and detail page with a single row DTO, read
permission and record policy. Read-only lists accept up to 100 rows and share
record authorization and projection with the standard resource. Personal
views remain writable per administrator. The independent `product-events`
starter module demonstrates an immutable journal with no CSV or domain writes.
The optional `product-events-mcp` starter pilot binds this same reader to a
local stdio client. Each call resolves a grant tied to the approving native
session and checks current role preview, resource permission and ownership.

`crud.NewWithActions` exposes revisioned list and detail pages, personal views
and explicitly declared single-record commands. The host owns the domain
transition and audit. All three CRUD declarations can derive ordered columns
from readable fields using `ListColumns`. The optional starter `requests` module
demonstrates the workflow. See [operator decisions](crud.md#review-records-created-by-the-application).

A stdio client may select 1–32 explicit resource paths on one origin via its
version 1 config. Each path owns its grant. The optional `mcp.Catalog` binds
declarations to the running handlers for one runtime and serves
`/agent-connections`. Read connections belong to the actor; confirmed
connections belong to the originating native login. Keep one active web
process. The starter demonstrates Products, its journal and unpublish action,
and the independent Requests queue. See [confirmed actions](confirmed-actions.md).

The optional public `features/mcp` module registers explicitly selected read
operations. Its shared stdio client discovers the declared tools and projections
at the configured resource path. AuthHub-capable resources opt in separately.
Delegated reads recheck the canonical link, login lineage and current external
proof without refreshing it. Browser renewal in that login preserves the original
consent deadline. Configuration and an independent host example are in
[CRUD resources](crud.md#offer-read-access-to-an-mcp-client).

New scoped capabilities can use `mcp.ReadOperation` for a single search or
detail tool or `mcp.DelegatedModule` for an independently authorized mutation.
The host declares the operation ID, version, object scope and required rights.
This registration leaves existing resource paths and tool sets intact.
PostgreSQL permission templates remember the selected operation and policy.
Applying a template checks current authorization and fills the consent form.
The operator explicitly approves the grant.

Delegated commands check admission immediately before dispatch and run the
domain write and audit through the transaction that stores the receipt. A
successful revoke prevents new admissions and token refresh. Work already
admitted can finish. Status recovery uses the original UUID. An absent or
inaccessible receipt leaves the outcome unknown.

## Dashboard summaries

The core dashboard renders authorized descriptors immediately and reads values
through guarded `GET /dashboard/data`. Queues contribute stored/failed job counts
only with the queues module and read permission; notifications contribute the
current administrator's unread count only with that module. Neither is a worker
health assertion. Host extensions add plain-text, shared-renderer cards through
`WithDashboardCards`, without changing the mandatory Feature/Registry contracts
or requiring a host frontend build. Providers receive copied `host.Actor` and a
two-second standard context, with at most four concurrent loads. Card/link
authorization precedes loading. Registration errors fail assembly.

The UI retains successful same-owner values as stale after provider failure,
removes omitted cards and clears all data on owner change. Manual refresh has a
per-admin browser opt-in for visible-only minute refresh. See
[dashboard cards](dashboard.md) for the public callback, permission and lifecycle
contract. The supported package list and database schema are unchanged.

## Personal table workflows

The assembled runtime opts users, admins, roles, permissions, active jobs and
failed jobs into personal table workflows. Other grids retain their existing
behavior unless explicitly configured. One `goadmin_admin_preferences` table
stores versioned JSONB by administrator and fixed resource namespace; native
session identity owns every read/write. CAS conflicts do not overwrite another
tab. Payloads are limited to 64 KiB and 20 private named views per resource.

Views capture search, filters, sorting, page size and ordered visible columns;
rows, page number and selected IDs are never persisted. Explicit URL/history
state takes priority over a default view. Selection retains up to 100 exact
string IDs across paging/sorting, and resets on query/view/resource/session
changes. New read-only CSV exports use current visible columns and the existing
decorator masking: filtered up to 10,000 rows, or selected up to 100. The original
`/users/export` retains its fixed legacy schema.
The owned HTTP server uses a bounded 16 KiB read/header buffer so a selected
export of 100 UUIDs fits alongside the native session cookie.

Bulk user delete/restore excludes active administrators. Each item joins
canonical status, projection and audit in one transaction; subject locks order
membership creation against status changes. Creating new membership rechecks
current active status. Queue commands retain transactional audits, and live
leased jobs cannot be removed. Partial results distinguish success, ineligible,
failure, unknown and unprocessed; unknown results stop the batch without replay.
Role preview suppresses mutation metadata and native mutation fences still apply.

Each saved view and the table preferences carry their own `knownColumns`
snapshot. Reconciliation drops removed fields and appends newly configured
columns in configuration order while retaining intentionally hidden fields.
Legacy documents without a snapshot adopt the current schema as a baseline;
their hidden columns remain hidden. Reads never persist this reconciliation.
Named views show unsaved changes until an explicit successful save, including
after a save conflict. Queue pages refresh authoritative counts through guarded,
uncached `GET /queues/stats` after confirmed commands. Failed refreshes retain
the previous values with a stale-data message; session changes discard them.

## Record editing navigation

Users and administrators share an internal edit-form layout. Save and Enter
keep the form open. “Save and return to list” opens the originating grid after
a confirmed save if the same actor and record are still active and the draft
has no newer edits. This action and the explicit list/cancel links restore the
grid query through the optional client-only `returnTo` parameter. Targets must
be root-relative and match the same resource list exactly. Direct links fall
back to that list.
The server never uses this parameter as a redirect target. Internal GET visits
ask before leaving a dirty form, including while a save is in flight. Browser
Back/Forward cannot be cancelled and no draft is stored. Handled update
failures use the non-field `errors.form` bag, retaining
input/dirty state instead of triggering Inertia success. Unknown outcomes never
trigger automatic replay. The two bundled edit forms send a fresh attempt ID
with every PUT. Its redirect reads only that attempt's feedback for the same
session and record. A missing or mismatched confirmation keeps the draft open
and asks the operator to refresh before retrying. Confirmed success emits one
notification.

## Optional users feature

The users feature keeps read access as the common route precondition; editing
requires `users/update`, and deletion/restoration require `users/delete`.
Existing email is readonly without authmail, and crafted unavailable email
changes are rejected before canonical or projection writes. Supported user
profile updates join the existing canonical transaction and projection SQL
executor; an unknown commit result is not automatically retried.

CSV export includes matching users independently of visible page size, capped
at 10,000 rows. Search, supported filters and sorting use the same user repository
query as the list. `X-Goadmin-Export-Truncated: true` reports a larger matching
set and the client warns after downloading; exports are not cached. The client
uses a same-origin file download rather than an Inertia page visit, using the
grid's synchronized URL state. Selection does not change export scope. CSV cell
values retain the existing literal policy, including formula-like strings.

## Storage And Migrations

`goauth` owns canonical auth/RBAC storage. `goadmin/migrations.Migrate` invokes
the canonical runner first, then installs goadmin projections, files,
queues, notifications, hash-only first-admin setup tokens, and the users
projection. `Migrate` detects v0.1 and returns
`postgres.ErrLegacySchemaRequiresReset` without deleting data.

`goadmin/migrations.Reset` requires `postgres.ConfirmResetAuthState` and is only
for an explicit development/test reset. It removes canonical auth state plus
admin/user projections but preserves unrelated files and queue tables. The old
`Run`, `RunWithConfig`, and feature-specific users migration facades are not in
the supported public surface.

The embedded profile uploader owns `DELETE /auth/profile/avatar`. The endpoint
requests deletion through the host-supplied gouploads service and schedules
the internal `admin_preview_detach` job. Its database update uses the observed
version and preview ID so a late detach cannot clear a different preview. The
default local uploader soft-deletes the file and enqueues the job in one
database transaction, then unlinks the physical file after commit. Preview binding rechecks owner, finalization and the observed binding under a
row lock in the shared transaction. Only linkage fields change; uploader/preset
metadata is preserved. Self profile edits write canonical profile only.

## Custom canonical upload strategies

`host.UploadsConfig.Strategies` adds named host policies to the existing full
`/files` handler; `features/uploads.Config` exposes the same field. Assembly
validates names against `[a-z][a-z0-9_-]{0,63}`, rejects nil/typed-nil strategies
and reserves `avatar`, `rich-text`, `default`, `image-uploader`. The module
snapshots the map and makes a fresh map for each assembly; the actual strategy
instances are borrowed and must support concurrent calls. Bootstrap validates
again before registering built-ins and the custom contexts.

`host.UploadsConfig.AuthorizeObject` can add an authenticated, object-level
decision before selecting a strategy for the canonical `/files` routes. The
hook receives the actual object, the actor and the requested action. It runs
alongside the existing route permissions. The starter uses it to require the
draft image context for product objects and to reject deletion of an attached
file. PostgreSQL enforces the same deletion invariant against concurrent writes.

The full `uploadFiles` client already accepts an open string category; `audio`
is forwarded without narrowing that contract. HTTP responses retain GoUploads'
numeric-string `fileType` (`"7"` for audio); the client preserves it. MP3/WAV
requires a custom context
with domain authorization and explicit MIME/extension/size constraints, plus
GoUploads v0.11.0+ in `ProcessingOriginalOnly` mode. Built-in upload policies
retain their old allowlists. The normal TUS complete, task status, finalization,
replacement and deletion routes are reused. Isolated `WithUploadTransport` and
`uploadPendingWithTus` remain quarantine/domain-finalizer tools, not an audio
pipeline. No media editor/player contract changes are included.

## Admin client bundle

Core appearance settings follow the administrator account: theme
system/light/dark, RU/EN locale and default/compact/comfortable density. Personal
documents use `goadmin_admin_preferences` under `ui.appearance`, with the same
owner-scoped CAS boundary as table preferences but an independent typed schema.
Anonymous theme and locale use a separate device document. Login hydrates the
verified account before paint; logout discards private drafts and pending work.
The legacy shared browser choices are not imported into an account automatically.
Admin/auth headers cycle System/Light/Dark with one button, retaining live OS
updates while System is selected. Settings have a grouped
sidebar and mobile section selector, retaining existing section hash URLs.

Core branding adds installation-wide name, accent, light/dark link colors,
canvas backgrounds and PNG logos. Missing link/canvas groups in a PUT preserve
the stored values. A full reset returns both modes to inherited project values.
An optional second HEX stop creates a fixed 135-degree sRGB gradient. Both stops
are one draft value during conflict resolution and short-lived branding recovery.
Primary fills and navigation highlights use image tokens; text, borders and focus
retain solid colors. Decorative gradient tint is restricted to built-in headers
and auth shells. DataGrid hover/selection uses uniform opaque tints across all
cells, including sticky columns. Original stops are persisted, with contrast-adapted fills.
The editor requires `branding:read`/`branding:update`, uses explicit Apply and
isolated preview, and commits configuration, images and audit atomically under
CAS. Logos accept bounded PNG/JPEG input, normalized to PNG in PostgreSQL; no
uploads/jobs module is required. Only published variants are served anonymously
from `/public/branding/light` and `/public/branding/dark`, with ETag revalidation.
This does not expose arbitrary file IDs or draft/history assets.

Each runtime owns a pinned GoCache RCU whole-brand snapshot. It checks versions
every two seconds and loads images only on change; healthy instances target
convergence within five seconds. Failed refreshes retain the previous snapshot.
A committed save returns its saved values even when local application is delayed.
Open pages receive a new brand on navigation/reload. Shutdown joins admitted
operations and the cache before the runtime closes its auth dependencies.
The host continues selecting the build-time presentation pack. See
[theme customization](theme-customization.md#account-settings-and-installation-branding).

The default UI uses neutral light surfaces, graphite dark surfaces and the Ocean
gradient for primary actions. An installation inheriting the stock accent gets
Ocean even when it adds functional extensions. A custom host palette or saved
installation accent takes precedence. Built-in buttons default to a 4px radius;
other shared controls use 8px and cards use 12px. Shell shadows default to none.
Existing `--goadmin-*` geometry, control/card overrides, explicit component classes and optional density
and branding manifests remain supported; see [theme customization](theme-customization.md).
Categorical DataGrid and built-in state indicators use an internal dot-and-text
`AppStatus`; counts and role/category badges remain distinct. This does not add a
public host SDK surface. Theme persistence and system preference keep the same
runtime contract. The [UI previews](presentation-demo.md) describe the synthetic
visual fixture and its backend limitations.

Build-time presentation packs select optional typed admin/auth shells through
`AdminExtension.theme` and a source-manifest `themeModule`. No pack uses the
standard shells; multiple selections fail before Vite starts. Page logic,
mobile navigation behavior, flash/notification/upload services and auth bootstrap
remain core-owned. The supported frontend facade is `@admin-core/presentation`;
semantic component hooks and the topbar reference are documented in
[theme customization](theme-customization.md). This adds no public Go import path
or runtime design selector. Standalone errors keep their independent fallback.

Menu sections accept `Placement`: empty or `sidebar` keeps sidebar navigation;
`account` renders flat root-relative links in the profile dropdown. Both use the
existing permission-filtered menu. Routes still enforce their own permissions.

The admin header offers quick navigation from its button or Ctrl/Cmd + K.
Search uses translated labels, menu hierarchy and paths from the current
navigation and account links, including Profile and Settings. Arrow keys and
Enter select a destination through the usual Inertia navigation guards.

The sidebar footer shows GoAdmin's version through the shared `adminInfo.version`
prop. It reads the GoAdmin module's Go build metadata, independently of the
host application's version. Local source replacements and builds without a
module version report `dev` (displayed as `разработка`); versioned replacements
report their actual selected version. Only the version is sent to the browser,
without build settings or local replacement paths. Older hosts that omit the
prop display `неизвестна`.

New UI modules publish source manifests and pass their paths through
`VITE_ADMIN_EXTENSION_MANIFESTS`. The builder materializes a deterministic
generated import tree, rejects duplicate extension/page keys, missing
or cyclic dependencies, symlinks, and source fingerprint drift, then emits a
path-free runtime manifest. Resolved source roots are also registered as
Tailwind v4 sources; a host does not maintain a separate extension CSS
safelist. `VITE_ADMIN_EXT_ROOT` is compatibility-only for one legacy host root.

The host integration and page lifecycle are described in
[`embedding-client.md`](embedding-client.md). The bundle validator checks the
entry JavaScript, stylesheet, and favicon in addition to extension fingerprints;
the resource build checks every asset referenced by the embedded templates.

The Vite entry and CSS filenames remain stable because existing server
templates address them directly. Hashed secondary chunks and the runtime
extension manifest are already emitted; changing the entry filename requires a
separate template asset-resolution migration.

DataGrid GET responses expose optional `meta.requestQuery` provenance. Matching
server rows are reused on client mount/hydration; reactive replacements also
hydrate preserved page components. Built-in Inertia grids let Inertia restore
history props, while their popstate listener synchronously invalidates old requests
and debounces without fetching. URL synchronization stays paused during async
restoration, including endpoint changes and new search/sort/page interaction.
The request/debounce boundary and URL synchronization both enforce suspension. Generic grids keep native popstate loading. Grid supersession and
unmount abort browser fetches and discard obsolete responses before JSON decoding.
The public GET page-size cap remains 100; abort does not imply database cancellation.

The shared DataGrid puts a single filter beside search on wide screens and groups
multiple filters behind a button with the active count. Narrow screens group even
a single filter. When the controls are collapsed, removable labels show each
active editable filter and its display value. Select options and their labels
follow the interface language. Removing a label returns to page
one and preserves the rest of the query. An empty filtered result offers to
clear the search and filters together. This loads page one with the current
sort, page size and columns, and preserves the saved view for later use.

The browser entrypoint uses the client `createInertiaApp` contract and mounts
the Vue application directly. An SSR `render` callback belongs only in a
separate server entrypoint and is intentionally absent from
`resources/src/js/app.ts`. Host development proxies must route the generated
`/.admin-extensions/` module path to the Vite service; it is part of the client
module graph rather than an admin backend route.

## First-admin setup

First-admin registration is fail-closed. The login screen publishes a
registration link only when a host-configured static setup token exists and no
administrator row exists. The form accepts that token explicitly; the host
facade validates at least 32 bytes and retains only its SHA-256 hash. Static
token consumption takes a PostgreSQL transaction advisory lock and rechecks
the database state while that lock remains held, so concurrent nodes cannot
create two first administrators. Canonical account, RBAC, setup-token consumption, admin projections and audit
join one GoAuth-managed database/sql transaction. Projection engines reject a
different pool. Unknown commit outcomes are typed and require reconciliation;
there is no automatic retry or compensating account deletion.


An existing canonical local account may become the first administrator under
the same email. Registration verifies its current password, preserves its
canonical subject, profile, credentials, and security version, then provisions only the
`administrations` membership and canonical Super Admin role. Accounts without
local credentials and password mismatches fail closed. Nullable optional
canonical profile fields remain nullable in `goauth` storage and are adapted to
empty display strings only when read through the legacy admin projection.

The stricter generated setup-link flow remains supported. Its interactive
token travels in a URL fragment, which Vue removes from the address bar before
POST; it is therefore absent from the initial HTTP request and ordinary access
logs.

The issue command validates `/dev/tty`, a `0600` regular file, or a protected
pipe/descriptor before creating a token. Non-interactive execution without a
secret channel stops first. Only the SHA-256 hash is stored, prior active tokens
are revoked, expiry is short, and any administrator row permanently closes
future issuance. The legacy admin seeder accepts only an explicit account and
has no built-in credentials.

The users projection table is part of the single core migration set; mounting
`features/users.NewFeature()` remains optional.

## Reusable Features

`features/operations` contributes the operations admin screen, menu entry, and
permissions. It requires host-owned adapters for route regeneration, sitemap
regeneration, frontend state, and frontend rebuild actions.

`features/users` contributes optional user-management screens, menu entry, and
permissions. It depends on the goadmin runtime's users projection repository and
canonical subject store. The core admin host should not mount `/users` unless
the feature is explicitly registered.

Feature packages are stable only when listed in `reference/externalconsumer`.
Do not treat `features/*` as a wildcard public namespace.

## Internal Ownership Boundary

These directories are goadmin-owned implementation details even when individual
packages are exported:

- `adminapp/`
- `bootstrap/`
- `di/`
- `domain/`
- `http/`
- `infrastructure/`
- `outbox/`
- `seeders/`
- `services/`
- `shared/`

Host applications own process lifecycle, project config loading, concrete
infrastructure instances, project-specific admin features, public-site auth/API,
and product domain code. They should not import goadmin internals to customize
built-in auth, roles, handlers, seeders, templates, or sessions.

## Verification Gates

Use the Makefile from the repository root:

- `make prepare`: mutating prep (`go mod tidy`, generation, formatting,
  lint-fix).
- `make check`: non-mutating verification after prep, including the Products
  and Requests guides' source excerpts, one combined Go race+coverage pass and resources build
  with non-mutating ESLint and Prettier checks.
- `make integration-check`: run all `integration`-tagged Go tests; requires
  reachable test PostgreSQL and Redis services and fails when unavailable.
- `make release-security-check`: focused negative secret-handling tests,
  `govulncheck ./...`, and the online npm audit; this is required by both local
  publish and post-publication release readiness, not by `make check`.
- `make test-race`: explicit five-run race stress diagnostic.
- `make cover-html`: explicit HTML coverage artifact.
- `make resources-audit`: online high-severity npm advisory gate, required by
  publish and release readiness but not repeated in the normal development
  loop.
- `make`: full preparation plus verification.
- `make externalconsumer-local`: shared-cache consumer replacing only GoAdmin;
  dependencies come from its declared graph, without sibling/version overrides.
- `make externalconsumer-candidates GOAUTH_LOCAL_PATH=../goauth GONOTIFY_LOCAL_PATH=../gonotify`:
  dev-only consumer using explicitly selected sibling candidates. Candidate
  paths have no defaults and at least one must be selected. `make check` excludes
  this probe; the root go.mod has no replacements.
- `make externalconsumer-public-deps-local`: anonymous pre-tag probe replacing
  only the current GoAdmin source, with no dependency overrides; mandatory in
  `publish-readiness`.
- `make externalconsumer-published VERSION=<tag>`:
  published clean-consumer probe after tags exist.
- `make release-readiness VERSION=<tag>`: full release gate
  plus published external-consumer validation.
- `make import-policy-site SITE_REPO=../site`: scan the current site repo as a
  host consumer and reject unsupported goadmin imports.

The Makefile reuses shared Go build/module/lint caches under
`$(HOME)/dev/projects/.cache/go`, with explicit overrides. The default full run
includes
`resources`; its clean install, deterministic extension-manifest and Vitest
tests, ESLint and Prettier checks, type checking, and Vite production build stay
local and reproducible. External-consumer probes disable `go.work` and ambient
`GOFLAGS` so they resolve the declared module surface independently.
The external consumer probe rejects selected module versions that differ from
the requested versions after Go module resolution. Registry-backed
`npm audit` remains a distinct mandatory release check.

## Boundary Tests To Notice

- `reference/externalconsumer/manifest_test.go` keeps the supported package list
  and compile manifest aligned; the generated clean-consumer probe executes the
  AuthAdapter and migration validation contract.
- `public_surface_docs_test.go` checks supported packages are documented and
  unstable internals are not advertised in public-surface sections.
- `compatibility_imports_test.go` prevents runtime regressions back to legacy
  goadmin auth packages and protects the goauth integration boundary.
- `host/import_boundary_test.go` protects the stable host facade from depending
  on unsupported host-facing imports.

When changing public packages, host integration behavior, migrations, or
goauth/goadmin boundaries, run targeted tests first and then the relevant
Makefile gate.

## Shared Context Status

On 2026-06-04, the shared wiki pages for `platforms/goadmin` and
`platforms/goauth` matched the current local direction at a high level:
published modules, clean-consumer readiness, `goadmin/host` as the admin facade,
and `goauth` as canonical auth/RBAC. The local repository remains the source of
truth for exact commands, package lists, env keys, migrations, and release
gates.

## Dependency ownership

Admin projection UUIDs are owned internally and exposed to audit consumers as
`host.AdminUUID`; uploads `host.UserID` and canonical auth subject IDs retain
separate types. JSON/Text and SQL UUID representations are unchanged. CSRF uses the admin identity directly; the WebSocket boundary explicitly
converts to its library types.
The public package list remains unchanged.

The Redis facade uses go-redis/v9 directly, retains address-keyed Ring hashing,
DB/timeout/auth defaults and scoped session reset. Hosts own client lifetime.
Incompatible gob browser sessions delete only the affected session key and
become fresh anonymous sessions; Redis read/delete errors still fail. Valid
payloads incur a preflight gob decode before Fiber's decode. Account data,
canonical auth and encrypted browser authority are not reset.

Source policy includes test/generated imports and rejects goshared/goredis and assurrussa/gofiber.
`make externalconsumer-anonymous-local` verifies declared dependencies with
fresh caches and no credentials, allowing only the explicit local candidate
set (GoAdmin plus the dependency paths explicitly supplied by the caller).
The public-deps-local mode allows
only GoAdmin and deliberately fails while published dependencies are unavailable
or incompatible. Published consumer verification allows no replacements and
does not force
a newer goauth to repair a broken dependency graph.

The HTTP runtime now belongs to goadmin; Fiber v3 remains the underlying server.
`host.Server` exposes App/Run/ReadShutdown and `host.ServerHandler` is the route
registration contract. `host.CSRFService` signs and checks proofs, with public
`host.CSRFRequest`, `host.CSRFToken` and `host.CSRFClaims` types. It has no generic
cookie middleware: bootstrap owns Origin checks, duplicate-input rejection and
opaque-session binding. Configure cookies through admin config/SessionStore;
CSRFConfig no longer accepts IsProd, CookieNameCSRFToken, CookieNameRefreshToken
or ExcludePaths. These are source contract changes requiring host adaptation.

## Canonical upload migrations

The public migration facade installs GoAuth, GoAdmin core, then the pinned
GoUploads `host.MigrationsFS` using the independent
`goadmin_uploads_goose_db_version` ledger. Only the already-owned base `files`
migration is excluded. Upload versions collide with unrelated admin versions,
so sharing a ledger would silently omit required tables. The Goose provider
disables host global Go migration registration and uses a PostgreSQL session
lock. `Reset` preserves upload data and its ledger. Existing independently
managed lifecycle schemas require reviewed ledger reconciliation; no schema
adoption is inferred from table existence. See `RELEASING.md` for duplicate
primary-file handling and migration rollout requirements.

## Browser upload request lifecycle

The canonical TUS client accepts optional `signal` and `requestTimeoutMs` in
`UploadRequest` and `PendingTusUploadRequest`. The default is 120 seconds of
inactivity for each create, HEAD, PATCH, or completion request; network upload
and download progress reset that timer. This is not a total-file deadline.
Timeout or cancellation aborts the underlying transport and fences late results.
Creation and completion are never automatically retried after uncertain results.
Cancellation cannot undo a completion already accepted by the server. Once a
completion request is dispatched, an ambiguous timeout/cancellation returns
`status: completion_unknown` and `uncertainCompletion` with the original session
and entity/file metadata. `onCompletionSession` lets a host retain that session
before dispatch even when UI cancellation fences the eventual result. Hosts
must block new upload sessions while this state is unresolved. The explicit
`reconcileUploadCompletion` helper replays only the same idempotent completion
endpoint; another uncertain result retains the session. It never creates an
upload or resends file bytes. A definitive completion rejection (including a
canonical upload-validation400, finalization-gone410, or structured error acknowledgment) returns `status: error`
without `uncertainCompletion`; transport/auth/quota failures, missing protocol sessions and malformed
acknowledgments remain uncertain. A replay that never dispatches cannot resolve
the earlier request.

Built-in upload widgets retain completion metadata before dispatch using
`useUploadCompletion`. Its same-tab registry survives Inertia remounts, and
sessionStorage restores metadata after reload. Keys include authenticated admin,
TUS endpoint, entity, upload context and stable field recovery key. File bytes stay only in memory; replay
after reload needs no original File. Unmount aborts transport without discarding
the fence; stale results cannot clear another entity's session or resurrect a
session already resolved. Storage failures fall back to in-memory remount
protection. No automatic expiry unlocks an unresolved completion. Custom host
widgets must explicitly retain/restore their own session and task state, or
adopt the composable; raw `uploadFiles` does not own UI recovery state.

A widget keeps that fence through dispatched/unknown, accepted queued,
processing, and completed-but-not-assigned states. Cancellation, teardown,
scope changes, failed insertion and transient polling errors do not release it.
Only a successful final image assignment or rich-text command mutation into the
matching field, a proven terminal rejection/failure, or explicit dismissal of a
confirmed result releases the exact session. A queued task's file/temporary URL
is not terminal assignment. Rich-text insertion must return success before
assignment events are emitted. Saving a host form is a separate host-owned
commitment: the widget's model update does not claim that the form was saved.

Acknowledged server tasks are observed by the application frame, independently
of the page that submitted them. Navigation detaches a widget's local result
observer; it does not cancel processing-status observation or mark the server
task failed. The global queue reconciles WebSocket events with bounded serial
status polling. Unavailable status is shown as unknown with an explicit recheck,
which reads the same task and never resends the file or completion request.
Image and video observation retain their respective waiting budgets. Logout,
owner changes and frame teardown invalidate callbacks and release observers,
polling and queue timers. Field assignment and recovery fences remain owned by
the matching widget; global file readiness does not confirm insertion or save.

Acknowledged chunk progress uses validated `Upload-Offset` values. PATCH must
return 204 and advance by the exact chunk length. Missing, invalid, out-of-range
or backward offsets fail explicitly; repeated conflicts are bounded. These
checks also reject redirected HTML error pages instead of counting them as
uploaded bytes. Domain-owned pending uploads retain their separate finalization
boundary. Existing `uploadFiles` error-envelope behavior is unchanged.

### Hosts that already own upload migrations

`migrations.MigrateWithHostManagedUploads(ctx, cfg, db)` is the explicit facade
for an established host-owned upload schema and ledger. It installs canonical
auth and GoAdmin core, but does not execute, adopt, or stamp GoUploads migrations.
Before calling it, the host must verify and apply every migration from its pinned
GoUploads dependency, including future additions, and serialize its full pack.
The default `migrations.Migrate` remains unchanged and manages uploads itself.
Do not switch an existing canonical upload ledger to host management without a
separate reviewed ownership transition. This API itself moves no data or history.

## Host menu visibility

`host.Item.AnyPermissionKeys` is an additive, navigation-only OR policy shared by
sidebar filtering, menu-derived breadcrumbs, and menu-based login landing.
Nonempty lists require one nonzero key; nil/empty lists preserve legacy behavior.
When `PermissionKey` is also set, it remains mandatory (AND with the OR list).
Matching top-level items retain each field's first nonempty policy, without
unioning OR lists. Matching nested children keep the first entire item, preserving
legacy child deduplication; declare their complete policy in the first contribution. Registry descriptor/menu snapshots and nonempty menu merges copy the new
permission slices through nested items. No grants or endpoint guards are changed.
Explicit breadcrumb overrides remove disallowed links even when no menu routes
are allowed; plain-text crumbs remain. See the host example in `README.md`.

## Unpublished external-session candidate

The additive candidate host admission/validity API and its dependency/rollback
contract are described in [external-browser-admission.md](external-browser-admission.md). It retains the pinned GoAuth API, adds no public package/import path,
and does not enable a host SSO mode. Publish GoAdmin only after its exact-candidate
publish-readiness, agreed browser acceptance, and final review pass. Verify the
published tag with release-readiness. Real RP consumer and end-to-end SSO
acceptance follow in consuming projects using the released libraries; library
publication does not establish that acceptance.

## PostgreSQL DSN startup policy

The shared parser preserves application_name, timezone/TimeZone,
statement_timeout, lock_timeout and idle_in_transaction_session_timeout in
host-owned and migration-owned connections. Matching timezone aliases are
accepted; conflicting aliases fail. Only search_path=public is allowed;
options, unsupported startup parameters, and decoded NUL in startup values,
user or database fail with sanitized errors before connection creation.
Literal percent-encoded text remains valid when it does not decode to NUL.
Existing scalar/TLS handling and borrowed *sql.DB ownership remain unchanged.
PG environment/service defaults remain parser inputs; this is not process
environment isolation.

## Session maintenance

Core session maintenance is documented in [browser sessions](browser-auth-sessions.md)
and the supported `@admin-core/http` facade in [client embedding](embedding-client.md).
It covers local and optional SSO logins, versioned capability negotiation,
owner-before-provider renewal, conditional cleanup, CSRF repair and passive idle
leases within immutable login limits. Pages pin their rendered login epoch before
the first maintenance check. Navigation cancels queued commands while preserving
the maintenance watchdog; stale negotiated Inertia pages cannot replace the
mounted document. Legacy recovery remains supported; full
SDK/native crash reconciliation and consumer adoption are outside this change.

## Browser history after logout

Authenticated admin responses opt into encrypted Inertia history. Anonymous
GET /auth/login clears the history key after auth and Inertia middleware.
A secure browser context is required. This cannot erase pre-upgrade plaintext
history and does not change canonical session or cookie policy. It complements
session-specific realtime logout and does not replace backend authorization.

## Local second factor and scoped password recovery

The GoAuth MFA candidate API is consumed by the built-in admin service; hosts
continue supplying canonical GoAuth configuration through `Config.Auth`.
`MFAKeys` is optional for unenrolled installations. Already enrolled local
accounts fail closed if factor keys become unavailable. The default MFA policy is optional; required mode uses password-bound setup
before issuing local session authority. See [local-mfa-policy.md](local-mfa-policy.md).
Verified external admissions continue using their external authority and do
not run local MFA or expose local-factor management controls.

Local login uses `BeginLocalLogin` and `CompleteLocalLogin`. Password success
with an enrolled factor creates only a pending challenge. The anonymous browser
identifier and the encrypted browser journal pin its challenge, binding,
deadline and remember choice. Non-stealable owner/version claims fence
replacement, cancellation and uncertain outcomes. Only completed factor
verification can publish a canonical browser session, whose flow journal pins
the exact canonical session ID on every read. Authenticated save failures revoke
the provisional canonical result. Returning to login abandons the anonymous
flow and rotates its identifier; an old response cannot restore its authority.
Low-level test fixtures that bypass host assembly must supply a browser journal.

Profile settings use the current canonical session plus password/factor proof.
Enrollment secret and newly generated recovery codes are returned once through
a no-store JSON response and held only in transient component memory. They are
not Inertia page props, flash messages, remembered forms or local storage.
Successful enrollment, disable and recovery-code regeneration revoke every
canonical session. Restoring a page from browser back/forward cache reloads
authoritative state and never reactivates old asynchronous responses.

`AuthMailConfig.PasswordRecovery` accepts `[]PasswordRecoveryRoutes`, each
with `ForgotPath`, `ResetPaths`, `LoginURL`, `Title` and a trusted
`Context func(context.Context) (context.Context, error)`. Host code chooses
recovery scope before calling the canonical runtime. Browser form fields,
query parameters and email contents never choose scope. When configuring
custom entries, one entry must explicitly cover all existing operator aliases:
`/auth/forgot-password`, `/auth/reset-password`, and `/reset-password`.
Additional exact routes are claimed by authmail and included in the existing
anonymous-auth allowlist while retaining the ordinary CSRF/Inertia middleware.
A successful configured reset always returns to its same-origin `ForgotPath`;
`LoginURL` is used only by an ordinary navigation link, including when the
trusted login service has a different origin. An empty `LoginURL` hides that
link. The default configuration retains the original routes.

## Optional SSO admission candidate

See [sso-admission.md](sso-admission.md). Off by default; exact issuer/subject and project grant precede scoped pending enrollment or a single-use invitation. No email autolink or local password. Explicit per-role grant permissions are checked transactionally. Existing native admission remains mandatory; source-mode GoAuth dependency support is required before enabling this candidate.

## Optional profile presentation candidate

The supported `github.com/assurrussa/goadmin/features/profile` package adds
explicit per-field SSO presentation, local by default, and a manual-refresh
contract. It is an unreleased candidate; no release readiness is claimed.
See [profile presentation](profile-presentation.md) for source pins,
privacy, migration and host callback/native-login sequencing.

## Optional browser SSO adapter

`github.com/assurrussa/goadmin/features/sso` is an explicitly selected feature.
It uses gossoclient without adding admin concepts to that SDK. No SSO feature
means no provider discovery, SSO routes, new required configuration or migrations.
Local membership and canonical links remain authoritative; email never auto-links.
See `docs/sso-adapter.md` for the integration and verification contract.

## Transactional admin membership guard

`AuthAdapter.RequireActiveAdmin` validates active canonical identity and admin
membership through the public host facade. `ErrAdminMembershipUnavailable` is a
non-enumerating denial; database/context errors remain infrastructure errors.
This narrow auth-policy guard joins the canonical auth transaction and locks the
identity and membership until commit. Outside that transaction its result is
point-in-time only. It grants no identity, role, credential, or session.

Unlike ordinary RBAC snapshot reads, this mutation/recovery guard deliberately
uses SQL, including when authorization snapshots are enabled. Hosts must not put
it on ordinary client requests: customer recovery has its own policy and must
route before this administrative guard. No schema or default cache mode changes.

Confirmed writes use the [public confirmed action contract](confirmed-actions.md). Each action has its own native browser grant and uses the host transaction for its mutation, audit, outbox and durable receipt.
