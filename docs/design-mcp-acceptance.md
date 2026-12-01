# Design and multi-resource MCP acceptance

This record covers the Ocean and topbar presentations, persisted branding, and an
operator connecting one local stdio client to four resources in the GoAdmin
starter. The comparison baseline is v0.33.0 (`cba6955`). Candidate checks,
acceptance on the real Dokploy route, and consumption of a published tag each
use their own build identity. The original design and stdio work was prepared
for `v0.34.0`. The release target is the combined `v0.35.0` candidate. The
hosted Remote MCP client checks use an isolated synthetic probe.
[Original specification](https://github.com/assurrussa/goadmin/blob/d3a8e64c6138149ad8ba9491b05025ff680f4f1b/docs/goadmin-design-mcp-plan-spec.md)

## Review the visual evidence

The [v0.35.0 screenshot gallery](screenshots/v0.35.0/) shows the merged
catalog, shift permissions, Remote OAuth consent and issued access in Ocean
and Topbar. The galleries below record the original design and stdio checks.

Compare the same filename in each pair of galleries. The synthetic product,
English locale, reduced motion and viewports match. Each pack shows the
Products list, detail, edit, unpublish dialog and branding settings at
1440×1000 (light), 768×900 (dark) and 390×844 (dark).

| Presentation | Before | After |
| --- | --- | --- |
| Ocean | [Default baseline](screenshots/design-mcp/before/default/) | [Default candidate](screenshots/design-mcp/after/default/) |
| Topbar | [Topbar baseline](screenshots/design-mcp/before/topbar/) | [Topbar candidate](screenshots/design-mcp/after/topbar/) |

The separate MCP gallery follows the operator through the catalog, consent,
review, result and recovery. The status screen and database assertions below
give the outcome of a decision whose response was lost. [Operator screens](screenshots/design-mcp/mcp/)

## Design requirements

| ID | What the operator or host should observe | Where to verify |
| --- | --- | --- |
| D-01 | Find one published product, open its detail, edit it and open the unpublish dialog. The list has room for data and the short form has a bounded reading width. | [Reference workflow][reference], galleries above |
| D-02 | Link text and hover, the canvas color and its optional gradient have independent CSS roles. Selection, status and keyboard focus retain their own paint. Sticky cells stay opaque as the table scrolls. | [CSS contract][theme], [computed paint][contrast] |
| D-03 | In light and dark mode independently, set a link color and choose inherited, solid or gradient canvas. Changing one mode preserves the other mode and the primary accent. | [Editor tests][branding-ui], [token tests][canvas-ui] |
| D-04 | Clearing branding reveals the project's defaults. A host can explicitly lock a final CSS role. Preview follows the same cascade, including host rules that depend on viewport or mode. | [Host customization][theme], [Chromium paint and host overrides][contrast] |
| D-05 | A legacy PUT that omits the new fields preserves them. A current full reset clears them. Invalid values and stale versions leave the stored document unchanged. The additive migration gives existing rows inherited defaults. | [Request validation][canvas-go], [PostgreSQL tests][brand-db], [migration][migration], [two-binary rollback][rollback] |
| D-06 | Preview preserves incomplete input. Apply saves both modes with the current document version. On conflict the operator can keep or replace a whole background group. A recovered legacy draft inherits the server's untouched values. | [Editor tests][branding-ui], [draft recovery][recovery], [real starter branding][appearance] |
| D-07 | Links and buttons keep their navigation and activation semantics. Disabled and loading controls resist repeated activation. Opening and closing an action by keyboard traps and returns focus. | [Button interaction tests][buttons], [dialog tests][dialog], [component catalog][demo], [keyboard cycles][pages] |
| D-08 | Requests, Users, Roles and profile use shared page actions, form width, field feedback and spacing. Existing Inertia submission, validation, dirty guards and list return paths still drive edits. | [Real companion pages][pages], [record form tests][forms], [starter CRUD exercises][crud] |
| D-09 | A manifest selects the admin and auth shells at build time. A project can change its palette or shell while GoAdmin continues to own navigation, upload and notification lifecycles. | [Topbar pack][topbar], [CSS-only pack][brand-pack], [shell selection tests][packs] |
| D-10 | Compare overflow, keyboard focus, touch targets, density and measured contrast. The real appearance suite varies RU/EN, light/dark and all three densities. The companion-page captures use a narrower sample. Record route asset bytes, interaction timings, listener counts and background requests. | [Viewport and density matrix][geometry], [paint][contrast], [reference timings][reference], [dialog cycles][pages] |

## MCP requirements

| ID | Contract | Where to verify |
| --- | --- | --- |
| M-01 | One stdio process serves the explicitly selected tools. Each call still requires the target resource's own grant and current server permission. | [Starter walkthrough][starter], [gateway isolation tests][bootstrap] |
| M-02 | Version 1 JSON selects one origin and 1–32 unique paths. The CLI rejects duplicate or unknown keys, trailing input, invalid paths and mixed file/legacy flags. Legacy arguments and their environment defaults remain supported. | [CLI tests][cli], [external Go API probe][public-stdio] |
| M-03 | Startup validates every description under one 10-second deadline with at most four outstanding requests. A bad description or name collision fails startup. After startup, losing one resource leaves the other tools' names, routes and grants intact. | [Bootstrap cancellation and routing tests][bootstrap] |
| M-04 | The read module, confirmed module and read-only adapter register checked declarations in an optional catalog. The adapter names its actual CRUD owner. Freezing the catalog fixes its membership. | [Registration tests][catalog], [adapter contract][adapter] |
| M-05 | Assembly orders catalog dependencies, binds each descriptor to its live handler and checks the underlying runtime. An absent binding, wrong owner or reused catalog prevents assembly. | [Real host assembly][host-integration], [runtime binding][catalog] |
| M-06 | The operator sees and exports permitted paths on `/agent-connections`. Export creates no grant. After losing business permission the operator can still revoke an eligible existing connection. Read grants belong to the actor, write grants to the originating native login. | [Direct HTTP authorization][host-integration], [external-login and grant scope tests][catalog], [catalog UI tests][catalog-ui] |
| M-07 | Each path pairs on demand. A pairing lasts up to five minutes. A grant lasts up to 15 minutes and respects session limits. Use does not renew it. The export contains the origin and paths. Device secrets and bearer tokens stay in the gateway. | [Grant lifecycle][grants], [confirmed grant tests][action-grants], [routing tests][bootstrap] |
| M-08 | The bridge adds optional `$goadmin.next_action` to a structured result and its schema. The bridge selects the allowed tool, checks the URL and carries the original UUID through status recovery. Existing result fields remain available. | [Tool result guide][actions], [routing and schema tests][action-client] |
| M-09 | A pending proposal carries a review URL and deadline. Replaying the same request retrieves its recorded outcome. A status timeout leaves the result unknown. The server preserves the recorded result and uses the declared historical schema when its fields have changed. | [Receipt tests][action-client], [ledger integration tests][ledger], [review UI tests][review-ui] |
| M-10 | A read returns declared scalar fields and ID. Rows and total use the same authorization scope. Unknown filters and oversized pages are rejected. Operator-entered text remains a field value. | [Reader contract tests][reads], [starter scope tests][starter-reads] |
| M-11 | Products search/detail are owner-scoped. Authorized Requests operators share a queue, with nullable reason in detail only. Product activity uses the CRUD adapter. An unpublish requires a separate native consent and browser decision. | [Starter module selection][starter], [starter read tests][starter-reads], [four-resource flow][e2e] |
| M-12 | Test startup failures, public host assembly, private read projections, direct denied routes and PostgreSQL action effects. Inspect the original UUID, product revision, terminal receipt and event count after a lost response. | Scenario matrix below, [starter HTTP integration][starter-http], [ledger][ledger] |
| M-13 | Exercise trusted HTTPS with both session backends. Restart invalidates device grants and old pending confirmations. A newly authorized login of the same operator can read a terminal receipt. External routing and operator-client acceptance require the deployed candidate. | [HTTPS harness][https], [restart scenario][e2e], [deployment requirements](#deployment-and-publication) |
| M-14 | The starter and SDK expose the same selected tools through supported imports. Release sign-off needs the committed candidate, its tested Dokploy deployment, and consumption of its exact published tag. | [Public assembly][public-catalog], [stdio consumer][public-stdio], [release procedure][release] |

## MCP integration scenarios

Use the acceptance ID to locate the expected observable result. A Go test,
local browser scenario and staging check exercise different boundaries. The
last section identifies what must be observed on the external route.

| ID | Acceptance observation | Evidence or executable check |
| --- | --- | --- |
| A-M01 | One process lists the eight declared tools across Products, Product events, Requests and unpublish. Revocation leaves the list stable. | [Four-resource Firefox/stdio flow][e2e] |
| A-M02 | An invalid path, incompatible description, unreachable module or duplicate tool name fails startup. In-flight description requests are canceled. | [CLI input][cli], [bootstrap failures][bootstrap] |
| A-M03 | A call to a second resource requires fresh consent. Each gateway uses only its own credentials. Catalog export contains only its version, paths and origin. The stdio test searches the wire result for the fixture device secret and bearer token. | [Gateway isolation][bootstrap], [credential disclosure check][wire], [browser consent][e2e] |
| A-M04 | A second product owner contributes neither rows nor count. Requests uses its shared read scope. List rows omit detail-only fields. The reader rejects unknown filters and denied requests. | [Starter repository integration][starter-reads], [reader HTTP tests][reads] |
| A-M05 | Revoke Requests and call Products successfully. A role change, logout or expiry prevents a delegated operation even when its screen was already open. | [Revocation, permission loss and deadlines][e2e], [canonical authorization tests][authorization] |
| A-M06 | Find a published product, propose unpublish with a saved UUID, review its identity and reason, confirm, then retrieve the receipt and journal event. | [Product workflow and SQL assertions][e2e] |
| A-M07 | A record change after review produces a conflict. Decline and expiry also leave the product published. A concurrent decision must respect the original revision and deadline. | [Browser decisions][e2e], [ledger races][ledger] |
| A-M08 | Drop the confirmation response after commit and look up the original UUID. The same request returns the same receipt. The fixture moves to draft with one revision increment, one receipt and one product event. The starter action uses no outbox. | [Browser response loss and counts][e2e], [PostgreSQL commit reconciliation][ledger] |
| A-M09 | Changing action or normalized input under the same UUID conflicts. Looking up another actor's or resource's UUID reveals no receipt. Invalid UUIDs cannot enter the ledger. | [UUID and binding checks][ledger], [direct action HTTP tests][starter-http] |
| A-M10 | Another native login of the same operator cannot approve the original pending proposal. After reconnection the operator can read their original terminal receipt, including after restart or record deletion. | [Two native logins and restart][e2e], [ledger binding][ledger] |
| A-M11 | An unavailable status lookup preserves the original UUID and unknown outcome. The browser can retry status without sending another confirmation. | [Bridge transition tests][action-client], [review retry UI][review-ui], [browser request counts][e2e] |
| A-M12 | Legacy single-resource invocation and versioned receipts remain usable. Persisted results with unchanged field definitions remain readable across version changes. An undeclared schema on the wire yields an unknown outcome. The earlier cross-version client result is recorded below. | [Old CLI mode][cli], [historical result schemas][action-client], [receipt migration][receipt-upgrade] |
| A-M13 | Core can run without a catalog. Wrong CRUD owners, missing bindings and duplicate declarations fail assembly. The server checks direct export and revoke independently of card visibility. | [Host assembly and direct export/revoke tests][host-integration], [registration and binding][catalog], [Firefox export and revoke][e2e] |

## Candidate results

On 29 November 2026, `make publish-readiness VERSION=v0.34.0` passed on
`719ef56`. It covered Go race and integration suites, PostgreSQL and Redis,
1,328 Vue tests, lint and type-checking, embedded assets and an anonymous Go
consumer using public dependencies. npm reported zero advisories. govulncheck
reported zero affected calls and three advisories in required modules. The
starter's separate Go module passed `go test -tags=integration -race -count=1 ./...`
during the review. A clean archive also built and served the source starter
without any sibling repository. Its health endpoint returned 204 and its login
page returned 200.

Firefox exercised the four-resource local HTTPS workflow on `719ef56` with
PostgreSQL sessions. A second native login of the same operator could neither
retrieve the pending review URL nor reuse it by repeating the proposal. After
confirmation it could read the original receipt. When the confirmation
response was lost and the first status GET failed, a second GET recovered the
same result. PostgreSQL contained one revision change, one receipt and one
journal event for that UUID. The same suite covered decline, conflict,
revocation, server restart and a permitted fresh login. A separate local
Firefox run used Redis-backed sessions and `QA_NATURAL_EXPIRY=1` on the
review fixes before the wire constants were consolidated in `719ef56`. The
original 15-minute deadline elapsed naturally. The proposal expired without
a business change, and the restart and terminal receipt checks passed.

The Chromium starter run started at `4d75d0e`. Both packs passed 19 named
browser checks with zero console and page errors. The UI source, embedded
assets and starter are identical at `719ef56`. The companion checks exercised
six actual pages at three widths in each pack. After ten keyboard-only dialog
cycles per pack, listener counts stayed at 115 in Ocean and 118 in topbar,
with no background fetches during the cycles. The selection paint test covered
64 cases and measured a minimum contrast of 5.072:1. [Default pages and measurements](screenshots/design-mcp/pages/default/) · [Topbar pages and measurements](screenshots/design-mcp/pages/topbar/) · [Selection contrast results](screenshots/design-mcp/selection-contrast.json)

Median timings below are milliseconds over ten warm observations per action.
All candidate medians were within the thresholds fixed on the baseline.

| Pack and revision | Open action dialog | Open edit form | Edit input | Change theme | Route JS, gzip bytes | Route CSS, gzip bytes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Ocean, v0.33.0 | 66.5 | 81 | 33 | 56 | 429,279 | 16,504 |
| Ocean, candidate | 61.5 | 96 | 33 | 62.5 | 433,222 | 16,788 |
| Topbar, v0.33.0 | 62.5 | 88.5 | 33 | 55.5 | 430,329 | 16,886 |
| Topbar, candidate | 66 | 81 | 33.5 | 56.5 | 434,262 | 17,201 |

The four reference galleries include the sample range and exact browser
version in `measurements.json`. The byte counts cover the assets requested
on this route sequence. On Ocean the route gained 3,943 JS bytes and 284 CSS
bytes after gzip. On topbar it gained 3,933 JS bytes and 315 CSS bytes.

## Earlier local evidence

The 29 November 2026 run on `ec246b3` passed `make publish-readiness VERSION=v0.34.0`
and the full starter smoke on both presentations. In that series
the PostgreSQL HTTPS run completed and the Redis run exercised natural
15-minute grant expiry. The baseline and candidate rendered 30 matching pairs
of reference images. These results belong to that revision.

The historical `v0.33.0` and `f5312e5` stdio clients and servers exercised
single-resource journal reads in both directions after browser consent. Each
client retained its expected read result and matching text and structured JSON. On a local installation,
`codex-cli 0.171.0-alpha.13.2` discovered eight tools. In a separate run it
called Products and Requests after two independent consents, then the operator
revoked them individually. The historical two-binary branding rollback ran an
ordinary PUT and reset on v0.33.0 against the candidate database. The new
link and canvas values survived the return to the candidate.

## Reproduce locally

1. From the repository root, run
   `SMOKE_PRODUCT_EVENTS_MCP=1 SMOKE_DELEGATED_MCP=1 make starter-smoke KEEP=1`.
   Set `RUN_DIR` to the printed private run directory. Each pack has its own
   starter, database and synthetic operator.
2. Capture each pack. The script records ten warm observations per interaction
   and the gzip size of distinct CSS and JavaScript responses. Compare medians
   under the same browser and load. Baseline investigation thresholds are 85 ms
   for opening the dialog, 114 ms for opening the form, 51 ms for input and
   82 ms for changing theme. [Measurement method and baseline][decision]

   ```sh
   for pack in default topbar; do
     node scripts/starter-smoke/design-reference.mjs "$RUN_DIR" "$pack" --with-pages
   done
   ```

3. Install the [Firefox HTTPS prerequisites][https-setup]. Exercise both session
   backends. For the natural expiry check, set `QA_NATURAL_EXPIRY=1` on one run.

   ```sh
   python3 scripts/starter-smoke/confirmed-https.py --candidate --draft-mcp
   python3 scripts/starter-smoke/confirmed-https.py --candidate --draft-mcp --sessions redis
   ```

4. Use the printed run ID with `make starter-smoke-down RUN_ID=<run-id>` when
   finished. Share reviewed screenshots and aggregate measurements. The
   retained starter folder contains private fixture credentials and profiles.

## Remote MCP client compatibility

The isolated public HTTPS probe uses Fosite `v0.49.0`, MCP Go SDK `v1.8.0`,
synthetic consent and in-memory OAuth storage. Codex CLI `0.171.0-alpha.13.2`
used a pre-registered public client with a loopback callback. It completed PKCE
S256, refresh and tool calls. After revocation, refresh and MCP access were
denied. Its earlier one-use browser file handoff matched the expected checksum
and rejected a repeated upload.

ChatGPT Web used dynamic client registration, authorization code with PKCE S256,
and a per-connection callback under `https://chatgpt.com/connector/oauth/`.
The server handled `server/discover` and `tools/list` over stateless Streamable
HTTP for MCP `2026-07-28`. ChatGPT called `probe_status` and received
`{"data":"synthetic","ok":true}`.

On December 1, 2026, ChatGPT Web retried `probe_file_metadata` on the same
native PNG attachment. Probe v6 downloaded 115 bytes from
`oaisdmntprnortheu.blob.core.windows.net` and returned
`fixture_bytes_confirmed: true`. The server SHA-256 matched the source
`e28bb70f737d2662be89742cadca40614716d6c0b8df30077ad12c687d519178`.
Two native downloads from Denmark East had also matched on probe v5. Both
checks used the ChatGPT native attachment path. [Probe v6 source](https://github.com/assurrussa/goadmin-mcp-probe/commit/fdd9e65d4220cf4f23eb9cd3cc932ac2274fd156)

These results establish the hosted client behavior on the synthetic probe.
The source candidate includes the opt-in OAuth module, durable grants and the
starter's private browser GoUploads transfer. External acceptance covers the
same combined candidate with real clients through Dokploy.
[Product architecture](remote-mcp-architecture.md)

## Deployment and publication

The first Dokploy check on December 1, 2026 matched the embedded JS and CSS
from `6b0d925` and `7ec8896`. A signed-in operator loaded the branding preview.
The Remote MCP metadata was unavailable on that deployment.

The next deployment at `https://admin-starter.apps.makegold.ru` served the
embedded JavaScript from `558338b` and returned 204 from `/healthz`. Public
discovery returned the expected `/mcp` resource and `/mcp/oauth` issuer. ChatGPT Web
discovered the endpoints, registered a client and opened GoAdmin consent.
The browser completion page for Codex CLI preceded a failed token exchange.
The image digest and exact source revision still need confirmation.

The installed Codex CLI reproduced the failure over trusted local HTTPS. The
token endpoint combined Fiber's default media type with Fosite's JSON media
type. The fix in `4c40e8e` returns a single JSON media type. With this binary,
Codex CLI `0.171.0-alpha.13.2` completed PKCE, discovered only the selected
tools and read a synthetic owned draft. It then requested a private handoff.
Firefox uploaded the original 115-byte PNG. The server returned `ready` with
SHA-256 `e28bb70f737d2662be89742cadca40614716d6c0b8df30077ad12c687d519178`.
Anonymous requests for the handoff and its status redirected to sign-in. The
starter integration test also passed resumed upload and attachment.

After redeployment, Codex CLI `0.171.0-alpha.13.2` completed PKCE against
the public starter, discovered the five tools for the three selected
permissions and read an owned synthetic draft. The CLI prepared the
private handoff. The signed-in owner uploaded the same 115-byte PNG and
GoAdmin returned the SHA-256 above. The CLI attached the file and received
an audit event. Requests to the handoff and its status without a session
returned 302. ChatGPT Web used its separately registered client to call
`get_draft_product` and returned the draft at revision 2 after attachment.

After the Codex CLI access token expired, the next tool call succeeded
without renewed consent. The stored access and refresh tokens rotated.
Both test clients were revoked through **Issued MCP access**. The previously
valid CLI access token returned 401 immediately after revocation, and the
refresh attempt returned HTTP 400 with `invalid_grant`.

The deployed source configuration selects local file delivery. On an isolated
SeaweedFS 4.07 private bucket, signed reads matched the test PNG checksum.
Unsigned GET and HEAD returned 403 for staged and finalized objects. Unsigned
listing also returned 403. Isolated S3 evidence meets the agreed storage check
for this candidate. The starter remains on local storage.
[Starter uploads factory](../examples/starter/main.go) · [Dokploy Compose](../compose.dokploy.yaml)

**Dokploy deployment verification remains open.** Record the exact source
revision, image digest, directly trusted proxy peer, session backend and one
active web process. Verify that the proxy overwrites the forwarded client
address and preserves the public host and HTTPS scheme. Exercise cookie/CSRF
checks, direct denied operations, independent consent and revoke, review and
original-UUID recovery. Run the main flow in the default pack and check the
topbar pack. [Operator workflow][actions]

**Combined candidate checks passed on `4c40e8e`.**
`make publish-readiness VERSION=v0.35.0` passed, including the npm audit and
the anonymous consumer with public dependencies. The trusted HTTPS suite
passed with PostgreSQL and Redis browser sessions, covering the delegated
draft edit, original UUID recovery, private upload, browser preview and
revocation. The two-binary rehearsal upgraded a v0.33.0 database, rolled back
and returned to the candidate while retaining the active login, branding
values, draft and revision. [Release gates][release]

**Published consumption remains open.** When the tag is publicly available,
run `make release-readiness VERSION=v0.35.0` and
`python3 scripts/starter-smoke/confirmed-https.py --published v0.35.0 --draft-mcp`.
Record the tag's commit and the multi-resource result with the published
client, library and embedded UI. [Release gates][release]

**One active web process is supported.** Stdio pairing and grants live in
that process. Remote OAuth state and grants live in PostgreSQL. PostgreSQL
also holds terminal receipts in the same transaction as the business mutation. A
replicated implementation needs shared expiry, atomic revoke, session fencing
through commit and a safe response when the grant store is unavailable. The
architecture decision covers why Redis-backed browser sessions or proxy
affinity alone cannot supply those guarantees. [Multi-replica decision][decision]

[reference]: ../scripts/starter-smoke/design-reference.mjs
[theme]: theme-customization.md
[contrast]: ../scripts/starter-smoke/selection-contrast.mjs
[branding-ui]: ../resources/src/js/components/profile/BrandingSettings.test.ts
[canvas-ui]: ../resources/src/js/appearance/canvas.test.ts
[canvas-go]: ../internal/appearance/canvas_test.go
[brand-db]: ../internal/appearance/postgres_integration_test.go
[migration]: ../migrations/sql/20261129120000_branding_canvas.sql
[rollback]: ../scripts/starter-smoke/branding-rollback.mjs
[recovery]: ../resources/src/js/appearance/brandingRecovery.test.ts
[appearance]: ../scripts/starter-smoke/appearance.mjs
[buttons]: ../resources/src/js/components/ui/ButtonInteractions.test.ts
[dialog]: ../resources/src/js/crud/ActionDialog.test.ts
[demo]: presentation-demo.md
[pages]: ../scripts/starter-smoke/design-pages.mjs
[forms]: ../resources/src/js/components/form/RecordEditForm.test.ts
[crud]: ../scripts/starter-smoke/crud.mjs
[topbar]: ../resources/examples/theme-topbar/extension.json
[brand-pack]: ../resources/examples/theme-brand/extension.json
[packs]: ../resources/src/js/presentation/selection.test.ts
[geometry]: ../scripts/starter-smoke/appearance-visual.mjs
[starter]: ../examples/starter/README.md#connect-one-client-to-products-and-requests
[bootstrap]: ../features/mcp/stdio_config_test.go
[cli]: ../cmd/goadmin-mcp/main_test.go
[public-stdio]: ../reference/externalconsumer/stdio_test.go
[catalog]: ../features/mcp/catalog_test.go
[adapter]: ../features/crud/read_adapter_test.go
[public-catalog]: ../reference/externalconsumer/catalog_test.go
[host-integration]: ../features/mcp/resources_integration_test.go
[wire]: ../features/mcp/stdio_test.go
[catalog-ui]: ../resources/src/js/Pages/agent/ConnectionCatalog.test.ts
[grants]: ../features/mcp/grants_test.go
[action-grants]: ../features/mcp/action_grants_test.go
[actions]: confirmed-actions.md
[action-client]: ../features/mcp/action_stdio_test.go
[ledger]: ../features/mcp/action_store_integration_test.go
[review-ui]: ../resources/src/js/Pages/agent/ActionReview.test.ts
[reads]: ../features/mcp/reader_http_test.go
[starter-reads]: ../examples/starter/agent_reads_integration_test.go
[e2e]: ../scripts/starter-smoke/product-unpublish.mjs
[starter-http]: ../examples/starter/unpublish_web_integration_test.go
[https]: ../scripts/starter-smoke/confirmed-https.py
[https-setup]: ../examples/starter/README.md#confirmed-product-withdrawal
[authorization]: ../features/mcp/authorization_integration_test.go
[receipt-upgrade]: ../examples/starter/unpublish_migration_integration_test.go
[decision]: implementation-notes.md#design-and-multi-resource-mcp-candidate
[release]: ../RELEASING.md
