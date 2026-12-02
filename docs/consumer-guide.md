# From the starter to your own admin page

GoAdmin is an embedded admin subsystem for a Go host. Start with the existing
starter to see the shell, then add a host-owned feature through the supported
facade. This guide connects the pieces; the linked guides own the detailed
setup and API contracts.

## Choose the integration components first

Before implementing a new GoAdmin integration or expanding an existing one,
the implementer or coding agent **must ask the user which components to connect
now and wait for their answer**. A request to "integrate the admin" is not a
request to enable every module. If the current request already contains an
explicit selection, confirm that scope in the integration plan without asking
the same question again; ask about any unresolved choices before wiring them.

Suggested question: "Which components should we connect now: administrator,
role and permission management; users; background jobs and queue management;
uploads; notifications; realtime; auth email flows; operations; or your own
application sections? Which should stay out of this integration?"

Record the answer in the host's integration plan or task notes, separating
selected components, deferred components, required dependencies and unresolved
choices. Use this checklist against the pinned GoAdmin version:

- [ ] **Access management** (`features/access`): administrator, role and
  permission management screens. Core authentication and current membership/RBAC
  checks remain required even when these screens are omitted.
- [ ] **Users** (`features/users`): the optional users-management feature,
  separate from administrator management.
- [ ] **Background jobs** (`features/jobs`) and **queue management**
  (`features/queues`): choose worker ownership and whether queue screens are
  needed; these are separate modules.
- [ ] **Uploads** (`features/uploads`): choose storage and upload policies.
- [ ] **Notifications** (`features/notifications`): choose a durable delivery
  transport.
- [ ] **Realtime** (`features/realtime`): optional WebSocket updates.
- [ ] **Auth email flows** (`features/authmail`): choose the required email
  flows, sender and worker ownership.
- [ ] **Operations** (`features/operations`): choose the host-backed operations
  to expose.
- [ ] **Admission** (`features/admission`), **SSO** (`features/sso`) and
  **profile presentation** (`features/profile`): select only the needed identity
  flows; read their [admission](sso-admission.md), [SSO adapter](sso-adapter.md)
  and [profile](profile-presentation.md) contracts and pinned-version requirements.
- [ ] **Presentation and client integration**: keep the embedded theme and Inertia
  client or explicitly choose host customization. A different host solution is
  allowed where the integration contract supports it; do not bypass security or
  mix unmatched server/client bundles.
- [ ] **Host-owned sections**: name each application feature and its permission
  policy; do not assume a generic CRUD generator.

Explain dependencies as part of the choice: uploads, queues and notifications
require an explicitly mounted jobs module; authmail uses GoAuth's encrypted
native notification queue and does not require jobs. Include necessary
dependencies in the confirmed plan rather than silently enabling them. Redis
is an optional infrastructure choice, not a required module.

Only wire the selected components and their agreed dependencies. Omitted or
unanswered options are not permission to enable them, and "all components"
still needs a concrete list and dependency/ownership choices. Keep the core
security requirements below intact. This is an integration workflow requirement,
not a new runtime prompt or a change to module defaults.

For appearance, flash versus durable notifications, authmail and custom Inertia
pages, follow the [integration recipes](integration-recipes.md). They distinguish
what core already includes, explicit dependencies, supported host alternatives
and the checks required after wiring.

## See the existing interface first

Follow the [standalone starter](../examples/starter/README.md), including its
required secrets and choice of published-release or source-candidate mode.
Open `http://localhost:8080` with the default port. On a fresh database, the
login page offers first-admin registration; use the configured setup token.
There is no bundled administrator password.

With `ADMIN_MODULES` empty, expect login/logout, first-admin setup, basic
profile and the admin shell. The shared interface supports Russian and English;
navigation follows the signed-in administrator's permissions. Optional module
screens appear only when enabled and permitted. The starter does not create a
sample business entity for you.

Published mode uses the selected release's embedded UI. Source mode builds
the GoAdmin checkout and its UI together. Both use the declared versions of
the other Go modules. Follow the starter's commands for the chosen mode.

## Know which parts are required

- **Core runtime:** Go 1.27.3 or newer, Fiber v3, PostgreSQL, GoAuth-backed
  authentication/RBAC, and the configured signing/token/journal keys and CSRF
  protection. The host supplies its database and configuration; run
  `migrations.Migrate` before serving traffic. PostgreSQL is the default
  browser-session and canonical-session backend.
- **Browser UI:** Vue 3, TypeScript, Inertia v2 with GoInertia on the server,
  Tailwind CSS v4, and Vite. These are the existing admin client's stack, not
  separate services to deploy. A core-only host can use the default embedded
  bundle. Custom Vue pages require rebuilding and embedding a matching bundle.
- **Development tools:** Docker Compose is the starter's run path. Node.js
  22.13+ on the 22.x line or 24+ and npm are needed when rebuilding the client;
  they are not an extra production server. Source mode also needs Git and
  Python 3, as documented by the starter.
- **Optional capabilities:** Redis is an explicitly selected session backend.
  Access management, jobs, uploads, queues, notifications, realtime and authmail
  are explicit modules. Uploads, queues and notifications require jobs;
  authmail uses GoAuth's own encrypted queue. The starter's mail modules require
  an existing NotifyHub gateway, not SMTP configuration in the core.
  Optional users/operations features and your own features are mounted
  separately.

Use only the supported GoAdmin packages listed in the
[public surface](../README.md#stable-public-api) and its
[machine-readable manifest](../reference/externalconsumer/packages.go).
An exported internal package is not a supported host SDK. Keep business
models, repositories, migrations and services in your host.

## Choose the smallest extension

| What you need | Supported entry point | Host Vue build? |
| --- | --- | --- |
| Login, setup, basic profile and shell | `host.New` with no optional modules | No |
| Journal or directory with a list and detail page | [`crud.NewReadOnly`](crud.md#connect-a-read-only-section) | No, for standard fields/pages |
| Application-created records with operator decisions | [`crud.NewWithActions` (v0.33.0)](crud.md#review-records-created-by-the-application) | No, for standard fields/pages |
| Entity list, detail, create, edit and guarded actions | [`crud.New`](first-crud.md) | No, for standard fields/pages |
| A list with host-owned page and mutation flows | `toolkit/datagrid` | Yes, for your custom page |
| A custom workflow or page | `host.Feature` and a client extension | Yes |
| Built-in users, access, uploads or another optional capability | Its explicit feature package | No, with the embedded bundle |

For a first business section, start with the runnable
[Products CRUD tutorial](first-crud.md), then the [CRUD contract reference](crud.md).
Use custom pages only when the standard renderer does not fit. A custom CRUD
field also requires a client extension; it still uses the existing CRUD contract.
The DataGrid is not a CRUD generator. `features/users` manages the built-in users
feature, not arbitrary host entities.

## Connect a custom host-owned page

The following `/reports` names illustrate a custom page contract, not the runnable
Products CRUD example. See [Embedding and extending the admin client](embedding-client.md)
for the complete build and page-lifecycle instructions.

1. **Define the feature.** Implement `host.Feature`: its
   `FeatureDescriptor` contributes a stable key, permission definitions, an
   optional menu item with `Href: "/reports"`, and
   `ClientRequirements` for its client extension. Inject your report services
   through the feature constructor. Its `Build` returns an
   `ExtensionBuilder`, which receives `*host.App`.
2. **Mount authorized routes.** Use `host.NewExtension().WithRegister(...)`
   or `WithHandlers(...)` to register the feature's HTTP handlers. Mount it
   through `host.DefinedFeatureModule` passed to `host.New`, declaring
   `ModuleDescriptor.Routes` or literal `RouteNamespaces` for conflict
   checks. The menu does not register or authorize a route: guard the page and
   every read/write endpoint with the appropriate permission. Use
   `app.Guard` or the typed `host.Command[T]` contract where appropriate.
3. **Render through the shell.** After authorization and loading your data,
   the GET handler calls
   `app.Render(c, "reports/Index", map[string]any{"reports": reportData})`.
   The host chooses the props and the Vue page consumes that same shape.
   Returning a separate HTML document breaks internal Inertia navigation.
4. **Provide the matching Vue page.** Put `Pages/reports/Index.vue` under
   the extension's source root. The name after `Pages/`, without `.vue`,
   must exactly match `reports/Index`, including case. Shared components
   belong outside `Pages/`.
5. **Build the extension and core together.** The version-1 source manifest
   declares a unique key, `apiVersion: 1`, relative `sourceRoot` and a
   generated SHA-256 fingerprint. Match that identity in the server's
   `host.ClientExtensionRequirement`. Build the pinned GoAdmin client's
   `resources/` with `VITE_ADMIN_EXTENSION_MANIFESTS` and
   `VITE_ADMIN_PUBLIC_ROOT`; follow the embedding guide's fingerprint and
   build procedure whenever source changes.
6. **Serve the exact built result.** Embed the generated `dist`, including
   `dist/admin-extensions.manifest.json`. Set `host.Config.Public` to that
   built `fs.ReadFileFS` and `host.Config.Templates` to the matching templates
   (`host.CoreTemplateFS()` for the default template).
   `host.New` validates the bundle against the feature requirements before
   startup. `host.BuildClientBundleValidation` is also available for an
   explicit preflight check. Ship server, assets, manifest and templates together.

## Add a list without assuming CRUD generation

The [DataGrid public toolkit](../toolkit/datagrid/README.md) supplies typed
list handling. Its [external-package example](../toolkit/datagrid/example_test.go)
demonstrates a repository, search/pagination, row decoration, action metadata
and page/error callbacks without a database or listening server. Its page
callback returns text: it is a list-only example, not a custom Vue CRUD app.

For your entity, implement `GetList(context.Context, datagrid.Filtered)` with
the requested rows and total matching count. Supply a `PageComponent` that
renders your Vue page through `app.Render`; choose the matching props there.
`RegisterRoutes` supplies the list page plus GET/POST data endpoints. It does
not supply create/update/delete handlers. Action visibility and UI flags do not
authorize mutations or implement business behavior.

The built-in users CRUD implementation is internal. The supported
`features/users` package mounts GoAdmin's existing users feature; it is not a
generic custom-entity factory. For a declarative section, use the supported `features/crud` package and its
embedded pages. The starter's Products module demonstrates edits and actions.
Its product event journal uses `crud.NewReadOnly` with one row type and a read
permission. Follow [Connect a read-only section](crud.md#connect-a-read-only-section)
to add a journal using the public API. The lower-level DataGrid remains a list toolkit
for applications that own their page and mutation flows.

## Check the whole connection

Bundle validation checks assets and extension identities; it does not prove
that every menu URL has a route or every render name has a Vue page. Test those
links at the feature boundary, then smoke-test navigation and an authorized
mutation in a browser, including denied access. Match the build-time CSRF
cookie name to the server configuration. Use the
[embedding guide's failure matrix](embedding-client.md#add-change-or-remove-a-page)
for blank pages, fallback components and failed writes.

### Offer records in the navigation dialog

Register an explicit `host.SearchProvider` with
`host.NewExtension().WithSearchProviders(...)` from your feature builder.
Supply a stable key, a `host.SearchText` label, the existing read permission,
and a search callback. The callback receives a verified `host.Actor`,
the trimmed query and a result limit. Apply row-level access before LIMIT.
Return only `host.SearchItem` key, title and root-relative detail URL. The
destination route still authorizes opening the record.

The core browser route checks the active session, CSRF and current roles
before invoking a provider. Its budget includes permission checks, waiting
and provider callbacks. Each callback must support concurrent calls and
honor context cancellation. Use a bounded, parameterized read query.
Core limits are five results per provider and twenty per request. Keys are
limited to 128 bytes, each label or title to 1,024 bytes, each URL to
2,048 bytes and the response to 128 KiB. Invalid items make that provider
unavailable. The response reports a partial result if any source fails or
is omitted at the response limit.

Choose indexes for the data and matching semantics your project owns. An
ordinary B-tree usually cannot accelerate a literal substring with a leading
wildcard. PostgreSQL `pg_trgm` may accelerate longer substring patterns.
Verify short inputs such as two characters with representative data and
query plans.

### Selecting canonical administrators for a host-owned team

Use `host.NewAdminDirectory(existingSQLDB, permissionChecker, manageTeamKey)`.
It borrows the same canonical database and checks the host-selected permission
for every search. It adds no HTTP route, roles or optional modules.
`Search(ctx, actor, query, limit)` accepts a literal 2–128 character name/email/
username prefix and a limit of 1–50; `More` means the UI should refine its query.
Only active, non-retired subjects with undeleted admin membership are returned.
The minimal result contains canonical `SubjectID`, name, username and email,
never credentials or numeric IDs from another application.

Before opening the write transaction, authorize the host action using its current
permission guard. Then call `LockActive(ctx, tx, subject)`
inside the same transaction used for that write. This target-validation primitive
does not authorize the caller or obtain another pooled connection. Use the existing canonical
pool and retain the locks until commit/rollback. Handle unavailable targets as
validation failures. Revocation must not require an active target, so disabled
accounts can still be removed from teams. The host still owns its route guards,
CSRF checks, optimistic versioning and team authorization. A directory entry
alone never grants access.
