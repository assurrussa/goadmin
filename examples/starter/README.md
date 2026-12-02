# Embedded goadmin starter

This is an independent host module using only supported goadmin imports.

## Start with the published library

Run the starter from the published **GoAdmin v0.36.0** tag with the matching
library and its embedded UI. Install Git, Docker Engine with Docker Compose,
and OpenSSL to generate local secrets.

```sh
git clone --branch v0.36.0 --depth 1 https://github.com/assurrussa/goadmin.git
cd goadmin/examples/starter
cp .env.example .env
# Set GOADMIN_VERSION=v0.36.0, the PostgreSQL values and secrets in .env.
GOADMIN_VERSION=v0.36.0 docker compose up --build
```

Set `POSTGRES_USER`, `POSTGRES_PASSWORD` and `POSTGRES_DB` in `.env`. Generate
separate values for `CSRF_SECRET` and `FIRST_ADMIN_SETUP_TOKEN` with
`openssl rand -hex 32`. Generate `GOAUTH_SIGNING_KEY`, `GOAUTH_TOKEN_KEY` and
`GOAUTH_ENVELOPE_KEY` with three separate `openssl rand -base64 32` calls.
Keep `.env` private and untracked.

On a fresh database, open `http://localhost:8080/auth/register`, enter
`FIRST_ADMIN_SETUP_TOKEN` and create the first administrator. Then sign in
at `http://localhost:8080`. The default starter uses PostgreSQL sessions and
runs the selected migrations on startup.

Keep the Git tag and `GOADMIN_VERSION` in your private `.env` in sync when
upgrading. Read the release notes and run
`make externalconsumer-published VERSION=v0.36.0` from the repository root
with its Go toolchain. Then verify the selected starter modules in a browser.

### Run the current source

The helper requires Bash and Docker Compose. The starter's `go.mod` uses
this GoAdmin checkout and downloads its other Go dependencies at their
declared versions.

In `examples/starter`, copy `.env.example` to `.env` and set the same required
values. Set `ADMIN_MODULES=products,product-events` and run
`bash ../../scripts/starter-local.sh up --build`. This builds the checkout's
server and embedded UI together.

The default core uses PostgreSQL for browser and canonical auth sessions; it
needs no Redis or SMTP. The login page offers first-admin registration until an
administrator exists. Enter the setup token from `.env` in that form.

`ADMIN_MODULES` accepts a comma-separated selection from `users`, `access`,
`jobs`, `uploads`, `queues`, `notifications`, `realtime`, `authmail`, `products`,
`product-events`, [`requests`](#review-a-request), `products-mcp`, `requests-mcp`,
`product-events-mcp`, `product-unpublish-mcp`, `request-approve-mcp`, `product-draft-mcp`,
`product-image-mcp`, `product-image-remote-mcp`, `mcp-connections`, and `remote-mcp`. Empty means
core only. Select `products`
for [your first CRUD resource](../../docs/first-crud.md). Select `product-events`
for the [product event journal](#product-event-journal). [Confirmed product
withdrawal](#confirmed-product-withdrawal) requires both `products` and
`product-unpublish-mcp`.
Uploads, queues and notifications require jobs.
Draft and image editing are explicit opt-in operations in the agent connection
catalog. See [draft product editing](#draft-product-editing).
For notifications or authmail, set `NOTIFYHUB_URL` and `NOTIFYHUB_PROJECT_KEY`
for an existing NotifyHub gateway. Both modules reuse one client and project key;
no second SMTP connection is needed. Use the gateway origin or deployment prefix,
not an API endpoint. Remote URLs must use HTTPS; the starter does not enable
insecure remote HTTP. Missing or invalid configuration fails startup. Constructing
the client sends no requests and starts no workers. For authmail, also set
`AUTH_MAIL_FROM` to a bare sender email configured in the same NotifyHub project.
The gateway must support `POST /v1/confidential-email`; the starter pins GoNotify
`v0.6.0`, which supplies that client API. No Mailpit/SMTP Compose profile is required.

Ordinary notifications use NotifyHub's durable acceptance contract. Authmail uses
its synchronous confidential endpoint: only provider acceptance completes a
GoAuth delivery, not inbox delivery. Plaintext auth codes and reset links never
enter the ordinary NotifyHub queue. NotifyHub retains metadata-only confidential
receipts; keep request bodies, credentials and rendered mail out of application,
proxy and gateway logs.

For Redis sessions explicitly set `APP_ADMIN_CANONICAL_SESSION_BACKEND=redis`
and enable the `redis` profile. The admin opens on `http://localhost:8080`; align
`ADMIN_URL` with an overridden `STARTER_ADMIN_PORT`.

`host.New` constructs the graph without starting workers. The starter calls the
unified runtime's `Run`, `Readiness` and `Close`; owned jobs, session cleanup and
authmail workers are supervised together. The runtime cancels and joins them
before the borrowed database and Redis clients are closed. Authmail retains
GoAuth's encrypted durable queue, claims and bounded retry/expiry policy. Each
attempt uses the same delivery ID, rendered content and original `ValidUntil`;
the SDK also bounds requests to ten seconds and respects worker cancellation.
A timeout, unknown, dispatching or simulated result is never success. Same-key
replay reconciles an uncertain provider outcome; it never creates a new key or
falls back to SMTP/ordinary notifications. GoAuth's generic sender contract
retries every error within its existing bounds, including terminal rejection;
the gateway prevents redispatch of a terminal or unknown operation.

Keep sender/template configuration stable while deliveries are pending. Drain or
expire existing deliveries before changing rendered content; a changed payload
under the same key fails closed with an idempotency conflict. To roll back this
example, revert its source/configuration and restart; encrypted queue data and
Hub receipts are retained. Do not replay uncertain deliveries through a different
transport during rollback.

For an explicit migration without serving, run
`bash ../../scripts/starter-local.sh run --rm admin migrate`. PostgreSQL volumes
retain data across restarts. Outside Compose, `DATABASE_DSN` overrides the
PostgreSQL fields.

With uploads selected, gouploads uses original-only async processing and the
owned jobs runtime. `UPLOAD_ROOT` defaults to `/data/uploads`; finalized files
live under `media/v1` and resolve from `ADMIN_URL/uploads`. Staging and unfinished
records are never served as admin files or previews. Existing migration history
is preserved; this starter does not reset host data.

## Deploy the source starter on Dokploy

The [Dokploy Compose file](../../compose.dokploy.yaml) builds this repository's
starter and starts PostgreSQL 17 with durable storage. PostgreSQL also stores
browser sessions. The `admin` service joins the standard `dokploy-network` for
Traefik and reaches `postgres` on the project's default network. Dokploy routes
the domain to port `8080` inside `admin`.

Use a Docker host with BuildKit and run `make check` on the same revision
before deploying it. That check runs the frontend manifest and unit tests and
checks types. The image build prepares the selected extensions, bundles and
verifies the frontend assets, and compiles the starter.
If you set `VITE_ADMIN_EXTENSION_MANIFESTS` in Dokploy, pass the same value to
`make check` to verify the selected Presentation Pack and extensions. Set
`VITE_ADMIN_PUBLIC_ROOT` to a temporary absolute directory for this check so
the build keeps the committed default assets in `public/dist` intact.

Later builds on the same BuildKit builder reuse downloaded Go modules and
cached compilation results. A fresh builder or a pruned cache can require
downloading or compiling dependencies again. `CACHED` in the build log means
BuildKit reused a whole step. If the Go step runs again after a source change,
it can still reuse its Go caches.

1. In a Dokploy **Docker Compose** service, select this Git repository and the
   branch containing the file. Set **Compose Path** to
   `./compose.dokploy.yaml`. Clear **Advanced → Command** to
   use the generated command. Leave **Isolated Deployments** off so the domain
   uses the standard Dokploy network. [Dokploy Compose settings](https://docs.dokploy.com/docs/core/docker-compose)
2. Enable **Create .env File** and set these values in **Environment**. Use your own HTTPS origin without a
   path or trailing slash. Enter a separate value for each secret. Generate
   `CSRF_SECRET` and `FIRST_ADMIN_SETUP_TOKEN` with separate
   `openssl rand -hex 32` calls and each GoAuth key with its own
   `openssl rand -base64 32` call. Keep those values across redeployments.

   ```dotenv
   ADMIN_URL=https://goadmin-staging.example.com
   POSTGRES_USER=goadmin
   POSTGRES_PASSWORD=<dedicated database password>
   POSTGRES_DB=goadmin
   CSRF_SECRET=<32 random bytes as hex>
   FIRST_ADMIN_SETUP_TOKEN=<32 random bytes as hex>
   GOAUTH_SIGNING_KEY=<32 random bytes as base64>
   GOAUTH_TOKEN_KEY=<32 random bytes as base64>
   GOAUTH_ENVELOPE_KEY=<32 random bytes as base64>
   ADMIN_MODULES=access,users,products,requests,product-events,products-mcp,requests-mcp,product-events-mcp,product-unpublish-mcp,mcp-connections
   MCP_PAIRING_TRUSTED_PROXY_IP=
   ```

3. In **Domains**, select service `admin`, path `/` and container port `8080`.
   Configure HTTPS for the same host as `ADMIN_URL`. Deploy the stack and
   check that the deployment log identifies the intended revision.
   [Dokploy Compose domains](https://docs.dokploy.com/docs/core/docker-compose/domains)
4. Request `GET /healthz` on the HTTPS origin and expect `204`. On a fresh
   database, create the first administrator at `/auth/register` with
   `FIRST_ADMIN_SETUP_TOKEN`. Sign in and open `/agent-connections` to see the
   four configured resources. For MCP staging acceptance, set
   `MCP_PAIRING_TRUSTED_PROXY_IP` to the direct proxy peer and verify that the
   proxy replaces `X-Real-IP` with a single client address. [Proxy contract](#connect-a-local-mcp-client-to-product-activity)

To migrate from the earlier `compose.yaml` plus `compose.local.yaml` command,
edit the existing Dokploy service in place. Keep its Compose project name,
PostgreSQL settings and secrets. The `postgres_data` and `uploads` volumes
retain their names within that project. On a fresh deployment the Compose
file applies the starter migrations automatically. Keep one `admin` replica.
To build the alternate presentation on the same test stack, set
`VITE_ADMIN_EXTENSION_MANIFESTS=examples/theme-topbar/extension.json` in
Environment and redeploy. Clear it and redeploy to return to the default pack.

## Restart and recovery

PostgreSQL uses a named volume, but persistence does not guarantee that the app
is ready after a restart. The Compose file gates initial startup on PostgreSQL's
health check; do not assume a simultaneous `docker compose restart` of the app
and database waits for the database to become ready again.

In the PR #96 Mac acceptance run, restarting both services together caused the
app to exit on the migration database ping. Running `docker compose up -d` with
the **same project name and configuration** recovered the app, and the existing
records were still present. This confirms recovery and persistence in that run,
not automatic restart recovery or database-outage resilience.

If you encounter this failure, inspect `docker compose ps -a` and
`docker compose logs admin postgres`, then run `docker compose up -d` and verify
application readiness and the saved records. Preserve any `-p` and `-f` options
used for the original stack in every command: a different project name can use
different volumes. Do not delete volumes or reset the database to fix readiness.
For changed `.env` configuration, use `docker compose up -d --build` rather than
`restart`, which [does not apply changed container configuration](https://docs.docker.com/reference/cli/docker/compose/restart/).

## Source-candidate acceptance (maintainers)

### Compare presentation packs on a real backend

From the repository root, run the opt-in local acceptance command:

```sh
make starter-smoke KEEP=1
```

It builds the current source twice: the standard presentation at
`http://localhost:18768` and the topbar reference at `http://127.0.0.1:18769`.
The different hostnames isolate browser cookies when both are open together.
Both instances enable `users,access,jobs,uploads,queues,notifications,realtime,products,product-events,requests`
and have their own fresh PostgreSQL and upload volumes. The command generates private test
credentials and keys, without reading this starter's `.env`. The source smoke
build alone selects the `starter_smoke` Go tag: it adds an example host dashboard
card and a notification transport that rejects external delivery. In-app
notification records are seeded only in each run's isolated database. Auth mail
and external NotifyHub delivery remain outside this acceptance profile. Normal
starter builds exclude these fixtures. See [dashboard cards](../../docs/dashboard.md)
for the host extension contract.

Use `SMOKE_RECORDS_ONLY=1 make starter-smoke` to run the narrower record-editing
acceptance: setup, profile/uploads, presentation preferences and users/admins
editing on both packs. Its report is explicitly marked `record-editing`; the
normal profile remains `full` and additionally checks role assignment/restricted
sessions and dashboard summaries, private unread counts, host cards, refresh,
locale and mobile presentation. Both profiles require zero browser console/page errors.


The browser checks first-admin registration, login/logout, profile validation
and persistence, an actual restricted account, avatar processing across Inertia
navigation, WebSocket delivery and responsive presentation. Theme checks measure
the rendered accent, surfaces and text after toggling dark mode and reloading.
The report records the modules resolved by each source build. The release
guide covers the separate published-consumer and deployment checks.

The command prints its `RUN_ID` and the ignored artifact directory
`output/playwright/starter-smoke/<run-id>/`. Its `report.json` records the source
revision, resolved dependency versions/replacements, image IDs and scenario
results. The directory also holds screenshots, diagnostics and protected test
credential files. `KEEP=1` retains
the two instances for interactive inspection. Without `KEEP=1`, the command
removes its own instances and volumes after the run. To remove a retained run:

```sh
make starter-smoke-down RUN_ID=<printed-run-id>
```

Cleanup targets only that recorded run. The smoke infrastructure's unit checks
are available separately through `make starter-smoke-test` and do not start
Docker. The source Docker build accepts `VITE_ADMIN_EXTENSION_MANIFESTS`; an
empty value retains the standard presentation. Custom packs use the normal
manifest validation and the same pinned client/backend sources.

## Declarative Products example

Add `products` to `ADMIN_MODULES` to enable the host-owned example at `/products`.
`STARTER_MIGRATE=1` or the explicit `migrate` command installs its own Products
schema/ledger after the core migrations. Disabling the module retains its data.
The example defines six simple fields, scoped PostgreSQL queries, per-record
revision checks and transactional domain audit, plus guarded Publish/Unpublish
commands. The form displays the 200-character name limit and the minimum
stock of zero before the operator types. Create, update and direct repository
writes use the same field declarations. See
[Write constraints](../../docs/crud.md#write-constraints).
Each administrator sees their own records. Category is an optional editable
select; publication Status is read-only in normal CRUD and changes only through
the separately authorized Publish/Unpublish commands. Unpublish requires its own
`products:unpublish` permission. From the list or product detail, enter a reason
of up to 500 Unicode code points and confirm. The server trims its outer
whitespace, returns the product to draft and records the reason atomically
with the new revision. The versioned Products
ledger upgrades existing example tables without resetting records. Standard pages use the embedded
renderer without a Vue extension. See [CRUD resources](../../docs/crud.md).

With `products` enabled, use `Ctrl+K` or `⌘K` to find a product by name.
The example searches only records owned by the current operator and
requires `products:read`. Opening the result checks access again.

## Review a request

Set `ADMIN_MODULES=requests` in `examples/starter/.env`, then run the command for
your checkout from `examples/starter`.

- Current source: `bash ../../scripts/starter-local.sh up --build`.
- For the published starter, check out the v0.36.0 tag and run
  `GOADMIN_VERSION=v0.36.0 docker compose up --build`.

The normal starter migration installs a shared PostgreSQL queue and six demo
requests. The explicit `migrate` command also applies it with `requests` selected.
Enabling the module on a previously migrated database installs its own schema.
Once its migration has committed, restarts preserve all operator decisions and
leave an intentionally cleared queue empty.

1. Grant operators `requests:read` to open **Заявки** at `/requests`. Grant
   `requests:approve` or `requests:reject` for each decision they may take.
2. Search for **Доступ**, filter by **Ожидает решения**, and open two **View**
   links in adjacent tabs. In the first card choose **Одобрить** and confirm.
   In the second choose **Отклонить**, enter a reason, and confirm.
3. Use the back-to-list link in each card. Both links return to the original
   list query. A second operator who had the same pending request open receives
   a conflict if they submit its previous revision. The decision history records
   the winning operator, status, time and optional reason.

The [module declaration and transaction](requests.go) and its
[versioned migration](requests_migration.go) belong to this starter. Other
applications can install their own review queues through the same public API.

### Confirm request approval through MCP

In GoAdmin v0.36.0, enable `request-approve-mcp` alongside `requests`. The
standard stdio client accepts `-resource-path /agent/request-approve`. For
Remote MCP, also select `mcp-connections,remote-mcp` and configure the HTTPS
endpoint before connecting the client. Grant the operator both `requests:read`
and `requests:approve`, then select **Request approval** in the connection consent.
[Remote MCP setup](#enable-remote-mcp) · [Verify OAuth consent](#verify-remote-mcp-discovery-and-consent)

Call `propose_request_approval` with the pending request ID in `record_id` and a
fresh operation UUID in `request_id`. Open the returned review URL to check
the request and confirm `Pending → Approved`. Declining the proposal leaves the
request pending. Use `get_request_approval` with the original UUID to look up
the result. The request decision, one history entry and its receipt are saved
in the same transaction.

### Diagnose your MCP access

In GoAdmin v0.36.0, open **Issued MCP access** from **Agent connections**
and choose **Check operation access**. Select a connection when
there is one, then select an operation from the catalog visible to your role.
The result explains the checked server conditions and gives the next step.
For a missing connection, the page explains how to request access from the
client. An unavailable result can be checked again from the same page.

## Product event journal

Add `product-events` to `ADMIN_MODULES` and grant the operator
`product_events:read`. Either product module uses the same starter-owned
migration. To try both, set `ADMIN_MODULES=products,product-events`, start the
starter and create or change a product. Open `/product-events` and search
for the exact product number. Events show the action and UTC time, newest
first, and remain available after deletion. Open an Unpublished event to read
the full reason. Events created before starter migration v3 have no recorded
reason and display an em dash. The detail page takes you back to
the same search and page. Each administrator sees events for their own products.
See [Connect a read-only section](../../docs/crud.md#connect-a-read-only-section)
for the public host contract.

## Connect one client to Products and Requests

Select the resources and their host modules in the starter environment:

```dotenv
ADMIN_MODULES=products,requests,product-events,products-mcp,requests-mcp,product-events-mcp,product-unpublish-mcp,mcp-connections
```

After signing in, open `/agent-connections`, select the four resources, and
export `goadmin-mcp.json`. Build the client from the repository root and
give your MCP application this executable and argument list:

```sh
go build -o /tmp/goadmin-mcp ./cmd/goadmin-mcp
/tmp/goadmin-mcp -config ./goadmin-mcp.json
```

On first use, open the shift link and enter the one-time code. Select the
resources the client may use for up to eight hours. During the original admin
login the client renews each resource's short token as needed. The OS credential
store can resume this shift after a local client restart. Each resource can be
revoked separately in the catalog. Restarting the starter ends its shifts.
See the [MCP guide](../../docs/confirmed-actions.md#connect-several-resources).

Use `search_products` with `query` and optional `status: "published"`, then `get_product`. Save a
UUID before using `propose_unpublish`. Review the product and reason in the
originating browser login. Read the saved result with `get_unpublish_request`
and its journal entry with `get_product_event`. The product list and total
share the UI's owner scope. `search_requests` and `get_request` serve the
shared queue for operators with `requests:read`. Only detail includes the
nullable decision reason. Removing a path from the file takes effect when the
client restarts. Revoke an existing grant in the browser.

The trusted local HTTPS exercise runs this four-resource flow as well as the
original single-resource client. Install the [HTTPS smoke prerequisites](#confirmed-product-withdrawal).
From the repository root, run
`QA_REQUIRE_SHIFT=1 python3 scripts/starter-smoke/confirmed-https.py --candidate`. Use
`--sessions redis` for the Redis browser-session variant. To capture the
catalog, consent, review and recovery screens with synthetic data, add
`--artifacts output/playwright/mcp-screens`. The screenshots mask the code field.

## Connect a local MCP client to Product activity

Enable
`ADMIN_MODULES=products,product-events,product-events-mcp`. The MCP option
requires `product-events`. The operator signs in with a native starter account
that has `product_events:read`. Each admin instance owns its connections in
memory. Restarting the instance clears them.

Each source can have four pairing codes awaiting a decision. An approval,
denial or five-minute expiry frees the source slot. The instance also caps
all outstanding device requests and active grants at 128. Pairing returns
HTTP 429 when either limit is reached.

The starter groups clients by IPv4 address or IPv6 /64 subnet. Clients sharing
a NAT address share its quota. Behind an HTTPS reverse proxy, set
`MCP_PAIRING_TRUSTED_PROXY_IP` to the proxy's exact TCP peer address as seen by
the starter. Configure that proxy to overwrite `X-Real-IP` with the client
address on every request. With this setting, pairing requires a single valid
address from that peer. For every other peer, the starter uses the socket
address. Leaving the setting empty groups connections through a proxy under
the proxy's own quota.

Build the supplied Products launcher from `examples/starter`:

```sh
go build -o /tmp/product-events-mcp ./cmd/product-events-mcp
```

Configure your MCP client to launch that executable as its stdio server. For a
starter listening on the default local port, the server configuration is:

```json
{
  "command": "/tmp/product-events-mcp",
  "args": ["-admin-url", "http://localhost:8080"]
}
```

From the GoAdmin root, the general-purpose client is `go build -o /tmp/goadmin-mcp ./cmd/goadmin-mcp`. Its equivalent arguments are `-admin-url http://localhost:8080 -resource-path /agent/product-events`. The same executable serves another registered resource by changing the path.

Use the origin configured as `ADMIN_URL`. Plain HTTP is supported on loopback;
use HTTPS for a remote starter. The client needs no database credentials.

1. Call `search_product_events` with a product number as text and
   `action: "unpublish"`. Use the positive decimal ID shown in the journal,
   for example `"47"`. The client checks IDs and pagination before it asks for
   access. On the first valid call the program supplies a verification
   URL and a five-minute code. Open the URL in the starter, enter the code from
   your own client and choose **Allow reading**.
2. Repeat the search. It returns the event IDs and the same scoped result
   count as the journal. Optional `page` and `page_size` use 1 and 25 by
   default, with a maximum page size of 100.
3. Call `get_product_event` with the selected `event_id`. The response includes
   the stored reason, with its original internal whitespace. Older events with
   no recorded reason return `null`. Deleted products retain their events.

The grant expires after 15 minutes at the latest. The next call checks the
issuing login, current admin membership, role preview and journal permission
again. Sign out or open `/agent/product-events/connect` and choose **Revoke**
to end access. The client keeps its credential in process memory.

To run browser and real stdio acceptance together, use
`SMOKE_PRODUCT_EVENTS_MCP=1 make starter-smoke` from the repository root. The
default instance enables the pilot and the topbar instance checks the disabled
configuration.

## Draft product editing

Select `products,mcp-connections,product-draft-mcp` in current source mode or
the published v0.36.0 starter, then apply the starter migrations. Add
`/agent/draft-products` and `/agent/products-edit-draft` as separate resource
paths in the standard `goadmin-mcp` configuration. In the browser, select
draft reading and explicitly approve editing. Permission templates can
prefill that selection.

Create a draft product in the admin UI. The client reads its text and revision
with `get_draft_product` and sends `edit_draft_product` with the product ID,
revision, a new request UUID and at least one of `name` and `description`.
An empty string clears the description. Other product properties and
publication are separate operations. For an uncertain response use
`get_draft_product_edit` with the original UUID. If the operation is replayed,
use the original UUID and the same input.

Select `jobs,uploads,product-image-mcp` in addition to the draft modules to
enable the separate image attachment permission. The attachment tool accepts
an image ID from the `starter_product` GoUploads context for the target
product ID. It checks that the operator owns the draft and the finalized
PNG or JPEG image, limits it to 5 MiB, and asks for the current draft revision.
The product detail page shows the attachment through the owner-authorized
uploads route. Check the preview before publishing. Previously linked files
remain visible. Unlinked uploads from before the provenance migration require
retrying completion of the original dedicated TUS session while it is still
active, or uploading again after it expires.

Run `SMOKE_DELEGATED_MCP=1 make starter-smoke KEEP=1` for browser acceptance
in both shells. To rerun the draft scenario on a retained starter, execute
`node scripts/starter-smoke/draft-product-mcp.mjs <run-directory> default`
from the repository root or pass `topbar` for that shell.

<a name="remote-mcp-source-candidate"></a>

## Enable Remote MCP

Remote MCP in GoAdmin v0.36.0 is opt-in. Start with the required
[starter environment](#start-with-the-published-library). Add these
values to `.env` for a draft-products example with ChatGPT Web.

```dotenv
ADMIN_URL=https://admin.example.com
ADMIN_MODULES=products,mcp-connections,product-draft-mcp,remote-mcp
MCP_REMOTE_CHATGPT_DCR=1
```

Use your public HTTPS origin without a path or trailing slash. Apply the
PostgreSQL migrations and keep one active admin web process. The MCP endpoint
is `<ADMIN_URL>/mcp`. The OAuth issuer is `<ADMIN_URL>/mcp/oauth`. A compatible
client uses Streamable HTTP and public-client OAuth with PKCE S256, and sends
the exact MCP endpoint as `resource` on authorization and token requests.

Generate a dedicated `MCP_REMOTE_HMAC_KEY` with `openssl rand -hex 32` and
store the 64-character hex value in the host's secret environment. Keep the
key stable across restarts. Select at least one registration method.

- Set `MCP_REMOTE_CHATGPT_DCR=1` to accept public ChatGPT dynamic client
  registration with its supported HTTPS callbacks. Repeating a registration
  for the same callback returns the existing client. Unclaimed registrations
  are eligible for cleanup after 24 hours.
- Set `MCP_REMOTE_CLIENT_ID` and `MCP_REMOTE_CLIENT_CALLBACK` to the exact
  pre-registered public client and callback your client uses. A loopback HTTP
  callback requires its explicit address, port and path.
  The starter has one manual registration slot. A host embedding GoAdmin can
  configure multiple manual registrations through `mcp.RemoteConfig.Clients`.

For Codex CLI `0.171.0-alpha.13.2`, set a fixed top-level
`mcp_oauth_callback_port`. In `[mcp_servers.<name>.oauth]`, set `callback_url`
to the loopback base path, for example `http://127.0.0.1:35486/callback`.
The CLI adds a suffix derived from the canonical MCP URL. Set the starter's
`MCP_REMOTE_CLIENT_CALLBACK` to the resulting `redirect_uri`, including the
suffix. Keep the authorization request's state and PKCE parameters private. [Codex callback configuration](https://learn.chatgpt.com/docs/extend/mcp?surface=cli#oauth-client-registration-and-callbacks)

### Configure the HTTPS reverse proxy

Configure TLS in a separate reverse proxy on the Docker host. Forward requests
for the public origin to `127.0.0.1:8080` and preserve the public Host header.
Use the host port set by `STARTER_ADMIN_PORT` if you changed it.

### Start the published starter with Remote MCP

In `examples/starter`, create `compose.remote.yaml` to pass the Remote MCP
settings from `.env` to `admin`.

```yaml
services:
  admin:
    environment:
      MCP_REMOTE_HMAC_KEY: ${MCP_REMOTE_HMAC_KEY:?set MCP_REMOTE_HMAC_KEY}
      MCP_REMOTE_CHATGPT_DCR: ${MCP_REMOTE_CHATGPT_DCR:-0}
      MCP_REMOTE_CLIENT_ID: ${MCP_REMOTE_CLIENT_ID:-}
      MCP_REMOTE_CLIENT_CALLBACK: ${MCP_REMOTE_CLIENT_CALLBACK:-}
```

Run this command from `examples/starter` in the v0.36.0 checkout. With the
default settings, it builds the `admin` image and starts `admin` and
`postgres`. The `postgres` service uses `postgres:17-alpine`.

```sh
GOADMIN_VERSION=v0.36.0 docker compose -f compose.yaml -f compose.remote.yaml up --build
```

For the [Dokploy source starter](#deploy-the-source-starter-on-dokploy), set the
same Remote MCP values in Environment. `compose.dokploy.yaml` already forwards
those values to `admin`.

### Verify Remote MCP discovery and consent

Query the deployed HTTPS origin before connecting a client.

```sh
origin=https://admin.example.com
curl -fsS "$origin/.well-known/oauth-protected-resource/mcp"
curl -fsS "$origin/.well-known/oauth-authorization-server/mcp/oauth"
curl -sS -o /dev/null -w '%{http_code}\n' \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  --data-binary '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' "$origin/mcp"
```

Expect the exact `$origin/mcp` resource, the `$origin/mcp/oauth` issuer and
`S256` in the issuer's `code_challenge_methods_supported`. The `tools/list`
POST returns `401` without an OAuth access token.

Create a draft you own in GoAdmin for a read-only smoke test. Connect the client
to `https://admin.example.com/mcp`, start OAuth and approve only **Read draft
product text**. In the client, list the allowed tools, then call
`get_draft_product` with the draft's `product_id`. The result includes its
name, description and revision. Revoke the connection from **Issued MCP
access** and verify the client loses access. The **Remote MCP setup** page
shows the address used by the client.

The consent screen lets you choose individual operations or use **Select all
in this group**. Review the selected permissions before submitting consent.

The access token lasts five minutes. If the client requests
`offline_access` and you allow it, the client can rotate the token until the
grant expires or is revoked. The grant lasts up to eight hours from consent.
For a native shift, request a code in the client and open
**Shift connection** from the same menu.

**Issued MCP access** lists the owner's active native and Remote connections
with their permitted operations and expiry. Revoke a connection from its row.
Templates are personal and scoped to native or Remote access. Applying a
template fills in the selection. The client still needs explicit consent.
Existing templates with no recorded transport remain in the native catalog.
[Catalog, consent and issued-access screenshots](../../docs/screenshots/v0.35.0/)
show these screens in both presentations.

A confirmed proposal carries a browser review URL. The original
administrator can open it in a fresh native login while the original OAuth
grant and current permissions still allow the action. Use the original grant
and request UUID to recover the proposal or its result. Stdio keeps its native session
binding. The [release record](../../docs/design-mcp-acceptance.md#deployment-and-publication)
tracks hosted client and published-consumer acceptance.

### Transfer a Remote MCP draft image through the starter

Set `ADMIN_MODULES=jobs,uploads,products,mcp-connections,product-draft-mcp,product-image-mcp,remote-mcp,product-image-remote-mcp`
and apply the starter migrations. The operator approves **Prepare a draft image
transfer** and **Attach a draft image** separately in Remote MCP consent.

1. The client calls `prepare_draft_product_image_upload` with a new request UUID,
   the draft ID and revision, the original file's MIME type, exact byte count as
   a decimal string, and SHA-256 as lowercase hexadecimal. A PNG or JPEG can
   be up to 5 MiB and 4,194,304 pixels. After an uncertain response, reuse the same inputs and UUID,
   or query `get_draft_product_image_upload_receipt` with that UUID.
2. Open the returned `handoff_path` on the starter origin, sign in as the grant
   owner, and choose the original image. The page resumes an interrupted upload
   while the intent is valid for up to 15 minutes. The server checks the signed
   browser proof, the original Remote grant, the current draft revision, and
   the file's SHA-256 before accepting it for GoUploads processing.
3. When the page reports **Image ready**, give its file ID to the client. The
   client invokes `attach_draft_product_image` with a separate request UUID,
   the current draft revision, and that file ID. Preview and publish the draft
   in the signed-in admin UI.

The handoff uses the starter's private local storage and a browser file picker.
The [synthetic probe](../../docs/design-mcp-acceptance.md#remote-mcp-client-compatibility)
records the separate ChatGPT native attachment test.

## Confirmed product withdrawal

Enable `ADMIN_MODULES=products,product-unpublish-mcp` and run the starter migration. The example requires a single starter process. Use the standard `goadmin-mcp -admin-url <origin> -resource-path /agent/product-unpublish` command. Install the matching client with `GOWORK=off go install github.com/assurrussa/goadmin/cmd/goadmin-mcp@v0.36.0`. The original `./cmd/product-unpublish-mcp` command still selects this action automatically. Use HTTPS for remote connections.

1. Before the first call, generate and save a lowercase UUID for this proposal. Call `propose_unpublish` with `request_id`, a decimal `product_id` string and a required `reason` of up to 500 Unicode characters. The first call returns a verification URL and a code.
2. In your native admin login, enter the code and select **Подключить**. You need the `products:unpublish` permission. The connection lasts up to 15 minutes. Repeat the same call to get the proposal's review URL.
3. Open that URL in the same login. Check the product name, ID, transition from published to draft and exact reason. **Снять с публикации** immediately changes the product and records the reason. To change the wording, choose **Отклонить** and have the client submit a new proposal with a fresh UUID.
4. Call `get_unpublish_request` with the original `request_id`. A successful receipt includes its product journal event ID. With `product-events` installed and `product_events:read` granted, the browser also links to the journal. If a response is lost, look up the same UUID. Once the server is reachable, a pending request can be reviewed again. A repeated proposal with a different product or reason is rejected.

Reapplying requires a new proposal after a change to the product, a rejection or expiry. On logout, connection revocation or a server restart, pending proposals from that connection can no longer be approved. An authorized operator can pair again to retrieve completed receipts, including after deletion of the product. The connection and the journal reader have separate pairing codes and permissions.

The upgrade imports earlier receipts into the common ledger. Existing pending
proposals expire because their grants belonged to the old process. The old
table is retained. Disable the write module before rolling back the application.

From `scripts/starter-smoke`, use Node.js 20 or newer to run `npm ci` and
`npx playwright install firefox`.
From the repository root, run the following with the starter's Go toolchain,
Python 3, Docker Compose, OpenSSL and NSS `certutil` available. Each run
creates a private starter, database, proxy, test CA and Firefox profiles
and removes them on exit.

```sh
python3 scripts/starter-smoke/confirmed-https.py --candidate
python3 scripts/starter-smoke/confirmed-https.py --candidate --sessions redis
python3 scripts/starter-smoke/confirmed-https.py --published v0.36.0 --draft-mcp
```

Published mode downloads dependencies from the public Go proxy into a fresh
cache, builds the starter and stdio client, and checks the resolved GoAdmin tag.
Set `QA_NATURAL_EXPIRY=1` to wait for the actual 15-minute grant deadline and
`QA_FIREFOX` for an existing Playwright Firefox executable. The default expiry
check advances only the isolated proposal's database deadline.
