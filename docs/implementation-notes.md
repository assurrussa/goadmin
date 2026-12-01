# Implementation Notes

## v0.36.0 operator workflows candidate

Navigation keeps the original selection and the editor entry point separate.
The Go and TypeScript entry points accept a declared source path, query keys
and fallback. The host proves integration through a custom activity report in
starter smoke and the exercise workflow in SportSite.

MCP diagnostics use the existing authorization checks for the current login
and the selected connection. The starter adds opt-in request approval through
the same transaction as the web action. A generic before/after review also
renders existing proposals and receipts.

The release gate requires a common candidate SHA for starter smoke, Remote
client acceptance and the SportSite source check. Publication and the tests
against the published tag have separate evidence. The pending v0.35.0 follow-up
and current-release checks are tracked independently.

The follow-up review checks the empty-result boundary with clamped DataGrid
metadata, literal values in action review, and grants created after the issued
access page opened. An invalidated browser sign-in hides the old inventory
until a fresh page is loaded. The starter browser suite covers loss of the
decision response after commit and a failed lookup before recovery by UUID.

The SportSite baseline uses the published v0.35.0 dependency in PR #52.
The exercise navigation branch builds against the source candidate using an
alternate module file. The published v0.36.0 pin is a separate release step.
PR #122 approval, Context7 refresh and the four HTTPS client checks remain
tracked as external acceptance before a tag can be published.

## v0.35.0 implementation

The release starts from master `308b709`. The remote listed `v0.33.0` as the
latest published release on November 30, 2026. The disposable starter smoke
passed for Sidebar and Topbar at the clean baseline. The release gate checks
forward upgrades from `v0.33.0` and any distinct deployed source revision, plus
the existing branding rollback smoke.
The local two-binary rehearsal preserved an active session, saved branding
HEX, a draft and its audit entry when the candidate started on a database
created by `v0.33.0`. The candidate installed the attachment and receipt schema.

The starter draft pilot separates optional draft detail and edit permissions
from the old Products read grant. The edit accepts only name and description,
requires the current revision, and scopes the SQL mutation to the owner and
draft status. The effect and product event use the same transaction as the
request receipt. A confirmed revocation closes new admission and refresh.
An admitted command may finish. Status recovery uses the original UUID.
Confirmed and delegated operations reserve the same namespace and command
UUID. A policy change preserves that reservation. Status under another policy
reports an unknown outcome and the UUID cannot execute again.

The explicitly confirmed development reset removes the delegated receipt table
with the other admin projections. PostgreSQL tests reapply migrations after
reset and verify that GoUploads records, audit entries and host-owned data survive.

Remote acceptance targets ChatGPT Web and Codex CLI. The planned Remote MCP
grant defaults to eight hours and survives ordinary logout and restart. The
planned browser review can resume from a new login of the original
administrator. The starter's stdio pilot permits a separately granted
attachment of a finalized image to an owned draft. Local file delivery checks
the current owner and finalization before serving bytes.
The owner selected Ocean 2.0 after comparing real starter captures of both
designs. It is the default for Sidebar and Topbar.

The isolation probes verified resource and issuer discovery, authorization
code with PKCE S256, and tool calls with Codex CLI `0.171.0-alpha.13.2` and
ChatGPT Web. The CLI used a pre-registered public client, refreshed after expiry,
and lost refresh and MCP access after revocation. ChatGPT Web used dynamic
registration and stateless Streamable HTTP for MCP `2026-07-28`. The hosted probe
downloaded 115 PNG bytes from the native ChatGPT attachment and verified their
SHA-256. See the [client runs and file receipt](design-mcp-acceptance.md#remote-mcp-client-compatibility).

The follow-up review closed three access and consistency gaps. A fresh
`tools/list` checks the cached bearer before returning private schemas.
The starter's object authorization requires the dedicated image context before
GoUploads selects a strategy, including on resume and completion. Attached
images are protected against ordinary deletion and concurrent soft or hard
deletion. The browser suite exercises the operator's create and publish
actions around the delegated edit, TUS transfer and attachment.

The expanded design capture compares three presentations on ten screens,
including permission selection, verified consent and a real pending review.
Both starter shells were captured at five viewport and theme combinations.
The published GoUploads v0.13.0 S3 multipart TUS test passed on LocalStack
and SeaweedFS 4.07. On an isolated SeaweedFS private bucket, unsigned GET and
HEAD returned 403 for staged and finalized keys, and unsigned listing also
returned 403. Signed reads matched the test PNG checksum. The GoUploads
presigned source test passed against the same backend. The portable-media
test still needs an S3 backend that accepts its scoped public-media bucket
policy. SeaweedFS rejected that policy during setup.

The follow-up review preserves the original UUID and browser recovery step
when protected tools disappear, retires a delegated grant on a terminal
denial at transaction admission, and invalidates saved legacy permissions
when a read declaration expands. The starter records dedicated upload
provenance per file, shows its protected preview on the product card and
preserves v1 attachment receipts under the stricter v2 admission policy.

On December 1, 2026, the Dokploy starter returned HTTP 204 from `/healthz` and
served embedded JS and CSS matching both `6b0d925` and `7ec8896`. A signed-in
operator loaded the branding preview on that deployment. The deployment returned
no protected-resource metadata JSON and its source configuration selects local
file delivery. The agreed S3 check for this candidate uses the isolated
private-bucket results above. See the
[deployment record](design-mcp-acceptance.md#deployment-and-publication).

The hosted client observations informed the [Remote MCP decision](remote-mcp-architecture.md).
The combined source candidate uses an opt-in Fosite issuer backed by
PostgreSQL, binds confirmed reviews to the original grant and administrator,
and implements the starter's private browser TUS transfer. The combined
candidate, exact Dokploy deployment and published module each have their own
[release gate](design-mcp-acceptance.md#deployment-and-publication).

Geometry research found two useful ownership boundaries. Density remains an
administrator preference and already controls table and form spacing. Content
width, navigation width and card radius are installation presentation decisions
and already have documented CSS overrides. The v0.35.0 editor keeps those
settings with their current owners. If hosts later need a visual geometry
control, card radius and maximum content width are the smallest candidates.
Keep sidebar width coupled to shell offsets and keep the existing minimum
mobile interaction targets. See [Shell variables](theme-customization.md#shell-variables).

## MCP shift access

One catalog consent can authorize a subset of the resources configured in the
bridge. The server keeps the shift and its revocation state in the active GoAdmin
process. A bridge restart can resume the shift with an enrollment key held in
the OS credential store. A GoAdmin restart requires new consent. A shift expires
after eight hours or when its originating browser login ends, whichever occurs
first. Each selected path has its own revocation state and short-lived bearer.
An RBAC dependency failure leaves the path available for retry. A definitive
permission denial retires that path for the rest of the shift.

The browser code expires independently of the recorded consent. An approved
decision remains recoverable during the shift, and the bridge saves the
pending enrollment before the operator decides. Retained decisions and live
shifts have separate bounds, so recovery does not reserve a new pairing slot.

The enrollment key signs a challenge for one origin, shift and path. A renewed
bearer keeps the same action binding. The original browser login must still
approve each proposed write, and a new consent cannot adopt a pending proposal
from an ended binding. Use the original request UUID to recover a stored
terminal receipt.

When renewal detects an ended login, GoAdmin invalidates the shift and clears
its pending action records. If storage remains unavailable through the shift
deadline, the existing PostgreSQL expiry sweep clears those records at their
own action deadlines.

## Design and multi-resource MCP candidate

The comparison starts at `cba6955` (v0.33.0). The first consumer runs one
active web process. Restart ends device grants. After a new consent the same
authorized operator can retrieve an existing terminal receipt by its original
UUID. Confirmation of a pending action still belongs to the original native
login. A distributed grant store would need atomic pairing-code consumption,
shared expiry, revocation and in-flight fencing across replicas. Moving only
browser sessions to Redis does not provide these guarantees.

For a future replicated deployment, keep one shared authoritative expiry and
revocation decision per origin, resource and grant. Bind it to the canonical
login and authorization epoch. Recheck this fence before dispatch and again
before committing a write. A revoked or expired epoch must defeat a concurrent
confirm on another instance. If the grant store is unreachable, stop delegated
work, preserve the proposal UUID and return an unavailable/unknown result;
never infer business failure from a lookup timeout. The receipt stays in the
host transaction with the business effect. Session affinity alone cannot
provide these guarantees on restart or failover. Selecting a store or a remote
transport is deferred until there is a consumer with a replica requirement.

Products is the reference for the quiet Ocean presentation. Compare its list,
detail, edit form and action dialog on the same fixtures before spreading the
layout to other screens. Ordinary CRUD form recovery is a separate proposal.
Track candidate, trusted-proxy staging and clean published-consumer acceptance
against their exact revision separately.

The v0.33.0 baseline used headless Chromium 155.0.8059.12, synthetic inventory,
English, reduced motion and both starter packs. Ten warm repetitions per shell
put the slowest observed dialog, form, input and theme interactions at 68, 97,
34 and 65 ms. Flag candidate medians above 85, 114, 51 and 82 ms respectively
(the observed maximum plus one 60 Hz frame, rounded up). Inspect the traces
and repeat under the same load before attributing a regression. The default
reference path requested 429279 gzip bytes of JS and 16504 of CSS. The topbar
path requested 430329 and 16886 bytes respectively. Record each bundle delta
alongside the interactions.


## Starter request decisions

A shared pending request can move once to approved or rejected. Both commands
check the original revision in the same PostgreSQL transaction as the audit
insert. If two operators submit the same revision, the second sees a conflict.
A rejected parameter leaves the row pending. Reloading the resource uses the
checked list location captured when the operator opened the record. Request
seeding has its own migration version and lock, independent of Products.

## Unpublishing with a reason

The starter declares the reason once as a typed CRUD action parameter.
The command first performs an owner-scoped conditional status and revision
update. Only the winning update can insert its reason into the product
journal. The list query omits the reason, and the detail query reads it
under the event owner's scope even after product deletion. A rejected command
keeps its original draft in the open dialog, scoped to that actor and product.
When the server rejects the reason, focus returns to the field and its error.

## Product form limits

The product name limit counts Unicode code points, including spaces. The stock
minimum is inclusive. The form preserves pasted text and incomplete numeric
input so operators can correct either field. Declarative failures stop before
the host callback. The starter's whitespace-only name check exercises the
server rejection and draft recovery path separately from client-side errors.
The product list reads its count and page in one PostgreSQL snapshot, including
when another operator session creates a matching product between the two reads.

## Read-only resources and the starter product journal

Both CRUD constructors share the permission check, actor-scoped page load and
readable-field projection. A rejected row invalidates the whole page, including
its count. The read-only constructor has no revision or domain write callbacks.
Table preferences belong to the current administrator and can be saved
independently of CSV or row selection.

The starter reads product events by the owner stored on each event. Tests cover
two owners, lookup after product deletion, equal timestamps across pages, and
restoring a filtered list after viewing a record. The ordering regression uses
event IDs 9 and 10 with the same timestamp to distinguish numeric order from
the text IDs displayed to the client. The local external consumer exercises
the SDK from a separate Go module.

## Concurrent CRUD edits and return to the list

CRUD edit submissions use the existing per-attempt redirect feedback for
opaque resource IDs. The receiving page checks the actor, resource, record
and attempt before using its result. The list fallback carries the original
record ID in a request header so the grid query retains its meaning.

The editor keeps its starting revision and scalar values in memory. A
confirmed conflict supplies a fresh permission-checked projection through the
existing edit GET. This keeps reconciliation and host-owned atomic writes on
the existing CRUD routes. The Products smoke scenario uses two tabs of one
owner to exercise both the revision check and returning to a filtered page.

The redirect checks permissions again before returning edit feedback. A
revoked edit permission or a deleted record sends the administrator back to
the readable list. If list access was also revoked, the request ends with
HTTP 403. A host serializer can intentionally omit an editable value. The
form requires explicit input for that field before saving.

## Quick navigation, record editing and active filters (2026-11-18)

Quick navigation uses the current menu and account links in both bundled
shells. It includes host-provided pages, works in both locales and opens from
the mobile header. Record editing keeps the validated list destination with
the individual save attempt. Filter labels use the existing single-field
update path and appear only when the editable fields are collapsed.

The keyboard selection resets on reopening. Account links follow the flat
profile menu. A dirty form still asks before leaving while an update is in
flight. Filter controls and chips share the translated option labels.

Record edits use the same redirect flow as before. The session bridge stores
each attempt's feedback in a separate short-lived entry. Its key identifies
the session, record and attempt, so a parallel session update cannot overwrite
it. PostgreSQL and Redis consume the entry atomically, and unread entries
expire after five minutes. An unconfirmed write stays on the form for
reconciliation.

Chromium covered both shells, RU/EN keyboard navigation, mobile filter removal
and header layout at 320 and 390 pixels. With PostgreSQL 17, the starter smoke
test held a real PUT pending, dismissed a navigation prompt and let the update
finish. It also verified one PUT and one success notification per return for two
records on page two of each filtered list in both shells.

## Ocean and compact table filters (2026-11-18)

The default accent follows the host palette rather than the extension list.
Functional extensions can use Ocean while a host can keep its own brand CSS.
The shared DataGrid owns responsive filter placement and resets an empty query
through its existing request lifecycle. Saved table views remain user-owned.
The extension catalog and future navigation improvements are separate work.

The initial `make check` passed. After correcting the host-palette probe for
strict CSP, viewport media queries and minified color syntax, `make resources`
passed all 144 resource contract checks and 1,222 UI tests, type and style
checks, and rebuilt the embedded assets. A Chromium run against the resulting
`public/dist` exercised login, brand preview, media-query changes in both
directions and table reset. The native selection-contrast check passed 64
cases with a minimum of 5.072:1 for selection text. The UI fixtures also
verified keyboard reset, a single request, restored focus and URL, and both
themes with the compact, topbar and CSS-only branding examples.

PR review identified two additional cases. The host palette cache now tracks
changes made through the CSS Object Model, including edits to adopted sheets.
The filter button counts only the fields the panel can clear. Regression tests
cover updates to an existing stylesheet and a retained hidden filter.

## PR 85 inherited filter values (2026-11-06)

Base `7d4a500`, same branch and checkout. Empty text filters with legal field
names such as `toString` and `valueOf` rendered inherited function source.
Select filters also accepted inherited values rather than only the filters
owned by the current query. Share an own-property value reader across both
controls, retaining reactive key tracking before the ownership check.
No field-name restrictions or public API, schema or dependency changes.

Regressions reproduce both control failures before the fix. Text tests exercise
the actual grid request and clear/empty-server-response cycle; select tests
exercise the real menu, in-place updates, zero and clearing. The 113 focused
tests pass, and independent source review found no actionable issue.

All `make check` component gates pass: its Go stages completed tidy/format,
vet, lint and full race/coverage; final `make resources` passed 144 contract
checks, 1,208 UI tests, types, lint/format and the embedded asset build.
The initial full invocation caught missing required metadata in the new test
fixture; after fixing its type, the complete resource gate passed. Embedded
assets are rebuilt; the CRUD renderer fingerprint is unchanged.
`make externalconsumer-local` passes. The full browser matrix and PostgreSQL
integration test were not repeated for this filter correction. Retained test
applications and their data are unchanged.

## PR 85 export-filter collision correction (2026-11-06)

Base `048fb87`, same branch and checkout. Filterable fields named `scope` or
`columns` collided with filtered CSV export controls, changing the repository
constraints even when no business filter was entered. Extend constructor
validation to reject only those filterable columns. Both names remain usable
as readable/writable fields and sortable display columns; `ids` remains filterable.
Retain the documented integer-only GET filter contract; decimal filtering is a
separate extension. No frontend, schema, dependency or permission changes.

The expanded constructor regression fails on the original code for exactly
`scope` and `columns`, then passes with the fix. Targeted CRUD/workflow tests
and Go diagnostics pass; independent final diff review found no actionable
issues. `make check` passes Go race/coverage, 144 resource contract checks,
1,204 UI tests, types, lint and the embedded asset build. The renderer contract
and generated assets are unchanged. `make externalconsumer-local` passes.
The full browser matrix and PostgreSQL integration test were not repeated for
this constructor-only correction. Retained test applications and data are unchanged.

## PR 85 third review (2026-11-06)

Review head `ea5e755`, same PR and checkout. Two SDK edge cases were confirmed:
legal field names inherited from `Object.prototype` could crash the form's error
rendering, and filterable columns could reuse the shared grid's query-control
names, silently losing their filters. Keep supported field names, read errors
as own properties, and reject only filterable columns whose names collide with
the grid transport. The additional `hasOwnProperty` key is rejected explicitly:
Vue's reactive proxy intercepts that key even when the DTO supplies a value.
Other inherited names such as `toString` and `valueOf` remain supported.
No storage, dependency or application permission changes.

Whole-form regressions reproduce the failure before the fix and verify error
updates/clearing in create and edit forms with the actual Inertia form model.
Constructor tests preserve usable query-control display columns and inherited
field names while rejecting the colliding configurations. Removing only the new
`hasOwnProperty` guard through a temporary Go overlay makes its regression fail.

Final `make check` passes Go race/coverage, 144 resource contract checks,
1,204 UI tests in 101 files, types, lint and the rebuilt embedded assets.
The renderer contract is regenerated, and `make externalconsumer-local` passes.
Final diff review found no further actionable issues in these corrections.
The full browser matrix and PostgreSQL integration test were not repeated for
these field-key checks; their preceding results remain scoped to the prior head.
The existing manual test applications and their data remain untouched.

## PR 85 second review (2026-11-06)

Review head `b2801aa`, same PR and checkout. A required write-only select with
one option could not emit a deliberate change: the form preselected its only
value but omitted it from updates. Write-only edit fields now start without a
value; required empty selects show a disabled placeholder. Explicit selections
remain dirty and are submitted, while create and readable defaults are preserved.

Branding recovery and conflict refresh also inferred Solid from an empty
gradient endpoint, losing the unfinished Gradient choice. The private recovery
draft now carries the editor mode with legacy inference; mode and both colors
are preserved together until explicit Apply validation. Persisted branding and
the public API remain unchanged. Scope excludes native dirty-guard redesign.

Both defects have failing-before/passing-after regressions. `make check` passes
Go race/coverage, 144 resource contract checks, 1,202 UI tests, types, lint and
the rebuilt assets. Clean consumer and smoke-tool checks pass. Independent
review found no further actionable findings in the corrections.

Full browser run `20261106t132327z-078b51fa` passes 12 groups and 20 confirmation
cases per pack using the immutable images from `20261106t131208z-6d62a9ef`.
Main pages and diagnostics have no errors. The real branding conflict runs in
a separate tab and allows exactly its verified HTTP 409 and, if Chromium emits
it, one matching resource-console message; other HTTP, console and page errors
remain failures. Empty endpoint/mode validation and the corrected save pass.
The initial container contrast-test timeout passed on an unchanged retry after
the parallel local gate ended; the failed log is retained. The final acceptance
uses fresh databases. Native dirty-guard UI and application permissions are unchanged.
Retained test applications were updated after fresh backups; Products, branding
and preference hashes are unchanged, and pre-existing sessions still authenticate.
Their PostgreSQL services and volumes were preserved.

## PR 85 review corrections (2026-11-06)

Review base `181328cc`, head `db68ed7`. Independent backend and frontend review
found three defects: CRUD Refresh did not load rows; saving unrelated fields
could clear write-only values; incomplete HEX input discarded the
entire branding recovery draft. The corrections connect Refresh to the existing
grid loader, omit untouched write-only updates and retain editable
color strings until explicit Apply validation. Both gradient endpoints still
recover together under the existing owner, permission and expiration checks.

Optional write-only update DTO fields must now be pointers. Host callbacks treat
nil as unchanged and a nonnil empty/zero value as replacement. Required write-only
fields require explicit input on every update; no unreadable value is sent to the
browser. Explicit empty/zero replacements remain dirty until saved. Existing
native navigation/unload confirmation UI is retained. No schema or dependency change.

Validation: `make check` passed, followed by final `make resources` (144 resource
contract checks and 1,196 UI tests) and `go test -race ./features/crud` for the
last required-field regressions. Targeted Go lint, `make externalconsumer-local`
and smoke-tool tests pass. Renderer fingerprint and embedded assets are rebuilt.
Independent review of the corrections found no remaining actionable findings.

Full browser run `20261106t125523z-c5fa264d` passes all 12 groups per pack and
20 confirmation cases per pack, without page/console or diagnostic errors.
Refresh is exercised in RU/EN against the actual endpoint with list conditions
preserved. URL parameter order is compared semantically, not as raw query text.

Retained test applications were replaced with these verified images after fresh
backups. Products, branding and preference hashes are unchanged; pre-existing
sessions still authenticate. Their PostgreSQL services and volumes remain intact.

## Shared confirmation viewport and accessibility (2026-11-06)

Base: `34af3a1`, same branch and checkout. Restrict this follow-up to the shared
action confirmation: viewport-bounded height with internal scrolling and 8px
button spacing on mobile. Keep the current unsaved-navigation/browser-unload
contract. No public API, dependency, permission or storage changes.

Add close-button/ARIA and sequential-focus regressions; verify the actual shipped
dialog in both packs, RU/EN, light/dark, narrow/short viewports and real browser
zoom 200%. Long confirmation prose is a test-only alteration of a genuine
Inertia action descriptor, not a production hook or a real command result.
Regenerate the CRUD renderer fingerprint and assets, run the repository gate,
clean consumer and full browser acceptance, and independently review the diff.
Upgrade only retained application images after backups and verify data/session
preservation; keep their PostgreSQL services and volumes.

The new ARIA regression and compiled-browser checks reproduced an existing
wrapper defect: non-prop attributes were lost at DialogPortal/Teleport. Explicit
attribute forwarding to the inner Reka DialogContent now carries the shared
dialog's `aria-modal` while preserving declared props/emits and class merging.
The amended independent review and all 23 focused confirmation/CRUD tests pass.
Sequential-dialog focus already passes; no controller behavior change is needed.

Complete. Final `make check` passes the Go race/coverage gate, 144 resource
contract checks, 1,186 UI tests, types, lint, formatting and embedded asset build.
Clean local consumer and smoke-tool tests pass. Native CSS paint passes 64 cases
with minimum contrast 5.072:1. Full acceptance `20261106t122907z-fcc85983` passes
all 12 groups per pack on fresh databases using the immutable source images from
`20261106t122139z-ddbb2d39`. Exact image-ID diagnostics are clean. Each pack also
passes the final 20-case confirmation matrix with RU/EN, light/dark, four viewport
sizes and actual browser zoom 200%; no page/console errors or command requests.
Outside-click tests wait for the real entry animation and paint, with a rejecting
five-second deadline. Native-zoom screenshots use the compositor without a clip
because Playwright's normal capture crops zoomed output. Mobile/zoom screenshots
were inspected. Independent review findings are resolved.

Retained run `20261106t060043z-395904ab` is upgraded with fresh private backups;
Products, branding and preference table hashes are unchanged. Existing native
sessions still authenticate and open Products, settings and the mobile calendar.
Only application images were replaced; PostgreSQL services and volumes remain.

## Theme/confirmation completion audit (2026-11-06)

Base: `7226909`, same branch and checkout. Recheck the three-state theme button
and all action confirmation paths, retaining data, preferences and runtime volumes.
Independent theme review found no defect (8 focused tests). Confirmation review
found that a valid custom CRUD command without its optional confirmation asked
about deleting the record. Index and detail now use a neutral command fallback;
Delete retains its destructive question. The TypeScript resource's confirmation
is optional, matching the existing Go JSON `omitempty` contract. Eight real
page/provider/dialog regressions cover both locales, both pages, Cancel and
accepted command/delete dispatch with the original revision. Custom bulk and
branding reset confirmations retain busy/owner/revision fences; native unsaved
navigation and browser-unload guards keep their previously documented contract.
The 64 focused page/dialog/theme/branding/workflow tests passed, followed by
`make check`: full Go race/coverage, 144 contract checks, 1,184 UI tests, types,
lint, formatting, build and embedded asset verification. Clean local consumer
passed. The native 64-case paint report matches the unchanged final CSS.
Full source run `20261106t114119z-8bb94a88` passed all 12 groups for each pack,
with no page, console or diagnostic errors. Retained runtimes were updated
without recreating their PostgreSQL services or volumes. Fresh private backups,
unchanged Products/branding/preferences checksums and successful probes using
pre-existing sessions confirm preservation. Temporary acceptance stacks and the
read-only build-cache proxy are removed after verification. No backend storage,
permission or wire-contract changes; the client type is aligned with the wire.

## Theme button and shared action confirmation (2026-11-06)

Base: `a58c07d`, same branch and checkout. The user's feedback supersedes the
theme dropdown: one button now cycles System -> Light -> Dark, retaining account
preferences, localized current-mode labels and live system-theme updates.
Data actions use one application-scoped confirmation provider and the existing
dialog/button primitives. Messages, titles and operation labels follow RU/EN;
deletion remains semantic red. Concurrent prompts fail closed; navigation,
actor/read-only transitions and requester disposal cancel pending decisions.
Rendered request IDs fence late clicks and close events from previous dialogs.
Callers snapshot targets/revisions and pass the mutation as a callback. The
provider checks its epoch and requester immediately before dispatching that
callback, avoiding the extra race gap of an awaited boolean decision.

Migrate built-in CRUD, users/admins/roles, permissions, queues, admission and
attachment actions. Preserve the existing unsaved-navigation/browser-unload
guards: Inertia's cancelled PendingVisit does not include the original visit
callbacks, so an asynchronous cancel/revisit would change that separate contract.
No public package, permission or data-schema changes. Shared confirmation sources
join the CRUD renderer fingerprint. Validate targeted lifecycle/caller tests,
the repository gate, consumer and full browser acceptance for both packs; update
retained runtimes without resetting data or volumes and commit the final result.

Complete. Initial `make check` passed Go tidy/format/vet/lint, full race/coverage
and resources. Independent review found a cancellation race between Promise
continuations; three red regressions for navigation, actor change and history now
pass with callback dispatch inside the final epoch fence. History/popstate and
accepted page changes cancel pending prompts too. Late DOM events retain their
original request ID. The final affected `make resources` passed 144 contract
checks, 1,176 UI tests, types, formatting, lint, build and embedded asset checks.
Go diagnostics, targeted CRUD/host/public-surface checks, clean local consumer
and smoke helper tests passed. Go behavior is unchanged apart from the generated
renderer fingerprint. Native paint passed 64 cases, minimum 5.072:1, with the
exact final CSS hash.

Full source run `20261106t110002z-4f167e53` passed all 12 groups for each pack with
zero page, console or diagnostic errors. It verifies keyboard theme cycling,
live System behavior and persistence, RU/EN custom confirmation text/buttons,
initial Cancel focus, Escape/cancel without deletion, accepted commands and
deletion, and mobile geometry. Both mobile confirmation screenshots were inspected.
Source builds used the documented temporary read-only shared Go cache proxy.
Retained run `20261106t060043z-395904ab` was upgraded by replacing only app images;
new backups, whole-table checksums and native-session probes confirm preserved
Products, branding, preferences and sessions. Temporary acceptance stacks and
the proxy are cleaned up; user-facing runtimes stay running. No publication.

## UI consistency follow-up (2026-11-06)

Recheck after `50c3a2f`: opening Products anonymously and signing in exposed an
uncovered ordering defect in both packs. The accepted page mounted its grid
before the auth store changed; the later success handler then invalidated the
fresh grid as if it belonged to the previous actor. A reload hid the defect.
Identity/avatar synchronization now shares the existing synchronous page-props
fence with appearance; realtime still reconciles after capabilities/session
configuration. Auth-failure fences and old-owner grid invalidation stay active.
A real Inertia/Vue setup-order regression failed before the fix and now passes;
late page props after an auth-failure login redirect remain fenced. `make resources`
passed all 144 contract checks and 1,143 UI tests, types, lint, formatting, build
and asset verification. Clean local consumer and smoke helper checks passed.
Go code and the native-paint CSS are unchanged; their previous checks still apply.
Full browser run `20261106t094051z-cc854600` passed all 12 groups per pack without
page, console or diagnostic errors, including the direct anonymous Products ->
login -> Products transition without a reload. It uses immutable source images
from `20261106t093541z-3ed1f026` on fresh databases after narrowing a browser-only
heading locator; the report records source-image provenance.
Both retained apps were replaced without changing their databases or volumes.
New private backups and before/after whole-table checksums confirm unchanged
Products, branding and preferences; pre-upgrade sessions still authenticate.
No schema, dependency, permission or persisted-data contract changed.

Base: `29e4250`, current branch `tasks/crud-sdk-gradient-review-20261106`, no
worktree. Accepted: grouped settings sidebar/mobile selector, compact branding
blocks with isolated previews, explicit system/light/dark menus, soft gradient
header/auth backgrounds, uniform opaque table hover/selection, 4px built-in
button defaults, Products Unpublish, conflict flash toast, and one RU/EN calendar
for CRUD dates and admission expiry. Reuse current preferences/branding schemas;
keep ISO date and invitation timestamp semantics and public embedding contracts.

Ownership: calendar worker owns shared date control/adapters, CRUD/admission
integration and direct date dependency; settings worker owns settings/branding
layout and theme menus. Root owns table/button/background CSS, Products and
conflict flash, translations, smoke acceptance, docs, generated assets and final
integration. No worker changes another owner's files without coordination.

Transitions: Publish draft->published; Unpublish published->draft, each with its
own permission, owner/revision CAS and transaction audit. Invalid/stale commands
make no write. Conflict retains input/revision and exposes one toast plus inline
feedback; no inbox event/replay. Date locale changes alter presentation only;
partial input blocks submission instead of reusing an old complete value.

Validation: targeted red/green regressions, Products PostgreSQL race checks,
`make check`, clean consumer, both presentation packs' full browser acceptance
and native paint/contrast checks. Regenerate CRUD fingerprint and embedded assets
together, independently review the final change, then commit. Update the retained
manual run `20261106t060043z-395904ab` without removing its databases or volumes;
preserve its login, products and branding settings. No push or release requested.

Implementation and final browser/runtime acceptance are complete. Added
red/green regressions for conflict flash, date-error focus after processing
unlocks, and identical flash messages from distinct responses. Flash consumption
deduplicates response objects instead of suppressing equal text for one second.
Calendar navigation is fenced to the API's four-digit AD range. Products
PostgreSQL `-race` passed concurrent Publish/Unpublish winner/conflict, owner
isolation, unknown-command denial and audit rollback. HTTP regression separately
checks command-specific permission denial without invoking the callback.

`make check` passed Go tidy/format/vet/lint, full race/coverage and resource
gates. Resource checks passed 144 manifest checks and 1,143 UI tests, types,
lint, formatting, typed host probes, build and embedded asset verification.
Earlier integration type errors were corrected. Native Chromium paint passed
64 cases (minimum 5.072:1), including decorative ancestor gradients, uniform
sticky-row backgrounds and 4px button defaults. Its CSS hash matches the bundle.
Clean local consumer and smoke helper checks passed.

Visual inspection caught two contrast defects missed by initial assertions:
foreground interpolation during a branded fill change, and translucent enabled
outside-month dates. Fills now change atomically; enabled dates retain full
opacity. After both packs passed 12 browser groups, screenshot review caught a
transparent calendar portal root: Reka omits the caller's scoped attribute there.
Its surface rule is now explicitly global; browser acceptance requires opaque
paint, border, stacking and contained day geometry. The final affected resource
gate passed after this correction, and the CRUD renderer fingerprint/assets were
regenerated together. Independent source and focused fix reviews are clear.

Final source run `20261106t091451z-4c1f2c82` passed all 12 scenario groups per
presentation pack, with zero page, console or diagnostic errors. It covers RU/EN,
light/dark, mobile, keyboard, system-theme changes, CRUD/commands/conflicts,
table workflows, branding rights and native paint. Final settings and calendar
screenshots were inspected. Admission datetime integration is covered by mounted
component tests; that optional module is not enabled in the retained starter.
Earlier failed runs remain diagnostics rather than acceptance evidence.

Source builds used isolated 18778/18779 ports and a temporary checksum-preserving
read-only shared Go download-cache proxy. Retained manual run
`20261106t060043z-395904ab` was upgraded by replacing only its admin images, keeping
18768/18769 addresses, PostgreSQL services, volumes and credentials. Private final
pre-upgrade dumps were saved; ordered whole-table checksums of Products,
branding and personal preferences were identical before/after. Native sessions
captured before replacement still authenticate after it; both updated settings
and mobile calendars were verified. Acceptance containers and the cache proxy
are removed after verification; retained manual instances stay running. No push,
publication or production deployment was requested.

## CRUD SDK and gradient accents (2026-11-06)

Base: `181328c`; implementation began on `tasks/crud-sdk-gradient` and was
checkpointed as `102310e` on `tasks/crud-sdk-gradient-review-20261106` in the same
checkout, without a worktree. The post-checkpoint audit is complete; confirmed
defects were repaired separately and the final validation below passed.
Accepted: declarative Go resources with embedded list/show/create/edit pages,
typed application callbacks, exact string IDs and mandatory revision fencing,
record authorization, single-record commands, existing personal table workflows
and CSV limits. Simple fields only; Products is an explicit starter module.
Application storage, transactions and business audit remain application-owned.
Custom fields use a supported client facade and matched extension bundle.

Branding adds an optional second HEX stop, fixed 135-degree gradient, adaptive
light/dark contrast, primary fills and soft active highlights. Preserve the
solid accent contract, CAS/audit/cache lifecycle, and recover both stops as one
value through existing owner-checked 30-minute branding recovery. No automatic
mutation replay or generic CRUD draft persistence.

Validation: targeted Go/UI tests, PostgreSQL race integration, public consumer,
both presentation packs in starter smoke, then the full repository gate.

Completion audits repaired Create visibility, DTO/scalar validation, optional
select blanks, delete return queries, shared custom extensions, typed data errors
and the Products publication boundary. Products has separate writable DTOs,
optional Category, read-only Status and a v2 migration preserving legacy rows.
Explicit migrate runs core and selected Products without the startup flag.
Custom component keys match in Go/TypeScript; references merge without hiding
duplicate owners. Native-session tests cover numeric/null drafts, sanitized
unknown outcomes and flash storage failures. Draft revisions remain pinned.

The second audit also repaired literal detail text and nullable boolean display.
Only option/boolean labels are translated. A dedicated solid selection foreground
accounts for stacked transparency and hover surfaces, including unset theme
presets; primary/ring/status tokens and saved HEX stops are unchanged. Active
settings tabs share the navigation treatment. Independent final review is clear.
The renderer fingerprint and embedded assets were regenerated together.

Before the checkpoint, the Go portion of `make check` passed tidy/format/vet/lint
and full race/coverage. Its resource stage encountered one HTTP parser failure
in the unchanged Vite image-assets test. The isolated test rerun passed; the
subsequent complete `make resources` passed 143 manifest checks, 1,104 UI tests,
types, lint, formatting, build and embedded asset verification.
`make externalconsumer-local`, `make starter-smoke-test` and expanded opaque-ID
HTTP regressions passed. Native Chromium paint passed all 64 cases across both
packs/modes, hover, presets and opposing gradients; minimum contrast 5.343:1.
`selection-contrast.mjs` records the exact compiled CSS hash and browser version.

PostgreSQL race integration previously passed on the unchanged storage code:
CAS winner/conflict, owner isolation, audit rollback, publication-preserving
ordinary edits, deletion, explicit migrate and v1-to-v2 row preservation.
Core dependency versions are unchanged; the starter marks its already pinned
pgx version as a direct dependency.

Fresh full browser run `20261106t034605z-1554fc86` passed all 12 scenario groups
for each presentation pack, with zero page/console or diagnostic errors. It
covers real Products CRUD/commands/views/CSV, repeated conflicts/reload, optional
select blanks, read-only publication status, Create navigation, delete query
preservation, RU mobile forms, table security/bulk flows and gradient theme/
locale/density/contrast/touch/zoom acceptance. Screenshots were visually inspected.
Every returned query key/value is checked independently of parameter ordering.

Source builds used a temporary loopback read-only proxy for the shared Go download
cache; checksum verification remained enabled. The report records this build
choice. The proxy and owned smoke containers/volumes were removed after acceptance.
Earlier failed attempts remain separate diagnostics. No accepted implementation
item remains deferred beyond explicit v1 exclusions. Source, documentation and
embedded assets are included in the checkpoint; local browser artifacts remain
outside Git. No publication or deployment was performed.

Post-checkpoint audit: nullable boolean table cells now show an em dash without
a false status icon, including an explicit computed null overriding the row value.
Standard CRUD row actions use the existing translation keys and their tooltips/
accessible names follow RU/EN. Unregistered custom labels remain literal. Four
mounted locale regressions cover these cases; native CRUD acceptance switches
locales and checks the actual row action names and tooltips in both packs.

The earlier Vite test failure was reproduced by delaying a file stream's EOF:
the client had received Content-Length bytes, but an in-place fixture rewrite
could feed extra bytes into the previous response. The fixture now atomically
replaces the file. The controlled delayed-stream check failed before this fix
and passed afterward; all eight ordinary image-assets tests also passed.
Production Vite serving behavior is unchanged.

Final post-checkpoint verification: complete `make check` passed, including Go
race/coverage, 143 manifest checks, 1,108 UI tests, lint, types and asset build.
`make externalconsumer-local` and `make starter-smoke-test` passed. Native
Chromium contrast again passed all 64 cases at a minimum of 5.343:1; its recorded
CSS hash matches the final bundle. Independent review of the SDK and the focused
follow-up diff found no remaining issues.

Fresh full browser run `20261106t045813z-0660a0e6` passed all 12 scenario groups
for each pack, including the new RU/EN action assertions, with no page/console
or diagnostic errors. This run used the same checksum-preserving read-only cache
proxy described above; both source builds and screenshots were checked. Owned
containers/volumes and the temporary proxy were removed. The unchanged storage
code retains the PostgreSQL race evidence recorded above. No push, publication
or deployment was performed.

## Appearance and personalization (2026-10-31)

PR review follow-up: preserve the existing `sso-settings-title`,
`profile-settings-title` and `security-settings-title` deep links by mapping them
to the new Account/Security sections. The AuthHub account-menu URL remains
compatible. Mounted regressions cover those legacy links, all new section keys,
unknown-hash fallback and real hash-history Back/Forward. Four regressions fail
against the original PR source; all 28 settings tests pass with the aliases.
Verification passed: 142 manifest checks, 1051 UI tests, ESLint, Prettier, core
Vue type-checking, the complete typed-host positive/negative checks and the
rebuilt embedded assets. The first typed-host compiler exited without a status
or diagnostics during memory pressure; the unchanged gate passed on a serial
1536 MiB heap rerun. Matching-lock installed dependencies were reused with
private writable caches; no dependency installation or Go checks were repeated.

Completion audit follow-up: complete. Saved personal versions survive cached
Inertia history; public brand versions also remain monotonic across owner/logout
boundaries and delayed successful PUT bodies. A retained branding editor reloads
after identity/permission changes while fencing old requests. Empty-accent
previews resolve the actual host pack separately for light/dark without changing
the live root. An 80-character unbroken name wraps within the mobile preview.
Shared mobile/coarse buttons now keep both dimensions at least 44px; the missing
English Apply label is translated.

New PostgreSQL race integration proves one winner/conflict/audit for concurrent
complete branding writes, atomic configuration and both JPEG-to-PNG logos,
rollback on a real audit SQL failure, immutable assets/ETags and replica
convergence within five seconds. The assembled `host.New` integration proves
that both admitted reads and an in-flight RCU loader join before owned auth DB
closure, including Close-before-Run. Both integration tests passed with `-race`.
The targeted command was `go test -tags=integration -race ./internal/appearance
./host -run 'TestPostgresAppearanceCASAuditRollbackAndReplicaConvergence|TestAssembledAppearanceDrainsBeforeAuthCloseAndStopsPolling' -count=1`.
Integration-tagged files have no gopls package metadata; the tagged compiler and
race tests validate them. No production Go contracts or dependency versions were
changed by this follow-up.

`make check` passed, followed by the final `make resources` after browser/review
fixes: 1042 UI tests, manifest checks, types, formatting, lint, build and embedded
asset checks. `make externalconsumer-local` and `make starter-smoke-test` passed.
Fresh full starter run `20261031t175828z-fd554ede` passed all eleven scenario groups
for each pack, with no page/console errors. Each pack measured 168 screen/theme/
locale/density/viewport combinations, four system-theme cases, desktop coarse
targets and fourteen actual Chromium zoom-200% cases. Zoom halved the layout
viewport to 720px and doubled DPR to 2 while root font size stayed 16px. Mobile
shared targets measured at least 44x44px; the same record measured 45/73px for
compact/comfortable, with visible, connected, stable row and padding checks.
Preview AA checks include empty, white, black and saturated custom accents;
the measured minimum contrast was 5.025:1. Draft palette isolation and applied
light/dark palette agreement are checked. RU/EN branding labels and keyboard
focus are asserted; screenshots of both packs were reviewed. Standalone errors
retain the documented neutral/device-theme fallback.

Independent review of fixes and acceptance assertions has no remaining findings.
Focused reruns use `scripts/starter-smoke/appearance-check.mjs` against an already
initialized owned smoke folder and reset its test brand through the native API.
Earlier failed runs remain diagnostic artifacts; the final run above is the
acceptance result. No commit, publication or production deployment was performed.

Accepted: refine the current neutral style in both build-time presentation packs.
The host keeps choosing sidebar/topbar. Personal theme (system/light/dark),
locale (ru/en), and density (default/compact/comfortable) follow the administrator
account across devices and autosave with visible failure/conflict states.
Temporary navigation state stays local; desktop collapse is owner-scoped.
Settings get Interface, Account, Security and permission-gated Admin Branding
sections. Preserve existing identity/security operations and explicit section URLs.

Branding: installation-wide name, light/dark logo, custom HEX accent; isolated
preview and explicit Apply/reset. Core PostgreSQL stores logos without optional
uploads/jobs. Accept PNG/JPEG up to 512 KiB and 1024x1024 each, normalize to PNG,
and expose only published variants. Brand writes use CAS plus transactional audit.
Use pinned gocache/rcu for immutable whole-brand snapshots, version polling at
2s with bounded SQL/refresh, and immediate refresh after save. Healthy server
replicas converge within 5s; open pages update on navigation/reload. Failed refresh
retains last good data; a committed write remains successful with pending-apply
feedback. Runtime drains saves, cancels and joins cache before closing database.

Integration contract (internal DTO/routes, no new supported Go packages):
- GET/PATCH /auth/profile/appearance: authenticated personal preference document
  {owner:string,version:number,payload:{schemaVersion:1,theme,locale,density}}.
  PATCH accepts {version,payload}; strict input and current session owner only.
- GET/PUT /auth/branding: guarded by branding:read/update. GET and successful PUT
  return {version,payload:{name,accentColor,logoLightUrl,logoDarkUrl},pending?:bool}.
  PUT accepts JSON {version,name,accentColor,logoLight?,logoDark?,reset?}; logo
  strings are base64 bytes, omitted means unchanged, empty string means remove.
- GET /public/branding/:variant (light|dark): published PNG, ETag/revalidation;
  never arbitrary IDs, paths, draft or historic files.
- Shared Inertia props: appearance (document or null), branding (flat public
  snapshot with version/name/accentColor/logoLightUrl/logoDarkUrl), and
  appearanceAccess:{brandingRead:boolean,brandingUpdate:boolean,readOnly:boolean}.
  readOnly reflects role preview. No account preferences enter shared brand RCU.

Transitions: anonymous uses separate device preferences; login applies the
server-owned profile before paint; logout/owner change discards private drafts,
requests and late replies. No automatic import of shared legacy localStorage
into accounts. Autosave serializes/coalesces edits; 409 pauses without losing
draft, and explicit resolution updates only changed fields against fresh version.
Brand preview never changes global root tokens until Apply. Default density and
unset brand tokens preserve the chosen pack; mobile/coarse controls stay >=44px.

Implemented and independently reviewed. PostgreSQL integration/race tests passed
for personal CAS/isolation, branding audit rollback, two RCU instances, immutable
assets and shutdown admission/drain. Go tidy/format/vet/lint and full race/coverage
passed through `make check`. Its resource phase initially rejected the newly
imported appearance module in the isolated app-bootstrap test; updating that
test's unrelated-service fixture closed the failure. `make resources` then passed
142 manifest checks, all 1029 UI tests, lint/format/types/build and asset checks.
The final density-only CSS adjustment was rebuilt and verified in the browser.
`make externalconsumer-local`, the starter's readonly source build and
`make starter-smoke-test` also passed. No root dependency versions were upgraded;
the existing GoCache version is now direct. Starter metadata was synchronized
with the GoDI version already adopted by the root module.

Fresh full starter run `20261031t163059z-09acafa4` passed eleven scenario groups
for each presentation pack. The new acceptance proves autosave, real logout/login
and separate-browser restoration, owner isolation, native CSRF/origin/RBAC and
role-preview guards, public PNG/ETag delivery, confirmed/cancelled keyboard reset,
mobile reflow and 200% text scaling. Compact/comfortable table rows measured
45/73px in both packs. Both page-error and console-error lists are empty.
Desktop RU/dark branding and mobile EN/light interface captures were reviewed.

Acceptance exposed and corrected implicit select labels that included their
option text; a mounted regression reproduced the selector failure and now proves
the explicit label and real autosave together. Earlier review caught late logo
decoding restoring cleared selections; generation fences and decoding-aware Apply
controls close it. Core/runtime cleanup now joins post-shutdown finalizers before
dependency closure, including Close-before-Run. A stuck accepted operation can
therefore delay Close without an overall deadline; bounded cache polling remains
independent of that deliberate ownership policy.

Starter Docker assets-stage contract tests also exposed missing recovery Go/CSS
inputs; the matching sources are copied explicitly and the isolation check covers
them. Initial failed runs remain separate evidence under the existing ignored
starter-smoke output directory. No commit, publication or production deployment
was performed for this implementation.

## Personal table workflows (2026-10-31)

PR review repairs: saved-view page sizes now follow the listing parser's 1–100
range, including the initial users/roles size of 20, without rewriting valid
custom sizes during reconciliation. Retained rows cannot be selected while a
query is pending, failed or suspended for navigation; bulk dispatch applies the
same guard. Existing successful cross-page and sort selection is unchanged.
Regression tests reproduced the rejected 20-row save and stale-row bulk target
before the repairs. The complete gridworkflow Go package and 102 focused UI
tests pass on the candidate merged with current master; the master security
and recovery changes are retained. The complete `make check` passed Go
tidy/format/vet/lint and race/coverage, then canonical `npm ci`, 138 manifest
checks, 1,004 UI tests, lint/format/types/build and embedded-asset verification.
After master adopted GoDI v0.11.0, its dependency-only change was merged
without changing any UI source or asset bytes. Go tidy/format/vet/lint and the
full race/coverage pass were repeated successfully; the local clean-consumer
probe and starter smoke helper tests also pass. The helper run uses the
available Playwright package for imports only. These review repairs have not
repeated the Docker/PostgreSQL browser run.

Completion audit follow-up: complete. Named views now show unsaved changes until
an explicit successful save. Per-view and per-table `knownColumns` snapshots add
new configured columns while preserving deliberately hidden ones. Legacy
payloads establish the current baseline without unhiding columns. Queue pages
refresh server counts after confirmed commands, retain stale counts on refresh
failure, and discard them when the session changes.

Four PostgreSQL race tests execute actual HTTP user bulk versus membership
creation in both orders, real worker claim versus deletion in both orders,
concurrent failed-job retries, and rollback after an actual audit INSERT failure.
They passed with `go test -race -tags=integration`; lock waiters are observed
through PostgreSQL rather than inferred from goroutine start. The same command
flags passed the complete `internal/gridworkflow` and `migrations` packages.
Independent source review has no remaining findings.

Final verification: `make check` passed Go tidy/format/vet/lint and the full
race/coverage pass. Its resource phase encountered the existing intermittent
Vite asset-test HTTP parser failure (`HPE_INVALID_CONSTANT`); the complete
resource gate then passed via `make resources`: 133 manifest checks, 995 UI
tests, lint/format/types/build and embedded-asset verification. The passed Go
checks were reused. `make externalconsumer-local` and `make starter-smoke-test`
also passed. Dependencies are unchanged.

Fresh full `make starter-smoke` run `20261031t091844z-30539782` passed all ten
scenario groups for both presentation packs. The expanded matrix proves both
CSV modes on all six grids, native CSRF/origin and role-preview rejection across
11 mutation cases, RBAC denial, forged-input rejection, owner isolation,
view create/update/rename/delete and dirty feedback, restoration after real
logout/login, and server-derived queue counters after bulk commands. Existing
selection, conflict, partial-result and locale/theme/keyboard checks also pass.
Both browser error lists are empty; desktop EN/light and mobile RU/dark
screenshots were visually reviewed. Reports and earlier failed attempts remain
under `output/playwright/starter-smoke/`. Owned stacks, volumes and the isolated
integration PostgreSQL container were removed. No publication or production
deployment was performed.

Accepted scope: all six built-in DataGrid tables (users, admins, roles,
permissions, active jobs, failed jobs) gain personal server-owned views, column
preferences and visible-column CSV exports (filtered up to 10,000; selected up
to 100). Explicit selection survives paging/sorting, resets on query/view/owner
changes and never persists. Bulk changes cover users delete/restore and jobs
delete/retry only; active administrators are excluded from user bulk changes.
Each item owns a transaction and a result; unknown outcomes are never replayed.

Storage: one `goadmin_admin_preferences` table, keyed by admin and namespace,
versioned JSONB (64 KiB, 20 named views). Views capture conditions, page size and
columns, never rows, current page or selection. Explicit URL/history wins over
the default view. CAS conflicts preserve local edits. Logout/session changes
discard page work and late responses.

Prerequisites: canonical user status and projection join one transaction;
membership provisioning and user mutations lock subject before membership and
projection; live leased jobs cannot be deleted. Existing audit and native
CSRF/role-preview restrictions remain authoritative. Optional metadata preserves
legacy grids and the original `/users/export` contract.

Implemented shared backend storage/export, the shared Vue workflow, all six
built-in registrations and safe commands. No new dependencies or public package
paths were introduced. Generated embedded assets and public consumer coverage
are updated. Production Inertia error handling is covered explicitly: companion
API errors retain sanitized JSON 400/401/409/413/500 rather than redirecting.

Initial validation: `make check` passed Go race/coverage, 133 manifest checks,
971 UI tests, lint/format/types/build and embedded-asset verification.
`make externalconsumer-local` passed on the final source. Real PostgreSQL tests
proved CAS concurrency, owner/namespace isolation, cascade deletion, canonical
and projection rollback, provisioning serialization, and live-lease protection.
Independent security/data/lifecycle review has no remaining findings.

Full starter run `20261031t082906z-f10c0302` passed ten scenario groups for each
presentation pack, including real saved views/columns, default versus explicit
URL, cross-page selection/cap100, selected/filtered CSV, real second-tab 409,
user delete/restore with administrator skip, and queue delete/retry. Both browser
error lists are empty. Desktop EN/light and mobile RU/dark screenshots were
visually reviewed. Owned stacks, volumes and the extra integration PostgreSQL
container were removed.

Real acceptance exposed and corrected lazy history provenance, missing search
visibility for the actual searchMode wire property, and Inertia redirecting API
errors. A transport regression reproduced HTTP 431 for 100 UUIDs plus a cookie;
a bounded 16 KiB request buffer fixes it. Initial failed runs remain separate
evidence; final acceptance uses freshly built images and isolated data.
No publication or production deployment was performed.

## Dashboard review follow-up (2026-10-29)

Goal: retain the complete last successful card content, including a status-only
result, and preserve each administrator's saved refresh preference across owner
changes and teardown. Reset active timers on owner change; restore the saved
preference on dashboard mount. An explicit user toggle persists immediately for
its current owner; programmatic hydration/reset never writes a preference.

Status and metrics retain their original timestamp through provider/network
failures. The old status remains visible in a neutral tone alongside the stale
warning. A successful response without a status removes the previous status.

Regression tests reproduced both findings before the fix. Nine new regression
cases cover repeated provider/network failures, status-only rendering and live
locale, recovery without status, queued/flushed owner changes, terminal cleanup
and remount. Existing revocation checks also prove the old status is discarded.
The focused source review found no remaining issues. `make check` passed Go
race/coverage, 132 resource-manifest checks, all 950 UI tests, lint, formatting,
types, frontend build and embedded-asset verification. Generated assets are
updated. The full Docker starter smoke was not repeated for this frontend fix.

## Dashboard summaries and host cards (2026-10-29)

Accepted: immediate dashboard shell; asynchronous permission-scoped queues and
personal unread-notification summaries; additive host cards through the existing
host facade; navigation-only links; existing section catalog below the cards.
Use shared rendering, RU/EN, both presentation packs and light/dark. No graphs,
custom Vue widgets, mutations, new public packages, dependencies or migrations.

State contract: provider errors never become zero; retain successful same-owner
values/timestamps as stale, but discard omitted/revoked cards and all data on
owner change. Abort/ignore old responses. Refresh is manual with an opt-in,
per-admin browser preference for visible-only 60-second updates, no overlapping
requests and one refresh on visibility resume. Terminal auth and unmount stop
all refresh work.

The wire contract uses a descriptor-only `dashboard` page prop and protected
GET /dashboard/data snapshots: owner (decimal admin ID string), ordered cards,
optional snapshot updatedAt. Each card has key/title/links/metrics, optional
status/updatedAt and loading/ready/unavailable state. Text has literal text and
optional ru/en translations. Providers receive copied canonical identity and a
standard context with a two-second deadline; at most four run concurrently.
Authorization happens before provider execution. Host callbacks are borrowed,
concurrency-safe and cancellation-aware. Registration is validated at assembly.

Implemented with focused backend/frontend lifecycle and permission regressions.
Independent security/data-lifecycle review has no remaining findings. Targeted
Go race tests and lint passed; make check passed its full Go race/coverage and
resource gates (132 manifest/integration checks and 941 UI tests). The generated
clean-consumer probe now exercises dashboard facade types; make
externalconsumer-local passed. Tagged source-starter tests passed as well.

Full run `20261029t160424z-a1506edd` passed nine scenario groups per presentation
pack, with zero console/page errors. Real queue counts, per-admin unread counts
(two versus one), host registration, narrower link permissions, manual refresh,
persisted opt-in, live locale and mobile rendering are verified. A single explicit
HTTP snapshot override verifies stale-card rendering; backend errors/timeouts are
covered separately by Go regressions. Screenshots were visually reviewed. Both
owned stacks and volumes were removed.

Initial Docker attempts exposed a pre-existing expiry-test race: the test's
100ms deadline could be renewed by the watchdog during its 150ms sleep. The
fixture now injects a controllable clock into the real coordinator and advances
past the deadline after requests are sent, preserving all rejection/draft
assertions. Its 16 targeted tests, type/lint/format checks and independent review
passed; final Docker builds repeated the complete resource tests with this fix.
The unchanged Go pass was reused. No external delivery, publication or
production deployment was performed.

## Navigation cancellation follow-up (2026-10-29)

Goal: close the record-editing acceptance by fixing destination reads cancelled
on Inertia navigation, while retaining departing-page command fences, same-page
save/validation behavior, document-owned maintenance and native history safety.
Runtime palettes, dashboard changes and further theme work remain deferred.

The regression reproduces cancelled destination reads with the real pinned
Inertia router and a delayed session-maintenance response. Cancellation now
runs synchronously when the Vue adapter swaps to a different page, after lazy
resolution/history decryption and before destination setup/mount. Same-page
updates and hash changes keep their commands. The late navigate event only
cancels obsolete legacy recovery.
Python bytecode is removed from source control and ignored.

Regression checks reject both late navigate cancellation and early cancellation
before lazy resolution. The real Vue/Inertia entrypoint test also proves the
fence precedes destination mount, including client-side visits. Independent
session-safety review has no remaining findings.

Go tidy/format/vet/lint and race/coverage from make check passed. Its resource
phase first exposed the entrypoint harness's new import requirement; after fixing
that fixture and test types, final make resources passed 132 manifest/integration
checks, 913 unit tests, types/lint/build and embedded-asset verification. Smoke
infrastructure passed eight Python and five JavaScript checks.

Full browser run `20261029t143440z-b843bba3` passed all eight scenario groups on
both freshly built packs, with zero console/page errors. Both mounted role-page
reads succeed on normal navigation and native Back/Forward restoration; role
assignment, restricted login and server-side 403 remain verified. Both owned
stacks and volumes were removed. The preceding run found an overly strict test
URL expectation after Back (the grid restores its query); the corrected harness
accepts the list query and waits for the actual list row before Forward.
The record-editing iteration's full acceptance is now complete. Changes remain
local; no publication or production deployment was performed.

## Record editing workflow (2026-10-29)

Accepted: users/admins list -> view/edit -> save in place -> explicit return to
list with search, filters, sort and pagination. Shared form composition retains
page-owned fields, permissions and email-confirmation behavior. No draft storage;
internal GET navigation confirms dirty forms; browser Back/Forward cannot be
cancelled. Return targets are restricted to the same resource list.

State contract: success clears dirty state and emits one success notification;
field/form errors retain input and dirty state; conflict/unknown outcomes never
become success and are never replayed automatically. Direct edit links fall back
to their resource list. Submission disables form actions.

Implemented shared RecordEditForm composition, validated same-resource returnTo
navigation, non-field handler error bags and opt-in users in the isolated starter.
Production MiddlewareErrorListener regressions prove generic user failures retain
input and roll back canonical changes. Independent review additionally corrected
missing EN feedback and reactive page-action text during live locale changes.

Validation: targeted handler tests and nested starter readonly tests passed.
make check passed Go tidy/format/vet/lint and race/coverage, 131 manifest tests,
907 unit tests, types/lint/build. After the final locale fix, make resources
passed again with 908 unit tests; unchanged Go checks were reused. The smoke
infrastructure passed eight Python and five JavaScript checks. The Go file scan
now excludes ignored output artifacts so candidate snapshots are not formatted
as GoAdmin source.

Real record-editing acceptance passed seven scenario groups per pack with zero
console/page errors. Run `20261029t135623z-4f013760` used unchanged source images
from its initial build, fresh isolated PostgreSQL/upload volumes and the corrected
browser harness. The report explicitly records profile `record-editing`. It
proves real filtered second-page list/view/edit/save/reload/return, dirty leave
confirmation, English success feedback and live RU/mobile dark layout. Screenshots
were visually reviewed and the owned stacks were removed. Reproduce this scope
with `SMOKE_RECORDS_ONLY=1 make starter-smoke`.

The initial full starter gate failed. Its separate role-assignment phase
exposed a global auth lifecycle problem: app.ts cancelled the session
coordinator on Inertia navigate after the target role page starts its mounted
reads, so those reads are refused before fetch and logged as console errors.
Evidence: full run `20261029t135330z-5d847517`. A later attempted wait for these
responses timed out and was removed. The full profile remains strict and this
problem was not hidden by the record-editing profile. The authorized navigation
cancellation follow-up above fixes this defect and closes the full gate.
No publication or production deployment was performed.

Browser iteration exposed an unrelated transient HTTP parser failure in an
existing Vite asset test and incorrect smoke search assumptions. Admin search is
an email prefix; both synthetic accounts now share the smoke prefix. No search
behavior was changed.
Deferred ideas: runtime palette selection, useful dashboard, polished second
presentation pack. These have no approved implementation contract yet.


## Real-host presentation acceptance (2026-10-22)

The accepted follow-up uses two isolated source-candidate starter instances:
standard and topbar, with core plus access, jobs, uploads, queues and realtime.
Notifications/authmail and NotifyHub are deferred. Each instance owns fresh
PostgreSQL/upload volumes and generated test secrets; existing starter settings
and data are outside the test. Keep both instances available after the requested
interactive acceptance run.

The upload queue observes an acknowledged server task through Inertia
navigation. Its application-scoped owner handles status events, bounded
polling, unknown/recheck and teardown. Widgets continue to own field assignment
and completion fences; task completion alone must not release recovery metadata
or claim that a form was saved. Logout/owner changes invalidate stale work.

The controller passed 106 focused lifecycle/widget tests, including red/green
navigation and owner-change regressions. `make check` passed; after review and
real-host fixes, the final `make resources` passed 108 manifest/build checks and
781 unit tests plus types/lint/build. The unchanged Go pass was reused. The
nested starter module was aligned to the root's already required GoAuth v0.12.0;
its readonly tests passed.

The repeatable entrypoint is `make starter-smoke KEEP=1`, with run-scoped
cleanup and ignored diagnostics. Infrastructure checks pass eight Python tests
and five browser-gate helper tests. The first Docker attempt exposed missing
assets-stage contract-test inputs; these are now copied and inventory-tested.
The real-host probe also exposed incorrect error focus: a named wrapper was
selected before its input. `AdminForm` now selects an enabled control inside
its own form after processing unlocks; six focused tests and independent source
review passed. Visual inspection of the first all-green host run found that
the topbar production CSS created its base layer before Tailwind's theme layer,
so light fallback tokens
overrode the pack accent and dark palette. Loading core CSS first fixes the
precedence. A real production-build regression and computed-paint assertions
now guard that ordering; attribute-only theme checks were insufficient.

Fresh run `20261022t140046z-9e218af9` passed all seven scenario groups for both
rebuilt packs, with genuine terminal WebSocket delivery across navigation,
persisted file/recovery checks, server RBAC denial, profile validation/save and
mobile/keyboard/mode/language acceptance. Both browser error lists are empty.
The aggregate report records source/dependency/image identity and measured
paint; screenshots were visually reviewed. Both isolated instances remain
running for the requested comparison. See [presentation QA](presentation-packs-qa.md)
for the evidence boundary. Nothing was published or deployed to production.

## Build-time admin presentation packs (2026-10-22)

The agreed scope is a build-time theme pack with interchangeable admin/auth
shells over shared page logic and interaction behavior. The existing design is
the default; a top-navigation/split-auth example proves the replacement boundary.
Light/dark remains an independent user preference. Standalone HTML errors retain
their neutral fallback; public-site themes and runtime design selection are out
of scope. Existing CSS presets, host overrides and explicit page layouts remain
compatible.

Implemented through `@admin-core/presentation`, optional `AdminExtension.theme`
and one declared source-manifest `themeModule`. Core-owned navigation, flash,
notifications and upload lifecycle sit outside the replaceable shells. Shared
controls expose semantic tokens/hooks and enforce interaction states. The
reference includes two shells and CSS, with no business-page copies.

Verification completed: Go tidy/fmt/vet/lint/race+coverage during `make check`,
the repaired and rerun resource gate (107 manifest tests, 753 unit tests,
types/lint/build), isolated reference and legacy CSS-preset builds, 160 browser
states and 76 interaction/style checks. Final browser checks also fixed controlled
checkbox bindings, clipped keyboard focus in the horizontal menu and readonly
text contrast. See [presentation QA](presentation-packs-qa.md) for evidence,
the initial resource-harness failure and verification limits. No publication or
deployment is claimed.

## Atomic admin role mutations (2026-10-05)

Attach, detach and explicit replacement acquire canonical actor/target subject
locks in sorted order before reading roles or checking protected administrators.
The existing GoAuth v0.5.1 managed transaction joins projection reads and RBAC
writes; no new GoAuth API, schema or dependency version is required. Projection
subject mappings are rechecked after locking. HTTP success and informational
responses are emitted only after commit; failed or uncertain transactions are
not retried automatically.
A host-supplied subject checker remains the route/action authorization guard;
transactional canonical-state checks use the AuthAdapter database handle rather
than passing its transaction to a separately opened checker handle.

Attach/detach keep their existing idempotent behavior, response forms and
self-super-admin restriction. Explicit replacement remains a full replacement,
while its protected-target checks now share the same transaction. This does not
introduce a global last-administrator policy, session rotation or new audit
events. No real account permissions are changed by installing this code.

## Opt-in canonical audio consumers (2026-10-04)

Add `host.UploadsConfig.Strategies` through module assembly and bootstrap to the
existing canonical handler. Validate ASCII names, reserved built-ins and
nil/typed-nil strategy values; snapshot the caller map and isolate repeated
assemblies. Strategies remain borrowed concurrency-safe host objects. The full
client already accepts string categories, so preserve that API and cover audio
metadata plus `/complete` in regression tests. No production client logic or
pending-TUS quarantine contract changes are required.

Built-in policies, auth/CSRF, manager scoping, task status, replacement/deletion,
finalization and upload routes are unchanged. A feature owns its named audio
strategy and entity authorization; it selects explicit MP3/WAV MIME/size limits.
Audio requires GoUploads v0.11.0+ original-only processing. Dependency publication
and final verification are tracked separately; no validation claims are made by
these source notes.

## Identity-only public assets (2026-10-04)

The `/public` GET/HEAD namespace bypasses the global compressor when an owned
public filesystem is mounted. Its static handler keeps compression disabled.
This prevents fasthttp v1.74.0 from asynchronously reading an embedded file while
client disconnect cleanup resets/seeks/pools that same reader. Dependencies,
public API, UI source and embedded asset bytes are unchanged. No response body
materialization, fake encoding, request-header override or compression cache was
introduced.

Compression selection uses Fiber's effective path and case setting with a full
segment boundary; `/publicity` stays dynamic. Host middleware rewriting another
namespace into `/public` after selection is outside this policy. Existing static
routing (including filename aliases), fixed-entrypoint cache rules and auth/error
fallthrough remain intact. Existing byte-range-disabled behavior remains full 200.
`Vary: Accept-Encoding` is added after static processing, including 304, so upstream
response resets cannot remove it. Existing `Vary: *` remains intact.

Only a successfully found representation (200/206/304) can become an empty 406
when identity is explicitly refused. Exact identity and wildcard coding tokens
are recognized across repeated fields, explicit identity overrides the wildcard,
and any zero-weight duplicate excludes that coding. Parsing is tolerant: media-type parameter syntax and finite numeric weights
between zero and one are accepted; unparseable/out-of-range entries are ignored. Representation headers are cleared, the original synchronous stream is
closed and Content-Length is set to zero; unrelated response headers remain.
Ordinary gzip-only offers implicitly accept identity. Redirects and errors retain
their existing handling, but GET/HEAD fallthrough within `/public` also uses
identity. POST and dynamic compression outside this namespace are unaffected.

The real loopback HTTP regression deliberately closes 100 responses after headers
without draining: default gzip negotiation plus gzip/br/deflate/zstd offers. Each
batch is followed by an exact complete embedded app.js byte comparison. Tests also
cover MIME, cache/validators, HEAD, range requests, no-transform, status/error
handling, path boundaries/aliases, and dynamic compression isolation. This changes
static wire representation, may increase transfer size, and makes no bandwidth or
full wire-compatibility claim. Reverse-proxy compression is independently optional.

## WebSocket v0.2.0 integration (2026-09-30)

Scope: published gowebsocket v0.2.0, trusted pre-handshake admin identity,
bounded Fiber HTTP deadlines, handler-before-stream shutdown and a documented
plain JSON client contract. Preserve existing upload notification field names,
the /ws route, and ownership of supplied streams. No publication or deployment.

Implemented: removed the gowebsocket replacement and ordinary consumer-probe
override; configured a typed extractor and explicit JSON wire format; exposed
10s/10s/120s default HTTP timeouts with positive overrides; added explicit server
drain with returned errors and a Fiber fallback hook. Nil realtime modules create
independent owned streams per assembly; Close and failed construction release
owned resources. The upload event bridge restores concrete models after the
stream's JSON snapshots. Frontend parsing already uses JSON and retains its
schemas. Shared teardown stops HTTP even when an individual caller's drain
deadline expires; direct Fiber and Server shutdown share the same connection drain.

Verification:

- Real Fiber WebSocket tests cover checked admin session identity, ambiguous
  cookies, plain JSON, invalid frames and codes 1003/1008/1009/1013. The 1013
  test terminates the subscription; it does not simulate a physical slow client.
- `make -k tidy-check fmt-check vet test-full externalconsumer-local` passed,
  including the full Go race/coverage run and consumer resolution with the
  published websocket dependency. Targeted race tests and independent lifecycle
  review also passed after correcting the deadline shutdown path.
- The resource gate passed: manifest tests, 38 Vitest tests, ESLint/Prettier,
  Vue type checking and production asset build.
- `go run golang.org/x/vuln/cmd/govulncheck@v1.7.0 ./...` passed: no reachable
  vulnerabilities; three module-level advisories have no imported affected packages.
- `make check` remains blocked by seven lint findings in the existing profile
  test changes (`http/handlers/auth/profile_settings_test.go` and
  `services/adminservice/email_reauthentication_test.go`). WebSocket changes have
  no remaining lint findings. Gopls retained stale test buffers; compiler/vet
  and executed tests verify the current files.

Limits: handshake authentication does not add live socket revocation on
logout/expiry; callbacks that ignore cancellation cannot be forcibly terminated.
No production/device smoke, publication or deployment was performed.

## Modular runtime (2026-09-30)

Accepted scope: Go 1.27, one module/version, PostgreSQL-only minimal core,
explicit access/jobs/uploads/queues/notifications/realtime/authmail modules,
typed feature SDK, coordinated GoAuth transactions, and migration of site and
tsop. Keep existing data and migration history. No publication or deployment.

The core owns auth, membership, current RBAC checks, CSRF, first-admin setup,
basic profile and the UI shell. Modules declare dependencies; assembly rejects
missing dependencies rather than mounting them implicitly. Construction starts
no workers. Runtime supervises and joins owned workers; borrowed clients and
host workers keep their host lifecycle.

Implemented: GoAuth explicit disabled mail delivery and shared SQL executor;
PostgreSQL Fiber sessions; module registry/runtime and conditional bootstrap;
atomic provisioning/profile/preview updates; capability-driven client; supported
consumer manifests; the minimal starter; and site/tsop adoption. The detailed
acceptance evidence and review corrections are recorded in the final modular
core section below. No release or deployment was performed.

TODO after the typed SDK: declarative CRUD built on the same actor, guards,
rendering and module contracts. It is deliberately outside this implementation.

## 2026-09-27 Public admin readiness

Scope: make the current embedded admin usable by both host developers and
signed-in administrators without changing the supported package list. The
built-in UI remains Russian-only. A new independent local starter demonstrates
the complete host wiring while production integrations remain free to supply
their own infrastructure and notification transport.

Decisions:

- Preserve `host.NewOutbox` and add `host.NewOutboxRuntime` for process lifecycle
  supervision; do not expose internal worker packages to hosts.
- Build the home from the permission-filtered menu, group access administration
  separately from system queues, and fall back to the first permitted route
  after login. Keep demo screens in local/development environments only.
- Keep the Node manifest suite and Vitest component suite separate; both run in
  the local resource gate. Probe the *selected* Go dependency version after
  external-consumer resolution, not just whether a requested version exists.
- Document the MIT license and private vulnerability reporting. Enabling the
  GitHub repository setting remains separate from adding `SECURITY.md`.
- Align `host.NewCSRFService` and the starter's CSRF cookie name with the
  embedded client's `csrf_token` default. The first browser smoke exposed a
  419 on registration when the starter used `csrf_`; matching the names made
  the flow complete.

Verification:

- `make check` passed: Go tidy, formatting, vet, lint, race/coverage, local
  external-consumer probe, UI manifest tests, 13 Vitest tests, Vue type check,
  and production asset build.
- `npm audit --audit-level=high` passed after compatible lockfile updates;
  moderate advisories remain below the release gate's threshold.
- The local Docker Compose starter built a fresh UI and server, applied
  migrations, and returned 204 from `/healthz`. Browser smoke created the first
  administrator, signed in, reached the permission-filtered home, loaded the
  administrator list, and confirmed the setup link disappeared afterward.
- The starter's own tests passed with `go test -race ./...` in a temporary Go
  workspace using this checkout. Its `go.mod` and `go.sum` were tidied against
  the verified remote `v0.6.1` tag without persistent local replacements.
- Clean public-consumer resolution remains unverified while pinned private
  modules and the goauth pseudo-version are unavailable to external users. A
  direct `GOWORK=off go test ./...` of the standalone starter cannot compile
  until a new goadmin tag contains `host.NewOutboxRuntime` and its module pin is
  updated. No tag was created, repository visibility changed, or deployment
  performed.

## 2026-07-19 Nullable existing-account admin projection

Observed behavior:

- First-admin registration correctly reused an existing canonical public-site
  account with the same email and verified its local password.
- That account legitimately had `NULL` in optional `auth_subjects.username`.
  After creating the `administrations` membership, `adminrepo.GetByID` scanned
  canonical fields into the legacy string-valued `models.Admin` projection and
  failed before the Super Admin role could be assigned.

Decisions and tradeoffs:

- Preserve the documented existing-account contract: do not rewrite the
  canonical subject, profile, credentials, password version, public ID, or
  subject kind during admin provisioning.
- Normalize nullable canonical `username`, `name`, `last_name`, and optional
  local `password_hash` to empty strings only in admin projection SELECTs.
  Canonical storage remains nullable and owned by `goauth`.
- Cover both the generated SQL contract and a real PostgreSQL row whose
  optional canonical profile fields and local credential are absent.

Verification:

- `go test ./infrastructure/pgsql/repositories/adminrepo -count=1` passed.
- `go test -race ./infrastructure/pgsql/repositories/adminrepo -count=1`
  passed.
- The existing-account first-admin handler regression test passed.
- The targeted PostgreSQL integration test with a nullable canonical profile
  passed against the site integration database.
- `go vet ./infrastructure/pgsql/repositories/adminrepo` and `git diff --check`
  passed.
- Targeted `golangci-lint` completed with zero issues; it reported only the
  repository's existing `gomodguard` deprecation warning.
- `gopls` diagnostics could not load the sibling module from the active `site`
  root workspace; package compilation, vet, race, and integration checks were
  run directly from the `goadmin` module instead.

## 2026-07-19 GoLand module-cache exclusion

Observed behavior:

- The Makefile intentionally places `GOCACHE`, `GOMODCACHE`, `GOPATH`, npm,
  and linter caches under the ignored repository-local `.go-cache` directory.
- Go module downloads inside `gomodcache` are owned by the current user but are
  read-only by design. GoLand discovered the cached published
  `goadmin@v0.3.0-alpha.1` as a nested module and attempted to update that
  module's read-only `go.sum` during its setup `go list` call.

Decision:

- Keep the repository-local caches used by the Makefile, but exclude
  `.go-cache` from the local GoLand module content root in the ignored
  `.idea/goadmin.iml` file.
- Do not recursively change module-cache permissions and do not enable
  `-modcacherw`: both approaches would let the IDE mutate downloaded module
  contents while leaving the incorrect nested-module discovery in place.

Verification:

- `xmllint --noout .idea/goadmin.iml` passed and the `.go-cache` exclusion is
  present in the module content root.
- `go list -m -json all` passed from the real repository root.
- Ownership inspection confirmed `amir:staff`; the cached module's `go.sum`
  remains intentionally read-only (`0444`). GoLand may need one project-model
  reload to apply the changed local `.iml` file to the already open session.

## 2026-07-19 Clean-install migration squash

Request: make `db/migrations` describe only the final production schema because
the first production deployment will use a clean database and does not need to
replay historical compatibility transitions.

Decisions and tradeoffs:

- Kept one creation migration per final goadmin-owned table instead of folding
  every table into one large SQL file. This preserves readable dependency order
  and focused `goose reset` behavior without preserving obsolete schema states.
- Folded the final projection shape directly into `administrations` and
  `users`: canonical identity and credential columns remain owned by `goauth`.
- Removed legacy auth table creation, its later cleanup migration, the old
  `admin_roles` bridge, and ownership-transfer no-op migrations. A clean install
  runs canonical `goauth` migrations first, so duplicating those tables in the
  goadmin pack is incorrect.
- Added the current hash-only first-admin setup-token table to the monolithic
  pack; it was already part of the supported core migration pack but missing
  from this integration-test/legacy runner path.
- Retained Down sections for tables that exist in the final schema because the
  repository integration harness uses `goose reset` during cleanup.

Verification:

- `make check` passed under Node.js 24:
  tidy check, vet, 73-linter policy, all unit tests, five race runs, coverage,
  clean external-consumer probe, zero-vulnerability npm audit, client manifest
  tests, Vue type-check, and production Vite build.
- A real PostgreSQL clean-install run applied canonical `goauth` first and then
  all eight `db/migrations` files through version `20260710120000`; `goose
  reset` removed the goadmin pack cleanly afterward.
- PostgreSQL integration suites for files and the three queue repositories
  passed against the squashed pack.
- The broader integration invocation also reached the final schema but exposed
  unrelated existing fixture failures in `adminrepo` (duplicate canonical
  `subject_id`) and `adminseed` (missing expected seeded role assignment); no
  migration statement failed.
- `git diff --check` passed.

## 2026-07-19 Existing account first-admin bootstrap

Request: allow a public-site account to become the first administrator under
the same canonical email, then merge the verified change into `master`.

Decisions and tradeoffs:

- Reuse the existing canonical subject instead of weakening the global email
  uniqueness invariant or treating a duplicate-key error as an upsert signal.
- Require the existing local password to match before granting the first admin
  membership. A missing local credential and a mismatch both fail closed.
- Preserve canonical profile fields, credentials, password version, public ID,
  and subject `kind`; admin access comes from the `administrations` membership
  plus the canonical Super Admin role.
- Keep token consumption, subject lookup/password verification, projection
  provisioning, and role assignment inside the existing transaction and
  advisory-lock boundary. Failure therefore rolls back setup-token consumption.
- Add a dedicated projection method to the internal admin auth adapter so the
  handler does not synthesize canonical writes or catch unrelated PostgreSQL
  uniqueness failures.

Verification completed:

- Targeted unit tests for the auth handler and canonical admin adapter passed.
- Targeted race tests for both changed packages passed.
- `make check GOAUTH_VERSION=v0.1.6` passed with Node.js 24.5.0: tidy
  check, vet, 73-linter policy, all Go tests, five race runs, coverage output,
  clean external-consumer probe, zero-vulnerability npm audit, manifest tests,
  Vue type-check, and production Vite build.
- `git diff --check` passed. The existing Vite chunk-size warning remains
  unchanged and is outside this bootstrap change.

## 2026-07-17 Host-neutral role guidance

- Replaced CMS-specific role guidance on the reusable roles page with generic
  permission-composition wording.
- Kept role behavior unchanged: permissions still accumulate across assigned
  roles, while the super-administrator retains the complete permission catalog.
- The host must rebuild its embedded admin bundle after adopting the corrected
  goadmin version; generated `dist` assets are not edited directly.

## 2026-07-15 CMS role preset facade

- Added a type-safe `host.RolePreset` alias and `host.WithRolePresets` option.
- The host facade contains no CMS policy and no duplicate persistence logic; it
  delegates to the supported `goauth/integration/roles` boundary.
- This is an additive API inside the already supported `goadmin/host` package.

## 2026-07-14 Stable v0.3.0 Promotion

- Promoted the verified `v0.3.0-alpha.2` candidate to stable `v0.3.0` without
  expanding the machine-readable external consumer surface.
- Kept `goauth v0.1.4` as the exact stable authorization baseline and retained
  the published clean-consumer and admin UI build gates.
- Historical alpha notes below remain as release provenance; active release
  instructions now target the stable tag.

## 2026-06-04 Project Initialization

Request: initialize the project context, analyze the repository, fill
`AGENTS.md`, and create focused project docs if useful.

Decisions and tradeoffs:

- Kept `AGENTS.md` as the short operational entrypoint for future agents.
  Detailed package, host facade, migration, feature, and verification context
  now lives in `docs/project-context.md`.
- Created `docs/` because the repository had no local docs directory and the
  public surface is too nuanced for `AGENTS.md` alone.
- Preserved existing dirty worktree changes in `Makefile`, `README.md`,
  `RELEASING.md`, `go.mod`, and `go.sum`. Those changes predated this pass and
  were used as current local context rather than reverted.
- Treated `reference/externalconsumer.SupportedPackages` as the source of truth
  for stable public imports, then aligned the new docs around that manifest.
- Read shared agent-context pages for `goadmin` and `goauth`; no direct conflict
  with local verified docs/code was found, so no shared wiki update was made.
- Did not run the full `make` gate because this was a docs-only initialization
  pass and the repository already had unrelated code/module changes.

Verification:

- `git diff --check` passed after the documentation edits.

## 2026-07-10 CMS embedding prerequisites

Request: implement the first dependency stage of the reusable CMS platform
plan in goadmin.

Decisions and tradeoffs:

- Added a narrow `host.App.CurrentActor` result containing only admin ID and
  canonical subject ID. Authorization remains an explicit RBAC check; actor
  identity is not a trusted permissions container.
- Replaced the single-root UI discovery assumption with deterministic
  multi-root source manifests. Static generated imports keep Vite analyzable;
  duplicate page/extension keys, invalid dependency graphs, symlinks, and
  fingerprint drift fail the build and runtime validation.
- Kept `VITE_ADMIN_EXT_ROOT` as a compatibility input. New module work should
  use `VITE_ADMIN_EXTENSION_MANIFESTS` and structured server-side
  `ClientExtensionRequirement` values.
- Kept stable `app.js` and `app.css` entry names because current templates load
  those paths directly. Secondary chunks remain hashed. A fully hashed entry
  needs a separate template manifest-resolution change and was not hidden in
  this boundary update.
- Made first-admin registration fail closed and goadmin-owned. The token is
  hash-only, expiring, one-use, and consumed inside the admin creation
  transaction under a PostgreSQL advisory lock. Expiry and consumption use the
  database clock so web replicas do not disagree because of host clock skew.
- Put interactive setup secrets in a URL fragment instead of a query string so
  the initial request and access logs cannot contain the token. Vue extracts
  and clears the fragment before submitting the form body.
- Required `/dev/tty` or a `0600` file/descriptor before token issuance.
  Non-interactive execution without a secure channel exits before touching the
  token store; output failures revoke the newly issued token.
- Added a transport-neutral subject permission checker over the canonical
  goauth role guard. Hosts can construct it before the feature registry, pass
  it to CMS authorization, and reuse the same checker during goadmin install,
  avoiding a circular composition dependency and duplicate role caches.
- Refreshed only lockfile versions allowed by existing semver ranges to remove
  all 40 npm audit findings (including three critical) without forced or major
  dependency upgrades. Added the high-severity audit to the standard resources
  gate; type-check and Vite production build remain green on the remediated
  graph.
- Preserved the admin seeder API shape with a variadic explicit account, but
  removed implicit credentials. Existing source still compiles; invoking the
  seeder without one explicit account now fails safely.

Verification completed during implementation:

- `make prepare` stages (`tidy`, generation, Go formatting, and lint-fix)
- `make check` with project-local Go, module, linter, and npm caches: vet,
  lint, unit tests, five race-test runs, coverage artifact, local
  external-consumer probe, `npm ci`, `vue-tsc`, and Vite production build
- `go test ./...`
- `npm run build` in `resources/`, including manifest tests, `vue-tsc`,
  Prettier, ESLint, and the Vite production build
- PostgreSQL integration test for hash-only storage, rollback-safe consumption,
  one-use semantics, and permanent closure after an admin exists

Known follow-up signals:

- Vite reports the existing main chunk above 500 kB; entry hashing/code-splitting
  remains the explicit asset-resolution follow-up described above.
- Published clean-consumer validation remains impossible until this change has
  a new semver tag.

Go validation scope follow-up:

- Restricted formatting, linting, vetting, and tests to packages owned by the
  module. A populated `resources/node_modules` tree may contain Go source, but
  third-party npm implementation files are not part of goadmin's Go validation
  surface.
- Enforced the documented Node.js 22.12 minimum before installing or building
  admin resources. Engine warnings on an older runtime can no longer pass the
  aggregate prerelease gate.

Additional client-extension compatibility fix:

- Relaxed only the generated extension-page module cast boundary so Vue pages
  with typed required props remain compatible with the common Inertia page
  map. The builder still validates extension keys, dependencies, source
  fingerprints, duplicate page keys, and the emitted runtime manifest.

Dependency advisory follow-up:

- Removed the unused `@vue/test-utils` and `shadcn-vue` development packages;
  neither was referenced by resource scripts or source imports, while both
  retained vulnerable transitive tooling.
- Upgraded the compatible ESLint/Vue TypeScript toolchain to the first current
  releases whose dependency graph contains the patched glob expansion path.
  ESLint 10 raises the resource-tooling minimum from Node.js 22.12 to 22.13 on
  the 22.x line; Node.js 24+ is also supported.
- Keep online audit lookup in publish/release readiness. The normal `check`
  remains deterministic and source-local.

Prerelease gate follow-up:

- Split pre-tag `publish-readiness` from post-tag `release-readiness`. Both run
  the complete local module, external-consumer, race, coverage, and admin asset
  checks; only the latter requires the exact published module to resolve.
- Declared `v0.3.0-alpha.0` as the expected prerelease for the new host facade,
  typed extension pages, and DB-backed first-admin token surface. The existing
  `v0.2.3` baseline remains unchanged until publication actually occurs.

## 2026-07-13 Browser admin bootstrap correction

Observed behavior:

- The login route returned a valid Inertia page payload for `auth/LoginPage`,
  and Vite served both `/@vite/client` and `/src/js/app.ts` with HTTP 200, but
  the browser left `#app` empty without reporting an application exception.
- The next browser import, `/.admin-extensions/generated.ts`, received a host
  backend `302` redirect to `/auth/login`. The host's Traefik development rule
  did not route that package-generated Vite module, so the browser stopped
  evaluating the graph before the client entrypoint could mount Vue.
- The published `v0.3.0-alpha.0` browser entrypoint also carried an unnecessary
  `renderToString` option and direct `@vue/server-renderer` dependency. Inertia
  ignores the render callback on its browser branch, so this was not the blank
  page root cause, but it incorrectly coupled the client entrypoint to an SSR
  implementation.

Decisions and tradeoffs:

- Removed the SSR renderer import and `render` option from the browser
  entrypoint while preserving the existing client-side `createApp` mount.
- Removed the unused direct `@vue/server-renderer` dependency. Vue may retain
  it transitively, but goadmin no longer declares or imports it as a browser
  runtime dependency.
- Added a source-level client-bootstrap regression test to the existing
  `test:manifest` gate so the browser entry cannot silently regain an SSR
  renderer dependency or lose its explicit mount and rejection handler.
- Attached an explicit rejection handler to the asynchronous Inertia bootstrap
  so any future pre-mount failure is visible in the browser console instead of
  degrading to an unexplained empty `#app` element.
- The generated module URL is part of goadmin's public development integration
  contract, while edge ownership stays with the host. The `site` consumer adds
  `/.admin-extensions/` to its admin Vite router and owns the corresponding
  production-contract assertion.
- The immutable `v0.3.0-alpha.0` tag remains unchanged. The correction is a new
  prerelease candidate, `v0.3.0-alpha.1`.

## 2026-07-13 Published-consumer source scan correction

Observed behavior:

- A host `platform:published-check` populated goadmin's repository-local
  `.go-cache/gomodcache` and then ran the goadmin test suite.
- Nine repository source-policy walkers recursively inspected that cache. The
  downloaded published copy of goadmin contains compatibility fixtures by
  design, so the scanners falsely reported its imports as violations in the
  current checkout.

Decisions and tradeoffs:

- All repository source-policy walkers now prune cache, VCS, dependency, and
  temporary trees by directory name before reading Go files.
- Kept real repository source directories in scope and added a regression test
  for the exclusion boundary. This does not weaken the supported-import policy;
  it stops applying that policy to generated and third-party trees.
- The immutable `v0.3.0-alpha.1` tag remains unchanged. The scanner correction
  is the new prerelease candidate, `v0.3.0-alpha.2`.

## 2026-07-15 Published gouploads checksum follow-up

Observed behavior:

- The merged `v0.4.0-alpha.1` candidate already required
  `github.com/assurrussa/gouploads v0.10.0-alpha.1`, but that prerequisite did
  not exist while the feature PR was being validated through a local workspace.
- After the prerequisite tag was published, `make publish-readiness` correctly
  failed because `go.sum` still contained the previous `gouploads v0.8.2`
  checksums.

Decision:

- Refresh only the module checksums from the published prerequisite before
  tagging goadmin. No runtime or public-contract change is included in this
  release follow-up.
- The real release gate also exposed cognitive complexity in the merged
  `bootstrap.initServer`. Extracted extension collection, upload-transport
  validation, and route registration into focused helpers without changing
  registration order or middleware boundaries; added focused validation tests
  instead of weakening the repository lint policy.

## 2026-07-15 Extension Tailwind content boundary

Observed behavior:

- Vue pages materialized under `.admin-extensions` rendered with common utility
  classes but lost extension-only utilities. The shared CMS media dialog
  therefore lacked its full-screen overlay, centering, width, and z-index even
  though its component markup was correct.

Decision:

- Generate Tailwind v4 `@source` directives from the resolved manifest source
  roots and import that generated file from the canonical stylesheet. Scanning
  the symlinked `.admin-extensions` tree through `tailwind.config.js` was not a
  reliable v4 boundary and could leave extension-only utilities absent.
- Keep extension styling host-owned without copying extension sources or
  replacing reusable components with host-specific markup. Direct source roots
  also preserve dev-mode Tailwind watching.
- Extend the materialization regression test to cover the generated source
  directives. A real production Vite build and the active site Vite endpoint
  confirmed `z-[100]`, `max-w-5xl`, and `bg-black/55` are generated.

## CMS admin follow-up defects (2026-07-16)

- Explicit TUS transport prefixes now win over the generic `/files` default.
  This keeps CMS uploads on `/admin/api/cms/v1/uploads/tus`, where pending CMS
  metadata is expected, and leaves `/files/tus` as the default only when no
  endpoint was supplied.
- Added native `color-scheme` and semantic form-control text/placeholder/
  disabled colors at the shared admin shell boundary so extension-owned raw
  inputs remain readable in dark mode.
- Kept host operations separate from CMS pages and documented their
  relationship in the UI. Added role scope labels without changing permission
  semantics: CMS roles are CMS-only, role permissions are additive, and Super
  Admin remains the merged-catalog role.
- The authenticated live review found that the programmatically opened
  rich-text and image upload inputs had no stable form identity. The
  `v0.4.0-alpha.5` candidate adds hydration-safe Vue `useId()` values, stable
  names, accessible labels, and a source regression test without changing the
  upload contract.
- The `v0.4.0-alpha.6` release changes no goadmin behavior; it advances the
  exact auth dependency to published `goauth v0.1.6` so clean consumers receive
  the corrected built-in content-admin scope description.

## 2026-07-18 Static first-admin bootstrap token

Decisions and tradeoffs:

- The stable `goadmin/host` facade accepts an opaque first-admin setup value;
  the raw host secret is validated and hashed at construction time and is not
  retained by goadmin.
- The static token opens the registration link only while no administrator
  exists. The existing expiring one-time setup-link flow remains supported.
- Static-token consumption takes the same PostgreSQL transaction advisory lock
  as generated tokens. The lock remains held while the handler creates the
  administrator, closing the cross-node double-registration race.
- The existing mock generator cannot currently resolve the embedded
  `ProfileProvisioner` interface in the auth handler. The additive
  `StaticConfigured` mock method was synchronized manually; no generator or
  public interface workaround was introduced.

## 2026-07-20 Profile avatar deletion

- Restored the goadmin-owned `DELETE /auth/profile/avatar` JSON endpoint used by
  the embedded profile uploader. The missing route previously fell through to
  the Inertia redirect handler and produced a repeated `302 /auth/profile`
  loop that Axios surfaced only as `Network Error`.
- Deletion is queued through the existing gouploads service with an
  `admin_preview_detach` after-job carrying the current session ID. The file
  record and all immutable preset objects are removed by the standard delete
  flow, then the administrator projection and active session are detached.
- The endpoint is idempotent when the current session has no preview and keeps
  the change inside goadmin internals; the stable host facade is unchanged.

## 2026-07-31 Development gate efficiency

- Preserved the existing preparation, verification, resource, consumer, and
  release target names.
- Made formatting verification explicit and replaced three Go package
  traversals in `make check` with one race+coverage pass.
- Retained the five-run race stress loop and HTML coverage generation as
  opt-in diagnostics rather than charging every local verification.
- Moved registry-backed `npm audit` out of normal `make check`; it remains
  mandatory in both publish and release readiness. The 2026-07-31 audit found
  current high-severity advisories in the existing lockfile, which requires a
  separate reviewed dependency update rather than a silent workflow refactor.

## 2026-08-30 Outbox v0.12 administrative compatibility

- Updated the runtime Outbox and PostgreSQL backend to `v0.12.0`; job handlers,
  the stable host facade, and the standard runtime repository wiring are
  unchanged.
- Removed obsolete worker reservation and creation methods from the internal
  administrative adapters. Exact counts and explicit operator deletion remain
  goadmin-owned SQL operations, so the admin UI does not emulate lease-aware
  worker acknowledgement.
- Added the same idempotent, forward-only schema migration to the core and
  monolithic packs. Existing jobs default to schema v1 and an empty lease token;
  capability/deduplication indexes and the idempotency registry are created when
  absent.
- Refreshed only the transitive `nanoid` resolutions in the admin resource
  lockfile, clearing the high-severity advisory enforced by the release audit.

## 2026-08-30 v0.5 canonical auth release

- Merged the current administrative maintenance line into the v0.5 auth
  architecture while keeping `host.AuthAdapter`, canonical RBAC, realm-bound
  sessions, first-admin setup, and explicit auth reset as the supported model.
- Aligned the release with `goauth v0.2.1`, `gonotify v0.3.11`, and Outbox
  core/PostgreSQL `v0.12.0`; the supported package manifest is unchanged.
- Promoted the fully verified v0.5 line directly from the existing alpha train
  to stable `v0.5.0`; earlier prerelease and v0.3/v0.4 tags stay immutable.

## 2026-08-30 v0.5.1 first-admin transaction ordering

- A real host smoke exposed a PostgreSQL self-block during first-admin setup:
  the outer pgx transaction inserted `administrations`, then canonical RBAC
  opened its own `database/sql` transaction and waited for `auth_subjects FOR
  UPDATE` behind the membership foreign-key lock held by the outer request.
- Keep the cross-node advisory lock and supported facade unchanged. Provision
  the verified canonical account, ensure and assign the Super Admin role, and
  only then insert the host membership. No goauth operation runs after that
  membership insert inside the outer transaction.
- Added an order-sensitive handler regression test. The release must also pass
  a real local first-admin registration/login smoke before host publication.

## 2026-09-27 public-admin review follow-up

Review source: https://chatgpt.com/s/t_6ab90d943c208191a1740ae1f409bc61
The list contains verified defects, release checks, and architecture proposals;
the numbers are review references, not proof that every item is a vulnerability.

- The immediate security and correctness batch separates upload action guards,
  bounds streaming uploads, keeps uploaded active content as attachments,
  protects `/uploads` with admin auth, `uploads.read`, file ownership and a live
  path lookup, removes `/tmp` serving, validates reset
  confirmation and redirects, and fixes literal roles routing and fake admin
  export. Redis browser sessions use a private namespace and do not close the
  host-owned client. Deleted admin memberships no longer disable the shared
  canonical subject. DLQ retry requires one transactional delete before it
  enqueues, and queue grids redact job payloads.
- Generated first-admin tokens acquire the PostgreSQL advisory lock in a
  separate statement before reading setup state. Admin projection writes use
  the observed version to reject stale whole-JSON updates. Preview assignment
  rejects foreign, deleted, and active-content files. Local upload metadata,
  replacement deletion, and after-jobs share one database transaction; a
  replacement must have the same manager and object binding. A failed reader
  upload transaction removes its new local file. The default local file repo
  filters admin lists in SQL by manager before pagination; custom host repos
  without an ownership query use page scans and should add a path/manager
  lookup for large installations.
- Preview attach/detach jobs now fence the observed admin version and expected
  preview ID, including late detach after a replacement. A local file delete
  enqueues its after-job in the same database transaction. Two concurrent
  uploads starting from the same preview state are still first-commit-wins:
  if A attaches before B, B is discarded even when B was the later upload.
  This remains an open correctness issue, not a last-action guarantee.
  `gouploads` creates after-jobs before file persistence, so reserving an
  intent in the upload strategy could also discard successful A when B fails.
  A fix needs an intent generated atomically with file/outbox persistence,
  plus invalidation by manual preview selection and deletion; custom host
  uploaders need the same contract. Redis session preview writes still have no
  distributed compare-and-set and can temporarily disagree with the database
  until a subsequent session refresh.
- Release gates now include integration-tagged PostgreSQL/Redis tests,
  negative secret-handling tests, `govulncheck`, and npm advisory lookup. The
  regular local check remains separate from network-dependent release gates.
- The default administrator list now loads canonical role names for the whole
  page in one query after its count and page queries. A custom admin repository
  without the optional batch method still uses per-row role reads. The default
  local file repository scopes pagination in SQL; custom file repositories
  still need an ownership-aware list contract to avoid a full fallback scan.
  A failed role lookup now fails the administrator list instead of displaying
  an incorrect empty role summary.
  Negative HTTP tests cover revoked ownership, soft deletion, missing sessions,
  and GET/HEAD/Range file responses. Existing WebSocket connections are not
  reauthorized after upgrade by the current transport dependency.
- A new append-only PostgreSQL action journal records admin soft-delete and
  queue delete/retry in the same pgx transaction as each mutation. Failure to
  write the event aborts those actions; events contain IDs and action names,
  never job payloads. This is partial coverage: goauth RBAC and canonical
  account mutations have separate `database/sql` transactions and cannot be
  included atomically by the current goadmin API.
- Two cross-component contracts remain unresolved. goauth PostgreSQL writes
  use independent `database/sql` transactions while goadmin uses pgx; ordering
  avoids a deadlock but cannot make first-admin/create/update atomic. Fiber
  saves whole browser sessions without a distributed compare-and-set, so
  concurrent refresh and preview writers can overwrite one another. These
  require coordinated goauth/session-storage changes and real concurrent
  PostgreSQL/Redis acceptance before claiming multi-node correctness.
- Disk writes are not atomic with the database transaction. Replacement file
  cleanup and recovery after a failed physical unlink still require a durable
  cleanup protocol. The current `host.Install` keeps uploads, outbox, event
  stream, and notifier mandatory; an optional core-only installer would be a
  separate host contract and must not be implied by optional UI features.
- Further public-readiness work remains: complete durable audit coverage for
  goauth-backed sensitive actions, WebSocket revocation/rate-limit negative
  tests, custom-repository list/query performance, and process-lifecycle
  acceptance.
  The local source/integration gates do not establish clean published-module
  resolution, multi-node safety, or production deployment readiness.

Verification for this follow-up: final `make check` passed with tidy/format,
vet, lint, one Go race+coverage pass, the local external-consumer probe, UI
manifest tests, 13 Vitest tests, ESLint, Prettier, Vue type check, and the
production build. Final `make integration-check` passed against temporary
PostgreSQL and Redis after fixing the new audit migration's repeat-apply
behavior. Its PostgreSQL tests include concurrent membership provisioning,
preview CAS, batched admin roles, and transactional audit rollback. The
earlier restricted-shell npm attempt had a registry DNS failure; the final
gate ran with network access. `make resources-audit` passed at the
high-severity threshold with moderate advisories still present; `govulncheck`
found no called-symbol vulnerabilities. No public tag, clean
published-consumer probe, or production rollout was performed.

## Auth session candidate (2026-09-28)

- Preserve opaque browser credentials; canonical auth and memberships remain authoritative.
- Add an encrypted owner/version journal behind supported host assembly, Redis and PostgreSQL.
- Native NotificationSender is exposed through AuthAdapterConfig; no supported internal imports.
- Production host cookies are host-only; readable CSRF proof never contains the opaque secret.
- Canonical migration is additive; frontend/backend cut over together and users log in again.
- Targeted race, real Redis/PostgreSQL CAS and real admin lifecycle are recorded in the candidate evidence; publication and deployment are separate.

## 2026-09-29 Opaque admin session candidate

- Preserved the random opaque browser credential and isolated admin realm.
  Access/refresh secrets live in an encrypted Redis Lua or PostgreSQL CAS
  journal, with owner/version fencing and bounded TTL. Stale Fiber snapshots
  cannot overwrite canonical credentials; an unknown owner requires new login.
- Each request checks canonical session, subject, current membership and
  permissions. CSRF binds a purpose-separated digest of the opaque credential;
  exact Origin precedes Referer, and duplicate/conflicting inputs are denied.
- Supported `host.AuthAdapterConfig` accepts managed notification sender/worker
  configuration. Additive migration and rollback/re-login/key retention guidance
  are in `docs/browser-auth-sessions.md`; prior migrations were not rewritten.
- Final `make check` PASS with a temporary candidate goauth modfile: fmt/vet,
  lint 0, race/coverage, local clean consumer and all resource gates/build.
  Real PostgreSQL/Redis integration PASS: concurrent independent owners, stale
  save/version fencing, encrypted state/TTL, opaque rotation and immediate
  permission/membership/logout-all rejection. Independent source/delta review
  has no open finding in this scope.
- Source is uncommitted and unpublished above base `4152e0a`; canonical
  dependency pins are unchanged. No published-consumer or old-binary rollback
  acceptance is inferred from the local candidate. Broader security fault
  matrix remains explicit in the root candidate evidence file.


## Local original uploads integration (2026-09-29)

- Local testing directly replaces sibling goauth, gonotify and gouploads; starter also replaces goadmin. These replacements are temporary and are not publication evidence.
- `host.NewLocalUploads` delegates to gouploads `NewOriginalRuntime`. It returns jobs for host registration; construction starts no workers. Starter registers these jobs before `Install` registers preview jobs, then supervises its existing outbox worker.
- Runtime storage uses `media/v1` and local delivery at `ADMIN_URL/uploads`, with no bucket prefix. Tests use fresh data; there is no legacy file migration.
- File delivery and preview attachment require recorded final main artifacts. Queued, processing, failed, staging, deleted and legacy records fail closed. Both original and media finalizers clear uploader state and persist main relative paths; URL strings are not used as the finalization marker.
- `host.NewUploadEventPublisher` adapts upload UUIDs to the admin stream and preserves original JSON. Admin after-process publishing and WebSocket processors use the same adapter boundary.
- Narrow facade, static guard, UUID/event and preview-job tests and starter tests pass. The added PostgreSQL async-lifecycle test passed against an isolated fresh PostgreSQL after repairing canonical local key preservation in gouploads. The disposable test database and container were removed. Final repository gates are owned by the coordinating task.


## Starter managed auth notification worker (2026-09-29)

The PostgreSQL goauth Runtime rejects custom `Runtime.EventSink` wiring. Starter now supplies its SMTP transport through `host.AuthAdapterConfig.NotificationSender`; it receives already decrypted `NotificationDelivery` values and retains the existing password-reset, reset-success and email-challenge message rendering. Goauth owns encrypted durable enqueueing and retry, so SMTP failures no longer propagate to already committed initiating auth operations. At-least-once SMTP delivery can duplicate messages after uncertain transport acceptance.

Starter runs `auth.Runtime().RunNotifications` alongside the admin server and uploads outbox. Any unexpected loop exit triggers server cancellation and outbox drain; shutdown cancels and joins the notification loop before closing auth/database clients. Context cancellation closes a blocked SMTP connection promptly. Narrow checks passed: starter `go test -race ./...`, and root `go test ./host ./internal/auth` (`internal/auth` has no test files). Regression tests cover notification/server/outbox failure supervision, cancellation joins, rendered SMTP content, invalid notification rejection and blocked SMTP cancellation. Full repository gates and Docker/Mailpit acceptance belong to the coordinating task and were not rerun here.

## Dependency independence follow-up (2026-09-29)

Accepted scope: remove goshared/goredis from goadmin, tests and starter; adopt
cleaned gofiber/gowebsocket via explicit candidate replacements; preserve UUID
wire/storage formats, Redis Ring mapping/TTL and host client ownership. Browser
sessions may require login again; account/database reset is not permitted.
Site's current integration is accepted as the baseline, with affected consumer
checks after this change. Publication and visibility changes are deferred.
The initial tree was clean. Redis implementation is delegated with exclusive
ownership of its infrastructure, connection config and session-storage tests.

Implemented: admin-owned UUID/environment/pointer/delay helpers, direct go-redis
Ring, explicit Fiber/event UUID adapters and a source import guard covering
tests and generated files. Root and starter module graphs no longer contain
goshared or goredis. UUID SQL/JSON representation, address-based shard identity,
database selection, TTL and host client ownership remain covered by tests.
Incompatible gob browser sessions are deleted individually and become anonymous;
valid sessions and Redis failures retain their existing behavior.

The anonymous consumer starts with empty caches and no credentials; local mode
allows only goadmin and its five explicit sibling candidates, while published
mode rejects every replacement. Starter has separate source and published
Docker builds. Source mode snapshots current tracked/non-ignored sibling files
without copying developer caches or Git metadata.

Integration checks also exposed stale PostgreSQL auth test fixtures and an
incomplete explicit development/test Reset. Fixtures now use managed notification
wiring; Reset removes browser auth state before Migrate recreates it. Tests
verify host/file data survives that explicit reset. Normal Migrate remains
additive; no existing application database was reset.

Verified on this candidate:

- `make check`: formatting, vet, lint, race/coverage, local consumer and complete
  resource tests/type-check/build passed.
- `make integration-check`: passed with isolated PostgreSQL 17 and Redis 7.
- `make externalconsumer-anonymous-local`: passed with fresh caches and no
  credentials; declared graph checks exclude both removed modules.
- `make import-policy-site`: passed. Affected site packages tested with a
  temporary modfile reveal a remaining host adaptation: its
  `backend/internal/infrastructure/services/fiber/middlewares/deps.go`
  `MustUserID` and `GetUserID` must explicitly convert the new gofiber UserID
  to the host-owned type. Auth tests passed, but dependent admin/app packages
  cannot compile until that conversion is made. Site files were not changed.
- `govulncheck` v1.7.0 found no reachable or imported-package vulnerabilities;
  seven advisories remain in required modules outside the imported code.
- Fresh Docker starter: first-admin registration, browser login/RBAC, managed
  SMTP delivery to Mailpit, TUS create/patch/complete and background original
  finalization passed. Session and byte-identical original survived an admin
  container restart. This is local acceptance, not production deployment.
- Independent review found no open issue in identity/Redis/session, graph
  isolation, source snapshots or explicit reset changes.

Checked sibling base revisions: goauth `01b2a11`, gofiber `2527f84`, gonotify
`dc86f70`, gouploads `4737b15`, gowebsocket `b55c50e`. Source checks include current
working changes; these revisions alone do not identify a release artifact.
Compatible public tags, removal of candidate replacements and the published
consumer/starter checks remain release work. Nothing was published or deployed.

## Admin-owned HTTP runtime (2026-09-29)

Starting from clean `5595e79`, remove assurrussa/gofiber while retaining Fiber v3.
Ownership: local HTTP server/middleware/error implementation; internal CSRF proof
signer; local test helpers. Preserve admin request origin/cookie ambiguity checks,
opaque-session digest binding, JWT/UUID wire representation and server shutdown.
The supported package list stays unchanged. New host aliases expose Server and
CSRF Request/Token/Claims without importing internals. Generic wrapper CSRF
middleware is removed: the installed admin bootstrap owns cookie and Origin
policy. Remove its unused IsProd/CookieNameCSRFToken/CookieNameRefreshToken/
ExcludePaths fields from host.CSRFConfig; callers configure actual admin cookies
through admin config and SessionStore. This is a source API migration, not a
schema migration. Standalone source/probe contexts shrink to four siblings.
Checks planned: signer compatibility and bootstrap security tests, server lifecycle
race tests, host/starter consumer tests, make check and anonymous fresh consumer.

Implemented and independently reviewed: unused JWT/OpenAPI proxies removed;
server errors, request ID/logging, Options and shutdown now owned locally.
Shutdown.Close is idempotent; Run synchronizes listener readiness with cancellation
and drains active requests after listener completion. Targeted lifecycle race
checks pass. Prefork delegates to Fiber and retains its existing subprocess
lifecycle limitation; TLS/prefork end-to-end acceptance was not performed.

Signer compatibility, bootstrap CSRF security, host/probe and starter tests pass.
Fresh anonymous consumer passes with four sibling candidates and no wrapper
module. govulncheck v1.7.0 finds no reachable/imported-package vulnerabilities;
three required-module advisories remain outside imported code. Final source gate
and rebuilt starter smoke results follow below.

Site source is outside this change: its API CSRF service can remain independent,
but admin injection must construct host.NewCSRFService instead of passing an
assurrussa/gofiber CSRF service. Externally named server types must likewise use
host.Server. No schema/data migration or tag publication is part of this change.

Final validation: `make check` PASS (tidy/fmt/vet/lint, race+coverage,
local consumer and all resource gates/build); starter module `go test ./...`
PASS. Final Docker source build uses only four sibling contexts. Registration,
login/RBAC, Mailpit notification, TUS 201/204/202 and background finalization
passed on disposable data. Admin process stops with exit code 0; after restart,
the session works and downloaded original has identical SHA-256. Disposable
containers/volumes are removed after validation. Full database integration gate
was not rerun for this HTTP-only change; no migrations were edited.
No tag, commit, publication or deployment was performed.

## PR 10 review fixes (2026-09-30)

Scope: review head `b583813` against `4152e0a`, fix current GitHub comments,
and independently inspect browser auth/session/CSRF/HTTP lifecycle. The initial
working tree was clean. Preserve public host packages and dependency pins.

- Reproduced duplicate cookies blocking all public auth GETs with HTTP 400.
  Recovery now drops ambiguous credentials before session lookup and expires
  legacy Domain/Path variants while retaining a new anonymous cookie. Protected
  requests, login mutations and Authorization are still rejected. Cookie-jar
  regression covers host-only/domain cookies, narrow paths, custom names,
  public pages and anonymous protected mutations.
- `public/dist` was ignored and absent from tracked module sources. Track the
  production build so clean consumers embed the auth error client. A host asset
  test verifies the embedded entry handles the versioned auth error contract;
  the resource gate also checks CSS/favicon and generated manifests.
- Independent source review of the original head found no additional confirmed
  P1/P2 in browserstate, refresh, CSRF or HTTP lifecycle; its seven focused Go
  packages passed. This is bounded source/local evidence, not deployment proof.

Final verification passed: targeted Go packages; focused lint with zero issues;
`make check` (tidy/fmt/vet/lint, one race+coverage pass, local consumer and complete
UI tests/type-check/build); `git diff --check`. UI gates ran 28 Node policy/manifest
tests and 16 Vitest tests. The final source delta also passed independent review
and its four-package Go check. Local consumer validation uses the four declared
sibling candidates; it does not prove published dependency readiness. A fresh
export containing only staged files also passed the embedded-auth-client host
test without rebuilding assets (only its temporary sibling paths were mapped).
Live
PostgreSQL/Redis integration, real-browser acceptance and release gates were not
rerun for these cookie/asset changes. No tag, release or deployment was made.

## Modular core and explicit modules (2026-09-30)

Active scope: Go 1.27, one GoAdmin module/version, `host.New(Config,
Dependencies, modules...)` and unified Runtime lifecycle. Core includes auth,
CSRF, canonical RBAC/membership, firstadmin, profile, shell and extension SDK.
Access/jobs/uploads/queues/notifications/realtime/authmail are explicit modules;
existing users/operations feature constructors mount through FeatureModule.
PostgreSQL browser and auth state are the default; Redis and SMTP are optional.
The old all-dependencies Install contract is removed after site and tsop adopt
New. Declarative generic CRUD remains TODO; the typed command helper is in scope.

Construction is inert. Runtime supervises owned workers, cancels/drains/joins
on exit, and leaves borrowed infrastructure under host ownership. Firstadmin,
admin provisioning, profile/projection/preview binding and action audit share
GoAuth's PostgreSQL transaction; rollback and unknown commit outcomes remain
explicit. Preview binding locks/checks observed ownership and updates only the
binding columns. Database migrations are additive; no host data is reset.
GoAuth's explicit mail-disabled policy rejects unavailable recovery/email commands
before side effects; enabled delivery retains encrypted claims and retries.
Tsop forwards the original sealed native event with stable transport identity.

Review corrections: reject disabled borrowed Auth with authmail and reject
borrowed-worker mode without borrowed Auth. Preserve previews and guard absent
loaders when uploads is disabled. Inertia's session bridge follows the response
cookie after session rotation, avoiding Fiber 3.5.0's stale request-local ID
when a firstadmin success redirect persists flash data. Existing admin email is
readonly without authmail; initial provisioning still accepts its required email.

Additional integration corrections: explicit development/test Reset removes the
new browser-session table. Existing-account bootstrap/provisioning/seeding admits
and verifies credentials before the outer transaction, then revalidates an opaque
runtime-bound proof under the canonical subject row lock. Fresh creation remains
inside the shared transaction. Invitation projection uses the exact public reset
selector returned by the initiating command, without timestamps or latest-row
heuristics; failed association rolls back enqueueing and audit together.

Live browser acceptance also found lazy profile CSS resolving at `/css` instead
of the embedded mount. Vite now emits relative asset references (`base: ./`).
Fixed-name embedded entrypoints ignore `If-Modified-Since` and omit the unreliable
zero `Last-Modified`, preventing an old compiled client from surviving a rebuild
through a false 304. Profile mutations now accept the optional family name and
username shown by the form and already allowed by canonical auth.
The proof deadline is checked again after waiting for the canonical subject lock.

Validation completed:

- GoAdmin `make check`: formatting, vet, lint, Go race/coverage, local clean
  consumer, 28 Node contract tests, 35 Vitest tests, Vue type checking and the
  production asset build. `make integration-check` passed against disposable
  PostgreSQL/Redis; the final optional-profile regression additionally passed
  `go test -race -tags integration ./host -run
  '^TestAssemblyMinimalPostgresLoginProfileAndSessionRestart$' -count=1`.
- GoAuth `make check` and `make integration` passed. After tightening proof
  expiry, targeted PostgreSQL race tests passed, including a real subject-row
  lock wait across the deadline and atomic reset-receipt association.
- Site `task go:verify` and the OpenSpec checks (20/20) passed; the adopted
  change is archived. Tsop `make check`, lint, owned-worker race tests and live
  PostgreSQL invitation-projection tests passed. Both consumers rebuilt their
  admin assets and passed the matching bundle/template contract tests.
- Browser acceptance used the minimal starter with PostgreSQL and no modules:
  firstadmin registration, authorized home/profile, profile mutation with an
  empty family name, session persistence across server restarts and settings
  without email-change controls, then logout and a successful login. Optional
  modules were covered by source,
  contract and integration tests, rather than a full browser matrix.
- Independent security/data/lifecycle review closed the borrowed-auth/mail
  ownership, invitation correlation, proof-expiry and embedded-cache findings.
  Final `git diff --check` passed across the four changed repositories.

Published dependency readiness, deployment and release publication are outside
this implementation. Checkout-local GoAuth and other sibling replacements are
candidate validation, not release evidence. The generic CRUD layer remains the
agreed TODO; user changes to tsop's system load fixture were preserved.

## Modular runtime review corrections (2026-09-30)

Active goal: fix membership-policy composition, module route ownership and the
transaction bridge; adopt published gouploads v0.10.0 and add an anonymous
pre-tag consumer against published dependencies. Preserve the current modular
architecture, data and tags. GoAuth remains a local candidate by explicit user
instruction: its published v0.4.1 lacks the shared transaction/delivery API.
The GoAuth replacement is retained; publication and hosted CI are outside this
change. Full local, integration and release-security checks are the acceptance
evidence; public dependency acceptance may remain blocked independently.

Implemented: upstream membership policy composes with mandatory admin
membership, and custom realms without upstream policy fail closed. Built-in
modules own literal namespaces; explicit route claims reject parameter/catch-all
intersections and implicit HEAD collisions. The transaction bridge exposes only
RowsAffected, which both pgx and database/sql preserve. Root GoUploads requires
v0.10.0 without a replacement; the starter pin matches while its explicitly
selected source-candidate mode retains sibling contexts.

The public-deps-local consumer replaces only GoAdmin, discards dependency path
and version overrides, and resolves with fresh HOME/module/build caches,
GOAUTH=off, the public proxy/checksum database and direct VCS disabled. It is
mandatory in publish-readiness. Anonymous candidate mode and ordinary local
consumer mode remain separate; normal checks reuse shared Go caches.

Validation passed:

- Targeted host/auth/transaction/consumer regression tests, production-file
  gopls diagnostics, and independent security/compatibility review with a
  follow-up check of the final lint/security delta.
  Gopls could not load metadata for the newly added consumer test; executed Go
  tests and compiler/linter verified it.
- `make check`: tidy/format/vet, zero lint issues, one race/coverage pass, local
  consumer using published GoUploads, 28 Node contract tests, 38 Vitest tests,
  ESLint/Prettier, Vue type checking and production assets build. Existing menu
  test literals were replaced with constants to unblock two lint findings.
- `make integration-check`: all integration-tagged packages against local test
  PostgreSQL/Redis, including shared-transaction rollback, first-admin/profile,
  browser state and upload binding. Tests use disposable databases/schemas.
- `make release-security-check GOVULNCHECK=<temporary-wrapper>`: negative
  security tests, govulncheck v1.7.0 and npm high-severity audit. No reachable Go
  vulnerabilities; three required-module advisories remain outside imported
  affected packages. Axios 1.20.0 and brace-expansion 5.0.12 close the two high
  npm findings within existing semver ranges. The lockfile and embedded bundle
  are updated; 38 moderate npm findings remain.
- Starter `go mod tidy -diff` and `go test ./...` passed after synchronizing
  its dependency metadata; final root/host/auth/transaction/consumer/menu tests
  also passed after documentation and example updates.
- `git diff --check` and edited-doc scans for machine-local paths passed.

Public readiness remains blocked: the executed
`make externalconsumer-public-deps-local` receives HTTP 404 from the public Go
proxy for goauth v0.4.0, gonotify v0.4.0 and gouploads v0.10.0. Availability in the
configured developer registry is not anonymous-public availability. GoAuth
v0.4.1 also lacks the needed shared transaction/optional-delivery API, so its
replacement stays by accepted requirement. No hosted CI, commit, tag, release,
visibility change or deployment was created.


## Static route ownership and explicit consumer modes (2026-10-01)

Active goal: complete built-in ownership for `/uploads`, `/public` and `/test`,
and remove implicit sibling selection from release/ordinary consumer checks.
Preserve GoAuth's explicit root replacement until its compatible release is
ready. Public dependency publication/visibility remains a separate blocker.
This supersedes the previous command contract in which `make check` included
the candidate consumer and local path flags defaulted to sibling directories.

Scope: reserve core public/test namespaces in every environment and both file
API/delivery namespaces for the uploads module. Keep the conservative matcher.
Separate source/UI checks, explicitly selected development consumers and
published dependency consumers; no version overrides may repair the published
graph. No explicit opt-in for hosted CI was received; local gates are used,
and no hosted pipeline is created under ci-cd-cost-guard.

Evidence so far: six new route regressions failed on HEAD 3165df8 because they
reached missing-PostgreSQL validation instead of a route conflict. After the
ownership change, targeted preflight/static-namespace tests and diagnostics
passed; names such as `/publicity`, `/testing` and `/uploads-extra` remain valid.
Final verification of this working tree passed:

- `make check`: tidy/format/vet, zero lint issues, one Go race+coverage pass,
  28 Node contract tests, 38 Vitest tests, ESLint/Prettier, Vue type checking
  and the production build. No generated asset changes resulted.
- `make integration-check`: all integration-tagged tests passed on local test
  PostgreSQL/Redis using disposable databases/schemas.
- `make release-security-check GOVULNCHECK=<temporary-wrapper>`: negative
  security tests, govulncheck v1.7.0 and high-severity npm audit passed. No
  reachable Go vulnerabilities; three required-module advisories are outside
  imported affected packages, and 38 moderate npm advisories remain.
- `make externalconsumer-candidates GOAUTH_LOCAL_PATH=../goauth GONOTIFY_LOCAL_PATH=../gonotify`
  passed. Script/Make tests cover absent and explicit candidates, paths with
  spaces, ignored dependency/version overrides in ordinary/release modes,
  anonymous environment isolation and readiness target selection.
- Independent route/consumer review found one documentation regression: the
  neighbouring site's `task platform:published-check` still requires its own
  GOAUTH_VERSION. The original argument was restored only for that command.
  Other source changes had no substantial findings.
- Focused tests, production-file diagnostics, `git diff --check` and scans
  of edited docs for machine-local paths passed. The CLI test metadata remained
  unavailable to gopls; compiler/tests/lint covered it. Shellcheck is unavailable.

Published dependency readiness is still blocked, deliberately and observably:
`make externalconsumer-local` now uses declared versions and fails compilation
on published GoAuth's missing `postgres.SQLExecutor`; it no longer borrows the
sibling implicitly. `make externalconsumer-public-deps-local` fails with public
proxy HTTP 404 for goauth v0.4.0, gonotify v0.4.0 and gouploads v0.10.0. Root
go.mod and its GoAuth/GoNotify replacements are unchanged. No dependency
publication, visibility change, commit, tag, release or deployment was made.

## Local dependency contract integration (2026-10-01)

Goal: verify GoAdmin with the user's current GoAuth, GoUploads, GoNotify and
NotifyHub candidates, correcting GoAdmin integration without publishing tags.
GoAuth and GoNotify replacements remain explicit; release readiness is separate.
Source snapshots: GoAuth `e902518`, GoUploads `f43d2d3` (v0.10.0), GoNotify
`3dca7c8`, NotifyHub `d518fda`. GoNotify advanced from `4cedf81` during the
initial inspection; final consumer/race integration includes working changes
to its typed-nil validation, options and expiration semantics. Final source
fingerprints (SHA-256 prefixes of Go files/module metadata): GoAuth
`4ea4c45931212e38`, GoNotify `b710b9b2325a4bef`, GoUploads
`1608963c944f8304`, NotifyHub `6738bc6935f64ccb`. GoAuth also had concurrent
documentation/public-manifest edits. These working candidates are not tags.

GoAuth transaction/proof, membership/RBAC and auth worker integration and
GoUploads storage/HTTP ownership matched the current contracts in an independent
read-only review. GoNotify removed its legacy manager; GoAdmin now borrows its
`transport.Transport`. The typed NotifyHub factory validates startup config.
Starter notifications require explicit gateway URL/key; authmail stays on its
own sender contract because downstream queues must not persist plaintext auth
codes/tokens.

Admin notification errors previously disappeared after logging. Jobs now reuse
GoNotify's dispositions and keep a stable dispatch identity across retries.
Email sender/content and recipients are staged in the payload; gateway keys
separate recipients/channels. An additive, duplicated canonical/monolith
migration installs inbox deduplication without modifying historical SQL or
resetting read state. Legacy dispatch identity comes from the stable executing
outbox job ID; direct execution without either identity fails before storage.
Legacy external-delivery payloads without an email sender fail permanently.
Outbox core and
PostgreSQL backend pins move together to v0.15.0 for no-attempt deferral.

Validation passed:

- `make check`: tidy, formatting, vet, zero lint issues, one complete Go
  race/coverage pass, 28 resource contract tests, 38 UI tests, type check and
  verified embedded UI build.
- `make integration-check` against disposable databases on the existing local
  PostgreSQL/Redis services. After the review fix, the affected inbox and
  notification packages also passed `go test -race -tags=integration ...`.
  This included the real outbox worker's legacy identity, one inbox row/read
  state on replay, and actual isolated NotifyHub dry_run acceptance, duplicate
  receipts and conflicting-content rejection.
- `make externalconsumer-candidates GOAUTH_LOCAL_PATH=../goauth GONOTIFY_LOCAL_PATH=../gonotify GOUPLOADS_LOCAL_PATH=../gouploads`
  against current local candidates; final `make tidy-check` also passed.
- `make release-security-check`: no reachable Go vulnerabilities; npm audit
  retained 38 moderate advisories with none at high/critical severity.
- Starter `GOWORK=off go test ./...`, `git diff --check`, identical SQL packs
  and edited-doc scans for local machine paths.

Independent review found the legacy empty-ID retry gap; the worker JobID fallback
and real queue regression closed it. Re-review found no remaining substantial
issues. The source gate also required replacing Outbox's deprecated DefaultJob
alias and spelling out GoUploads' fallback file-type cases, preserving policy.
Gopls retained stale v0.12 metadata for the new core DefaultJob alias; actual
compiler, vet, lint, race and consumer checks verified the v0.15 declaration.

The isolated gateway was stopped after checks. No publication, commit, tag,
hosted CI, deployment or sibling-source changes were made by this task. Published
consumer readiness was not claimed or tested while compatible tags are pending.


## 2026-10-02 users capability and export corrections

User email changes now check the authmail capability before writes and join the
existing GoAuth command transaction. User projection reads/updates use the same
`admintx` executor as canonical profile and email enqueue operations. The users
editor mirrors the admin editor's mail-disabled readonly field. This does not
introduce a new transaction coordinator or extend the public SDK.

Export always uses the existing 10,000-row bound, independent of page size,
retains query filters/search/sort, and reports truncation explicitly. The client
uses a same-origin CSV transfer, rejects non-CSV/auth-error responses, deduplicates
repeated clicks, and aborts on unmount. The users repository now applies its
advertised search and sort aliases consistently to list/export queries. Full
URL-state fidelity is supplied by the separately reviewed DataGrid URL fixes.

Focused evidence includes failing-before/passing-after HTTP tests, canonical
in-memory transaction rollback tests, a managed SQL-executor boundary test,
CSV row/cap/filter/quoting tests, and client capability/download/lifecycle tests.
A PostgreSQL rollback regression is included behind the integration build tag;
compilation is not execution and live database/browser acceptance remains
separate. No CSV formula policy or selection policy was changed.

## Published dependency alignment (2026-10-03)

The root and starter now select the completed public dependency releases:
GoAuth v0.5.1, GoNotify v0.6.0, GoInertia v0.11.0, GoUploads v0.10.1,
GoWebSocket v0.2.1, GoCache v0.2.2, and Outbox core/PostgreSQL backend v0.16.0.
GoDI v0.9.3 and GoLogger v0.1.0 remain unchanged. The public root module has no
replacements; the starter retains its explicit source-mode overrides.

GoInertia's protocol v2 default matches the embedded v2 client. No protocol
opt-in, host API, schema or generated asset change accompanies these pins.
GoNotify's validation still rejects remote plaintext HTTP before any request;
the host test follows the released error's uppercase `HTTP` spelling.

Validate the natural public dependency graph independently of the starter's
sibling overrides. Release readiness includes the complete PostgreSQL/Redis
integration suite, security and frontend advisory gates, and an anonymous
consumer with no dependency replacements. The first GoAdmin tag containing
these pins must remain distinct from the immutable v0.7.0 baseline.

The final candidate pins published GoUploads v0.11.0 (verified release commit
02fced8a67f5b07942764d7635aa08b06db3c5a7) without a root replacement. Built-in
strategy switches explicitly retain their existing policy for FileTypeAudio.
Canonical regeneration refreshes only the source/command comments in existing
mock files; their generated behavior is unchanged.

Cloud verification passed on the actual GoUploads v0.11.0 pin: canonical
preparation, `make check` (full Go race/coverage plus every resource gate and
production build), security-negative tests, `govulncheck`, high-severity npm
audit, and the clean local consumer. There are no reachable Go vulnerabilities;
three module-only advisories remain outside imported vulnerable packages. The
37 moderate npm records are the two already-reviewed advisories documented in
`docs/dependency-advisory-review.md`; no force upgrade or advisory suppression
was applied. PostgreSQL/Redis integration, isolated public-dependency consumer
and the eventual published GoAdmin tag are separate required release gates.

## Public upload migration runner correction (v0.9.1)

Real host TUS QA exposed an omitted upstream schema dependency: the public
GoAdmin facade installed core files but never mounted canonical GoUploads
lifecycle migrations, causing `upload_finalizations` lookup failure at
completion. Earlier reader-ingress integration did not exercise the durable
finalization key path. This patch appends the pinned canonical filesystem,
excluding only the base files migration, under an independent ledger. It does
not copy SQL into a host or change the GoUploads pin/API.

Regressions use the public facade and an empty app-migration fixture rather
than manually creating upload tables. Coverage includes fresh, repeat and
previous-GoAdmin migrations, auth-reset preservation, transactional conflict
rollback/retry, and real native TUS audio completion with finalizer execution.
Published release readiness still requires live PostgreSQL/Redis, clean Codex
review and the exact published-tag anonymous consumer gate.

## DataGrid initial response reuse and request lifetime (2026-10-07)

GET DataGrid responses now carry optional `meta.requestQuery`, copied from the
request that produced their rows. The empty string is a known unfiltered request;
absence means unknown provenance (manual/legacy responses and POST body loads).
Effective server defaults, validation fallbacks and page caps remain in the
existing pagination/sorting/filter metadata. Matching the query, including its
absence/presence and duplicates, avoids a second load without assuming that an
arbitrary `initialData` object applies to the current URL. Key order and equivalent
URL encoding do not force reloads. Legacy/mismatched nonempty URL intent still
loads once, preserving missing server-default parameters.

The composable accepts an initialData ref/getter as well as a plain response. It
initializes rows synchronously for Vue server rendering/hydration, starts network
work only on the client, and hydrates replaced server props under preserveState.
The current admin entrypoint is client-rendered from GoInertia's HTML data; this
change does not add a Node SSR server or replace the entrypoint.

Built-in users/admins/roles/permissions grids opt into `navigationMode="inertia"`:
Inertia owns history remount/prop restoration, so they do not start a competing
native popstate fetch. Generic/network-only grids retain `browser` navigation,
which loads Back/Forward URL intent once. Redirected refresh/delete/restore props
are authoritative; successful-visit callbacks no longer refetch the same grid.
Selection retains its existing page-load reset behavior. Export cancellation,
authorization, row actions, filters, sorting, pagination, rich-text rendering and
the public 100-row GET limit remain unchanged.

Each grid fetch has an AbortController. New requests, pending query edits,
endpoint changes, replaced server props and unmount invalidate the sequence and
abort old browser transport. An obsolete response is discarded before status/JSON
work; the post-decode guard remains for bodies already decoding or transports
that ignore abort. Intentional AbortError is quiet across browser realms. This
does not claim cancellation of PostgreSQL work.

Verification and bounded production before/after evidence are recorded in the
DataGrid integration acceptance report; no synthetic dev heap is used as the
production baseline. Independent review belongs to the coordinating task.

Bounded production check on the same 1,000-user synthetic fixture (100-row
public page, Chrome 154, fresh context per sample, one warmup plus five samples):
initial loads and filtered CSR/refresh dropped from two row GETs to one;
initial decoded page/data bodies fell from 296,862 to 185,427 bytes. Median
navigation-to-rows plus two frames was 1,264.4 ms before and 893.2 ms after
(with local outliers); full-page post-GC heap was 14.805 MiB and 14.030 MiB.
Separate API fetch/JSON medians were 12.6 ms and 14.1 ms, so this does not claim
a server-latency gain. Cached Back needed no row request; normalized Forward
needed one because its URL no longer matched cached response provenance.
Real supersession/unmount and delayed success/500/abort checks stayed quiet,
and delete/restore each used one redirected row GET. GET `limit=1000` still
falls back to 20; 1,000 rendered host rows were not forced past the public cap.

Validation passed tidy, scoped format, vet, 73-linter policy, repository
race/coverage tests, client manifest checks, all 510 frontend tests, ESLint,
Prettier, Vue type check and production asset build. Format excludes only the
pre-existing intentionally invalid generic-method audit fixture; no fixture
source or production limit was changed.

Independent review exposed an asynchronous Inertia history gap: between native
`popstate` and decrypted/resolved restored props, old requests or debounce timers
were still current and could rewrite the destination URL. A synchronous
invalidation-only listener now aborts/cancels those operations and pauses URL
synchronization until authoritative props arrive or the grid unmounts. Endpoint
changes preserve that pause; null-state hash-only events do not suspend the grid.
Four deterministic delayed Back/Forward regressions (in-flight request and pending
debounce, same and different path) failed before the fix and pass after it, with
no obsolete JSON parsing, destination URL changes, or duplicate data requests.
Production-host evidence above is CSR through `createApp`; SSR evidence covers
component server rendering and Vue hydration only.

The final history follow-up passed 39 affected lifecycle/URL/cancellation and
component-SSR tests, scoped lint/format, Vue type check and production asset
build. Earlier unchanged backend and bounded production-host results were
reused; no extra host/browser benchmark was run.

The final review also exercised new input during the suspended interval. New
search/sort/page requests and debounce scheduling now return while navigation
is suspended, and URL synchronization explicitly checks the reactive suspension
state. Authoritative props end the boundary. Three real-control interaction
regressions failed before the guard and pass after it; all 42 affected tests
pass, including interaction resuming after restored props.

## Typed host page resolver boundary

The generated extension registry retains each Vue SFC's inferred props. The
heterogeneous resolver accepts Vue `Component` plus the optional persistent
layout contract, rather than bare `DefineComponent` (whose default props reject
SFCs with required props). The only assertion lives at the Inertia 2 resolver
boundary: its declaration requires bare `DefineComponent`, while its runtime
passes the component unchanged to Vue with server-provided page props. No
wrapper, prop conversion, host type suppression, or dependency change is needed.

`npm run test:host-types`, also included in `npm run type-check`, materializes a
minimal host using the normal generator and checks the complete resource build
graph. It then requires compiler errors for incorrect/missing required host
props and a non-component loader payload. These are compile-time client checks;
they do not validate server-provided page props at runtime.


## 2026-10-10: coherent DSN, realtime, adoption and history candidate

Compose the reviewed DSN startup correction, canonical-session realtime logout,
upload/outbox adoption tests and history-response policy on d703e51. Original
source packets touch disjoint paths; realtime and history share bootstrap
behavior, so final acceptance belongs to the combined tree.
Use released GoUploads v0.13.0 and Outbox root/PostgreSQL v0.17.0. Uploads differs
from its tested candidate only in mock header comments; PostgreSQL differs
only in module metadata; Outbox root is the exact tested commit. Natural
GoAuth v0.6.0 and GoInertia v0.11.0 remain; diagnostic SSO replacements are not
product dependency pins.

Retain earlier results on their original source/graph. One make check verifies
the coherent batch; do not stack separate full race/coverage on its successful
aggregate. Resolver, affected integrations and browser acceptance need exact
final-tree evidence. Source preparation and static review alone do not prove
merge, release, deployment, or cross-project SSO readiness.

## 2026-10-16: focused profile and settings improvements

The profile overview shows supported identity, role and creation metadata, with
one Edit action and a Settings link. It no longer claims an active status or a
profile change history from the administration row's timestamps. Avatar controls
remain conditional on uploads; email controls remain conditional on authmail.
Omitted capability maps retain the existing host compatibility behavior.

| Flow | Success | Validation or failure | Ownership and cleanup |
| --- | --- | --- | --- |
| Self-profile save | Redirect to the edit GET and remount from its canonical projection | Preserve entered values, including intentionally empty optional fields | GoAuth owns basic profile fields; no administration write is added |
| Administrator edit | Keep the existing update flow | Restore only fields present in old input | Email stays canonical and readonly; the existing backend rejects changed email |
| Email request | Show the pending destination and expiry | Keep the request available | Clear the current password and its Inertia defaults after either outcome |
| Email confirmation | Remove the confirmation form when no challenge remains | Clear the submitted code; expiry offers a new request | Clear code defaults too; never show confirmation without a pending challenge |
| Password change | End sessions and return to login | Clear all password fields | Clear Inertia defaults as well as visible fields after either outcome |

Settings use separate native forms for email requests, email confirmation and
password changes. Inertia updates form defaults after success, so resetting only
visible fields is insufficient: successful completion must also clear secret
defaults. Processing guards prevent duplicate submissions. Password/email
operations keep canonical current-password verification for local and linked SSO
accounts; the server continues to decide MFA availability. MFA management and its
ephemeral enrollment/recovery-code lifecycle are unchanged.

Regressions cover profile POST/redirect/GET, required-name validation, explicit
empty optional values, readonly administrator email, pending/absent/expired email
changes, success/failure cleanup, capability maps and linked account compatibility.
Disposable browser fixtures exercised the actual Vue/Inertia pages at 1440px and
390px in light/dark themes, including keyboard submission. HTTP mutations in the
browser fixture were synthetic; handler/service tests verify backend behavior.
This change does not merge, release, deploy, or enable hosted CI.

## Optional shared SSO adapter (candidate, 2026-10-21)

Explicit selection only: `features/sso`. No gossoclient changes and no automatic
installation into hosts. Preserve local canonical membership and identity links.
SEO Center is the first consumer; other sites remain unchanged until separately
validated. Core login only renders the SSO button when the feature sets its prop.

Moved browser runtime/authority/link/recovery and navigation-intent logic into
one optional package. Link forms now use the native Inertia renderer; submissions
carry native CSRF and do not silently repeat after uncertain outcomes. Same-origin
callback continuation remains automatic. Removed a repeated entry click with a
CSRF-bound POST; the entry history is replaced with a normal login URL so Back
should not restart authorization. Browser confirmation of that behavior is pending.

Evidence and remaining gates are listed in docs/sso-adapter.md. This is not yet
released or production-verified. The application still owns local admission and
its existing ENV mapping; do not expose secrets through props or diagnostics.

## Admin visual refresh — 2026-10-22

Completion pass after `13df47c` is complete for the agreed local visual scope:
dashboard/access/profile/notifications/queue pages, tabs, editor/cropper, the
standalone error template, empty/loading/error/long-value states and system-theme
behavior without a saved choice. The earlier pass covered only its listed
screens; this pass supplies the previously missing evidence. The selected
design, density and host overrides are retained. No publication or consumer
integration is included.

Agreed direction: make the default light and dark themes quieter and more
consistent, using neutral light surfaces, graphite dark surfaces and a restrained
blue accent. Preserve navigation, workflows and current information density;
allow local improvements to grouping, heading hierarchy and action bars.
Existing host theme overrides and density presets remain supported.

The user selected concept 2's tonal surfaces with concept 3's dot-and-text
statuses. The [combined visual target](screenshots/design-refresh/selected-light-dark.png)
was generated and shown before implementation. The earlier selection-pending
state is superseded. Preserve badge counts and role/category labels separately
from state indicators. Validate real tables, forms, auth and overlay states,
then run targeted resource checks and one final `make check`.

Baseline captured from the real users page, DataGrid and AdminLayout at
1440 × 1024 with synthetic `example.invalid` identities and optional capabilities
disabled. Both themes render without browser warnings/errors or document
horizontal overflow. This is visual-fixture evidence, not authenticated-host or
backend acceptance.

Implemented the shared default palette, system typography, flat controls/cards,
tonal DataGrid filters, quieter action bars and internal dot-and-text statuses.
Auth, profile, queue, rich-text, dialog/sheet and standalone error surfaces use
the same direction. Existing host geometry/radius/shadow variables, explicit
classes, presets and theme persistence remain supported. Counts and role/category
labels retain badges. Embedded production assets were rebuilt from source.

Visual QA corrected faint/round row checkboxes, then compared both themes again.
Independent review found and prompted fixes for hardcoded white text on dark
primary actions and loss of host `--color-error` overrides. The compiled-CSS
regression check and actual browser override checks pass. No new dependencies,
public SDK surfaces, backend behavior or consumer deployment are included.

During the first pass, `make check` passed tidy/format/vet/lint and the full Go
race/coverage pass, then stopped on an assertion of old exact HSL values. Replaced that assertion with
12 dark text/surface contrast checks while retaining semantic assertions.
`make resources` subsequently passed all 102 Node contract tests, 676 UI tests,
ESLint, formatting, Vue/host type checks, production build and template-asset
verification. The already-passed unchanged Go checks were reused.

Seventeen browser checks passed, including filtering/selection, form typing,
readonly/disabled/error states, host overrides, dialog/mobile-menu keyboard
focus, theme/locale persistence and responsive layouts (1440/834/390px).
The first pass's final fresh preview had no console warnings/errors in either
theme.
See [design QA](../design-qa.md) and the [current visual gallery](presentation-demo.md).
Synthetic visual checks do not establish authenticated-host/backend acceptance;
the error template's initial source-only review is superseded by the completion
captures below. No publication or deployment was performed.

The completion fixture uses actual page components and response shapes, serves
five real grid data routes, renders the standalone error template through Go's
`html/template`, and reuses the canonical theme initializer without forcing a
saved light preference. Historical-source rendering from `654d3f3` supplies
matching before/after dashboard/form/login/dialog comparisons. Fixture data,
theme controls and scenario switches remain outside the production bundle.

Confirmed acceptance findings were corrected: ImageCropper now uses existing
dialog primitives for focus containment, Escape/return and processing guards;
queue tabs match route boundaries and identify one current item; notification
headers/dividers and role cards follow the flat neutral surfaces. Raw JSON input
has an accessible label/invalid state. No public API or dependency was added.

The completion gate `make check` exited 0: full Go race/coverage plus
tidy/format/vet/lint, 102 Node contract tests, 691 UI tests across 60 files,
ESLint/Prettier, Vue/host types, production build and three template assets.
New tests cover cropper focus/processing, all three queue pages with query/hash
URLs, and canonical system/manual theme behavior.

Browser evidence now includes 96 layout captures (12 remaining screens × two
themes × desktop/mobile × Russian/English), 20 table-state captures, 18 actual
error-template captures, real tabs/JSON/crop interactions and 12 additional
assertions. Both system modes/change events are unit-tested; the browser checks
unset/current-system behavior and manual priority without changing OS settings.
A clean post-build preview rendered 14 routes in both themes with no document
overflow or captured console warnings/errors. Final source/artifact review found
no substantive issue; every manifest/relative JS asset resolves. Gallery and QA
contain full/focused comparisons, finding history and explicit scope limits.

Review artifacts, in their displayed selection order:

- Baseline: [light](screenshots/design-refresh/users-before-light.png) and
  [dark](screenshots/design-refresh/users-before-dark.png).
- [Concept 1](screenshots/design-refresh/concept-1-light-dark.png): fine dividers
  and flat surfaces.
- [Concept 2](screenshots/design-refresh/concept-2-light-dark.png): subtle tonal
  layers.
- [Concept 3](screenshots/design-refresh/concept-3-light-dark.png): typography,
  navigation marker and understated dot/text statuses.

Each concept is one generated image showing light on the left and dark on the
right. These are built-in Image Gen visual proposals grounded in the browser
captures, not implemented screens or pixel-exact specifications. Retain source
content and component behaviour when implementing the selected direction.

## Foreground navigation after browser auth recovery (2026-10-24)

The shared Inertia shell may continue one failed foreground GET after successful
opt-in recovery. It retains only a same-origin URL and a request cancellation
signal, not a rejected body, visit options or callbacks. Async/prefetch/partial
requests and auth endpoints do not qualify. Query strings are preserved; custom
request parameters/bodies and redirects do not qualify. The continuation is a
fresh ordinary GET, so authorization is checked again. No mutation is replayed.
A continued GET cannot earn another recovery attempt until a successful page
lifecycle. Successful continuation has no "Save again" notice. Noncontinued GET
recovery gets a neutral navigation notice; mutations still require manual retry.

New navigation, history navigation, pagehide, dismissal, cancelled/interrupted
visits and teardown abort pending recovery. Late recovery results cannot navigate.
Failed recovery keeps explicit login, including revoked/expired/denied sessions.
No server auth deadlines, idle/session policy or provider settings are changed.
Deadline-aware proactive maintenance is a separate pending contract assessment;
a blind periodic heartbeat is deliberately not introduced by this change.

### Deferred deadline-aware maintenance design

A fixed heartbeat calling the current recovery endpoint is unsafe: `session.SavePassive`
refreshes storage idle TTL even without extending cookie/absolute lifetime;
`CompleteExternalAdminRecovery` uses that write. `GetAdminAuth` also saves the
projection. PostgreSQL's no-touch session read returns payload but not the stored
expiry; its normal write resets expiry. Maintenance needs equivalent behavior in
both PostgreSQL and Redis before enabling a timer.

A bounded follow-on package should add a no-touch deadline snapshot (read via
store/journal, not `GetAdminAuth`) and an expiry-preserving, ownership/version-fenced
recovery write. Scheduling metadata can expose server time, the earliest proof/native
absolute deadline and the SDK renewal window, never tokens/session IDs. SDK renewal
lead currently derives from freshness / 10 (30 seconds with the SSO five-minute
freshness), so arbitrary 40–80 second polling can miss the renewal window.
The browser should clamp scheduling to server hints, stop while idle/hidden, and
serialize/cancel maintenance with foreground recovery. A visible tab is not itself
proof of activity; preservation of server idle expiry remains mandatory.

Timing hints are not an authorization grant. Beginning recovery does not alone prove
canonical token or current permission validity. Renewal must retain all canonical,
SDK, membership and link fences. `SDK.Check` does not contact the issuer and must
not be described as immediate central revocation detection. Tests must cover no idle
extension, hard expiry, revoke, stale CAS, concurrent tabs, clock skew, hidden tabs,
background throttling and unavailable authorization. This package is a proposal,
not implemented or enabled by the foreground-navigation patch.

## Session maintenance (2026-10-28)

This accepted implementation supersedes the earlier scheduling proposal above.
Accepted scope: GoAdmin core and built-in browser transports, local password and
SSO sessions. No consumer changes, SDK expansion, publication or deployment.
An executing open tab maintains storage idle leases, never immutable login
limits. Hard expiry and unknown refresh consumption require explicit login;
the mounted draft survives until the user chooses navigation.

Implementation: core `/auth/session/maintain`, optional external renewal
capability, owner before provider renewal, conditional stale-reader cleanup,
typed browser coordinator and supported `@admin-core/http` facade. Legacy
recovery remains compatible. Commands already sent are never replayed.

Transition contract: ready -> maintenance owner -> committed ready; followers
reread or retry without clearing cookies. Transient dependency failure retains
authority; terminal denial ends the affected lineage. Uncertain native refresh
retains its fence. Logout supersedes pending renewal; old replies cannot restore
authority. New cookies require a confirming request before readiness.

Implemented and validated: owner-before-SDK renewal and version/owner cleanup,
shared local/SSO maintenance, negotiated CSRF repair, typed browser coordinator,
public request facade, transport/epoch fences and rebuilt embedded assets.
Fallback document navigation has a ten-second watchdog and explicit controls
when automatic return stalls; it never repeats a business command. Navigation
cancels pending shared-client continuations.
A changed epoch blocks this document until explicit navigation; retained drafts
cannot silently submit under another login. Old clients retain legacy CSRF errors.

Validation passed:
- `make check GO_FILES="$(git ls-files -c -o --exclude-standard -- '*.go' | tr '\n' ' ')"`;
  explicit source inventory excludes ignored historical starter smoke copies.
- Final `make resources`: 72 Vitest files, 845 tests, manifest/type/lint checks
  and embedded asset verification. No dependency pins changed.
- `go test -tags=integration ./... -skip '^TestAdmissionRealBrowser$' -count=1`
  with disposable PostgreSQL/Redis. Includes real pinned SDK/test OIDC coverage.
- `go test -race ./bootstrap ./features/sso ./services/adminservice -count=1`
  with explicit browser configuration. The opt-in maintenance browser test passed
  real cookies, several native refreshes, more than two accelerated idle TTLs,
  retained draft, zero document reloads and exactly one command execution.
- `make externalconsumer-local`, gopls diagnostics and `git diff --check`.
- Independent final security/concurrency review: no remaining P1/P2 findings.

Not run: the pre-existing full admission browser harness requiring an explicit
trusted TLS fixture; a full-day SSO/browser soak at ordinary TTLs; production
acceptance. Consumer adoption, publication and deployment remain out of scope.

### Review fixes and PR (2026-10-28)

Current goal: close all three subsequent review findings, commit the complete
session-maintenance change on `tasks/admin-session-maintenance` and open a PR.
The prior no-publication boundary is superseded only for the branch and PR;
release tags and deployment remain outside this task.

Required fixes: anchor the first check to the login that rendered the page;
retain background maintenance after navigation cancels pending commands; reject
old Inertia page responses before they can replace the mounted document.
An advertised v1 capability without a page epoch fails closed. An absent
capability keeps legacy behavior. Mutations are never automatically replayed.

The branch was fast-forwarded to current master (`6336783`) before final checks;
the unrelated Raw JSON editor fixes are inherited from master. Backend page and
maintenance epochs now share one derivation, and the page uses its authenticated
projection as the anchor. Targeted native session/CSRF tests pass, including
same-admin independent-login epoch separation. The three findings are fixed and
`make check` passes on the integrated branch (872 UI tests plus Go race/coverage,
lint and embedded assets). A follow-up review confirmed that terminal 401/403
and hard expiry must also refuse late successful Inertia pages. The final guard
retains stale-response fencing for sign-in/logout and exempts only current
explicit transitions from terminal-state refusal.

Final validation: `make resources` passed all 879 tests in 73 files, types, lint,
manifest checks and rebuilt embedded assets. The opt-in Chromium maintenance test
passed under Go race detection with real cookies, multiple native refreshes,
preserved draft and exactly one command. The clean local consumer probe passed.
Independent review of the final fixes found no remaining actionable findings.
The full SSO/browser soak, production acceptance and release publication remain
outside this validation. Changes are ready for the authorized commit and PR.

### PR 72 document-command identity fence (2026-10-28)

Cached readiness is not a request identity proof: another
window can replace both native and CSRF cookies during the thirty-second fresh
window. Negotiated protected requests now send `X-Goadmin-Session-Epoch`, pinned
to the login that rendered this document, independently of the cookie jar and
maintenance metadata. Core authenticated middleware compares that value with
the validated canonical login before continuing to CSRF, RBAC or business code.
A v1 request with a missing, malformed, duplicate or mismatched epoch (or an
invalid/duplicate negotiation marker) receives no-store HTTP 409 JSON with
`X-Goadmin-Auth-Error: 1` and `code: session_changed`; there is no redirect or
business-command replay. Both reads and mutations are fenced. The mounted draft
remains intact and this document becomes terminal until explicit navigation.

Clients without the maintenance request marker intentionally retain their legacy
auth/CSRF behavior; this fence does not replace either check. Public auth routes
and explicit login/logout/recovery transitions remain outside the old document's
command fence. Same-session renewal preserves the canonical login epoch.
`AdminFetchNotSentError` identifies only readiness/fence rejection before the
original fetch invocation; a transport failure is not evidence of non-execution.

### Negotiated read refusal and effective Axios URLs (2026-10-28)

A protected GET/HEAD can lose native authority during cached readiness. Its
version-1 request now receives the tagged non-page authentication refusal,
including anonymous/missing-cookie and opted-in external-recovery cases, rather
than a login redirect or recovery document that could replace an unsaved editor.
Membership denial is `403 access_denied`; native expiry/revocation or missing
credentials are `401 reauthentication_required`. Normal legacy document requests,
public authentication routes and explicit identity transitions retain their
existing navigation behavior. No business request or mutation is replayed.

Axios transition, logout and response-fence classification now use its effective
`getUri` URL, including Axios's baseURL combination semantics. A custom
`/api/auth/login` reached by `baseURL: /api` plus `url: /auth/login` is a protected
request, not the root login transition; terminal readiness cannot bypass the
fence through that spelling. Absolute root identity URLs retain their explicit
transition behavior. No publication or deployment is part of these fixes.

### Terminal external-recovery refusal (2026-10-31)

The independent recovery document now distinguishes the versioned same-origin
`403 reauthentication_required` response from a temporary recovery failure.
Terminal refusal explains that the current session cannot be recovered and
promotes the existing trusted sign-in link; it does not offer another recovery
attempt or automatically start a new login. HTTP 503, network failures and
unrecognized response contracts retain an explicit bounded retry. Successful
recovery and its two-safe-GET CSRF continuation are unchanged. No business
request is retained or replayed, and no authentication check is relaxed.

SSO recovery failures emit one structured warning with a source-owned stage,
HTTP status and public response code. Request context attributes, raw errors,
URLs, headers, cookies, proofs, session references and user identifiers are not
copied into this event. Stages distinguish intent, native snapshot, provider
verification, proof construction, native completion and CSRF operations without
exposing the underlying credentials. The failure response remains unchanged;
stage diagnostics do not prove the cause of a previously observed refusal.

Validation: focused document/coordinator and real-DOM Node suites pass (37
tests). Server diagnostic tests assert response classification and exact log
fields, including exclusion of synthetic request credentials and context
identity. Read-only review found no blocking issues; the optional missing
sign-in-link case now has explicit guidance and coverage.

All `make check` component gates pass: module tidiness, formatting, Go vet,
Go lint (v2.15.0), full Go race/coverage, clean npm installation, 137 manifest
tests, 950 unit tests, ESLint, Prettier, the core and positive/negative typed-host
resource graphs, and production assets/CSS-layer verification. These were not
one uninterrupted passing invocation: resource-limited child-process failures
were retained as failed evidence, then the affected resource stages passed
after reclaiming unused disposable fixtures/cache and increasing the Node heap.
The final redaction test additionally preserves the log buffer while decoding
it so the raw-output privacy assertion remains effective. No publication,
release, deployment or production-session reproduction is included.

## PR #85 GoAuth v0.17.0 preparation (2026-11-06)

The requested dependency upgrade is prepared on a separate local branch based
on PR head d64e6df196807b0b02d33c0715b3cd534835af5b. Root and starter select
published GoAuth v0.17.0 and the compatible compress v1.20.2 fix. The public
migration facade continues to delegate canonical storage to GoAuth; no upstream
migration bytes or production data were changed. The existing integration test
now asserts schema 16 and its five step-up columns. OIDC step-up remains opt-in.

The previous-head review independently passed 1,208 UI tests, types, lint,
formatting, five focused Go packages and generated client/asset consistency.
Its security scan found called GO-2026-6865 in compress v1.20.0; those older
passes alone do not verify the new dependency graph.

The authorized Mac QA verified all 1,594 source hashes of the input working-tree
archive (SHA256 16a3a73147e9e6ff1488670eaa0990a9d9f16859208319afdf49378f0ee102de).
Root/starter tidy changed only their go.sum files; those exact sums were imported
back into the preparation branch. Full root race/coverage, starter race, vet,
lint, module verification and the shared-cache local consumer passed. Isolated
PostgreSQL 17.11 fresh/reset migrations and real-SDK SSO return integration
passed with race detection and no skipped tests. The new scan reports zero
called/imported vulnerabilities and three required-module advisories not called.
These are fresh/reset migration checks, not a populated schema-14→16 upgrade
preservation test. UI resources were not rerun for the dependency-only delta.

Independent review found no actionable code/security issue; it caught stale
README release-install wording, corrected separately as a documentation-only
change. The complete publish-readiness aggregate, populated upgrade acceptance,
anonymous public-dependency consumer and final-version release gates remain
pending. The release documentation records schema 14→15→16 rollout and rollback
constraints. No new GoAdmin release version has been selected, published or
deployed.

## Products journal and local MCP pilot

The Products review and MCP pilot are separate changes. The journal reads its
page and total in one PostgreSQL snapshot. An action filter finds archived
unpublish events beyond the first page. The pilot reuses that query and the
existing detail projection through a reader bound at resource assembly time.

A native operator approves a five-minute device code on the CSRF-protected
admin page. One process can exchange each approved device secret once. The
15-minute grant is scoped to that operator's journal and original browser
session. Revocation and exchange are serialized in memory. Searches omit
the reason; only detail reads return it. The single-instance starter is the
acceptance target for this pilot. See the starter guide for setup and checks.


## Read-only MCP and role editing release candidate

The release starts from PR #98. The acceptance hosts are the Products journal and the exercise DataGrid in site. The host expressly registers each resource. Operator consent lasts at most 15 minutes and belongs to the approving login. AuthHub browser renewals within that same login preserve consent; the next local logout or revoke denies further reads. Provider-only logout is observed at the existing proof deadline, at most five minutes after issue. Store grants in one server process.

A stale role form must show the entered and saved values, including permissions, before an operator can reapply a change. The revision covers both role fields and the permission set. Candidate checks, independent review and the published consumer gate are tracked separately from the baseline checks on PR #98.

## Starter pilot for proposed product withdrawals

A native operator pairs a client to propose withdrawals of their own published products. A proposal captures the product revision and normalized reason. Only the browser that approved the connection can confirm an individual proposal. Closing a connection prevents its pending requests from being executed. A newly authorized connection for the same operator can read their historical receipts.

The request UUID belongs to the operator. An identical retry returns the existing request, a different product or reason conflicts, and a stale revision requires a fresh proposal. Confirmation moves the product to draft and records the reason, event number and successful receipt in one transaction. After an indeterminate commit, the caller looks up the original UUID. The starter owns these semantics and storage.

## Confirmed actions candidate

The candidate moves the pilot into `features/mcp` for the starter withdrawal
and Sportsite exercise publication. A native login pairs one action for up to
15 minutes. Proposing saves a snapshot without changing the record. Only the
original login may confirm that snapshot. A decline, stale record, expired
grant, logout or successful role preview closes the proposal. A different
login cannot assume it. After a restart an authorized operator can pair
again and read a completed receipt. Reusing the same operator-scoped UUID
returns the original result or a conflict if the action or arguments differ.

Commit the transition, audit, host outbox entries and receipt in one
PostgreSQL transaction. Terminal requests retain an identity and outcome.
Temporary exercise text and media leave the review store when the request
closes. The deploy contract is one active process, with Redis or PostgreSQL
canonical native sessions. Roll back the starter with proposal writes
disabled. Before the single library tag, verify both hosts behind trusted
local HTTPS proxies with a browser and the standard stdio client. Verify both
published consumers after the tag. The owner runs the Sportsite production
release and verifies its Dokploy ingress before enabling exercise publication.

The review found three timing and retention cases. The action now records
success before its original database deadline or rolls back its host writes.
The core expiry worker clears unattended reviews even with action routes off.
Delegated Fiber session inspection observes absolute expiry without deleting
a row held by its own transaction. PostgreSQL integration tests cover each
case, including recovery of the original event after a lost commit reply.
The previous Products ledger remains available for rollback with writes off.

The review follow-up exercises a second external host in the generated Go
module. Its native operator approves archiving a document identified by text.
The integration gate compares the transaction IDs on the document and its
receipt, then reads the original archive reference on replay. Changed receipt
schemas can be registered by version. A client reports an unknown outcome if
the receipt lacks a required field. Sportsite loads long draft content for the
original browser login at the reviewed revision, keeping it out of the ledger
and the stdio response.

Local acceptance for this change uses both PostgreSQL and Redis native
sessions on each host. The single GoAdmin tag follows the required PR review.

The confirmation deadline includes the Fiber absolute cutoff and the storage
lease on PostgreSQL or Redis. For Redis the server reads the value and TTL
together and anchors the remaining time to the PostgreSQL decision clock.
The browser response keeps the host result in its own object so an existing
result field named `receiptLink` can coexist with the navigation link.

## Returning to the MCP client after pairing

The consent page tells the operator to repeat the request in the same MCP
client after approving read access or connecting a confirmed action. A
revocation shows the closure message.

The PostgreSQL integration test `TestReadOnlyResourcesKeepIndependentGrantsUntilBrowserLogout`
mounts two resources with different permissions in one host. Revoking one
connection keeps the other usable. Native logout ends reads through both.
`TestConfirmedActionNativeLogoutRevokesGrant` covers the action middleware
around the native logout handler, including a failed database cleanup after
logout. In that case the response reports the failure while the session
cookie is cleared and the grant has been revoked.
