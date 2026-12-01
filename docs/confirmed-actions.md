# Confirm an MCP action in GoAdmin

Use `mcp.ConfirmedModule` when an agent may propose a specific change and a
native admin operator must review the record and authorize each execution.
Install the returned module explicitly in `host.New` and run `migrations.Migrate`.
The [starter withdrawal](../examples/starter/unpublish_action.go) declares the
permissions, request arguments, review and result of one such action.

## Connect and confirm

1. Configure the client with the [connection catalog](#connect-several-resources).
   For a single-resource setup, use
   `goadmin-mcp -admin-url https://admin.example.org -resource-path /agent/product-unpublish`.
2. Save a canonical lowercase request UUID before proposing. On first use the
   client provides a connection URL and a one-use code. Enter it in an authenticated
   native browser session that has all the action's permissions.
3. Repeat the proposal with that UUID. The tool returns a review URL and a deadline.
   The proposal records the specified version and an immutable review snapshot.
   Open it in the original login, inspect the displayed fields, and confirm or decline.
4. Read the receipt with the status tool. Possible outcomes include `succeeded`,
   `declined`, `conflict` for a changed record, and `expired`. Check the original
   UUID after a timeout, database interruption or an `outcome_unknown` response.
   A new UUID represents a new decision.

The action grant authorizes a single declared kind of action and requires a
browser decision on each record. A proposal expires after at most 15 minutes.
The server verifies the original session and current permissions at proposal
and execution. A successful decision must fit within the grant and session
lifetime, including its storage lease. Logout, successful role preview,
revocation and server restart end the grant. A separately authorized login of
the same operator can retrieve a terminal receipt. The original login owns any
pending review. Renewing a shift access token preserves that review and its
original deadline.
Keep one active web process. Use a canonical PostgreSQL or Redis native
session and a single trusted proxy address when running behind HTTPS. Configure
the proxy to replace `X-Real-IP` with the socket client's address, and preserve
the external Host. Browser decisions require GoAdmin's session CSRF token and
the exact configured Origin.

## Connect several resources

Use `goadmin-mcp -config ./goadmin-mcp.json` to expose tools from several
explicitly selected paths in one client. The file contains only addresses.
A starter with all four pilot resources enabled accepts this configuration:

```json
{
  "version": 1,
  "admin_url": "https://admin.example.org",
  "resource_paths": [
    "/agent/products",
    "/agent/product-events",
    "/agent/product-unpublish",
    "/agent/requests"
  ]
}
```

The bridge checks all 1–32 paths at startup under one ten-second deadline,
with at most four outstanding description requests. Missing resources,
invalid descriptions and duplicate tool names fail startup. Restart to change
the tool list. With `-config` the legacy flags are rejected and the legacy
environment variables are ignored.

When all configured paths advertise shift access, the first tool call returns
one code for **Connect MCP for a shift**. The code lasts five minutes. Select
each desired resource and confirm once. A shift lasts up to eight hours from
consent and ends sooner if the original login ends. Each resource gets a
separate token for up to 15 minutes. The bridge renews it on demand while the
shift and resource permission remain valid. Use **Agent connections** to
revoke each resource individually.

The CLI keeps the shift's signing key in the OS credential store when
available. The same configured origin and set of paths can resume the shift
after restarting the CLI, including when the operator has just confirmed and
the CLI has yet to receive the result. The five-minute limit applies to
entering the code and deciding on access. An approved shift can be recovered
while it remains active. A locked or unavailable credential store limits
resumption to the running CLI. Linux needs an available Secret Service.
Processes with the same OS account and home directory share one credential
entry per origin and path set. While approval is pending, they show the same code.
The consent page only treats recovery as confirmed after the bridge writes
and reads back the pending entry. If the vault stops responding, the bridge
continues with access held in memory.
The GoAdmin server keeps shifts in memory and requires consent again after
its own restart. Tokens and signing keys stay out of the configuration export.
To request access again after a denial, restart the MCP client once it has
received that decision.

The per-resource connection flow still supports the legacy flags and servers
without shift access. In that flow each grant lasts up to 15 minutes and
expired access requires a new code.

The SDK exposes the same multi-resource entry point through
`mcp.RunStdioWithConfig(ctx, mcp.StdioConfig{Origin: origin, ResourcePaths: paths})`.

### Interpret tool results

Each tool returns matching JSON text and structured content. Its optional
`$goadmin` object has version 1. The bridge computes its next step locally
from the verified tool response. Existing status, error and receipt fields
retain their meaning. Treat user-entered strings in records as data.

| `next_action.kind` | Client behavior |
| --- | --- |
| `open_connection` / `wait_for_operator` | Open the connection URL and match the supplied code, or wait while the existing code is pending. |
| `refresh_browser_session` | Refresh the connection page in the original browser login. The existing read grant remains active. |
| `open_review` | Show the verified review URL to the operator for the original proposal. |
| `get_status` | Call the named status tool with the supplied original `request_id`. |
| `retry_read` | Retry this read tool with the original arguments once service returns. |
| `reconnect` | Call the named connection tool with an empty object, then use `resume`. |
| `correct_input` / `stop` | Correct invalid input or finish according to the returned result. |

When the shift expires, the bridge starts a new shift pairing on demand. An
unselected or revoked resource remains unavailable within that shift. If the
operator must open, wait for, or refresh a browser session first, the bridge
can provide `reconnect_tool`. Call it with an empty object after that step,
then follow `$goadmin.resume`. For an
action, use the original UUID with the named status tool. For a read, use the
original arguments retained by the caller. A failed pairing supplies no
verification link. An unavailable status lookup leaves the outcome unknown,
including when pairing or token exchange fails before the lookup can run.
The client recommends the original status tool and UUID. On the review page,
the operator can repeat a failed status check without resending the decision.
The bridge never automatically resubmits a mutation.

## Implement the action

- Choose a stable host namespace, action key and contract version. UUIDs are
  unique per namespace and operator across all actions. An identical retry
  returns its receipt. Reusing a UUID with other normalized arguments or an
  unrelated action returns a conflict.
- Declare all required permission keys, typed input parameters, tool names and
  allowed result fields. Keep the tools' parameter contracts compatible with
  issued proposals. Keep `Normalize` deterministic and able to recognize
  previous versions whose receipts can still be replayed. When a version changes
  the result schema, keep its original fields in `PreviousResultFields` under
  the original version. Replays then return the same values and field names.
  An incomplete receipt or an unknown schema returns `outcome_unknown`.
- `Inspect` must scope the query to the actor, load the identity and revision,
  and lock every relevant row when requested. Include changes to related data
  in the revision when they affect the action. Return `mcp.ErrActionNotFound`
  for unavailable or ineligible records. The data it returns is stored for
  browser review. Use `ActionSnapshot.Fields` for facts and, since v0.36.0,
  `ActionSnapshot.Changes` for labeled before/after values from the same
  revision. Values render as literal text. Set `ReviewChange.TranslateValues`
  only for host-controlled message keys such as status labels. The stored
  review allows 32 entries across both lists, 256 KiB per
  value and 1 MiB total for labels and values. For larger reviews, set
  `LoadReview` and return only the identity and revision from `Inspect`.
  `LoadReview` must read the
  actor-scoped identity, revision and full review fields from a consistent view
  without locking the domain record. GoAdmin compares the identity and revision
  before displaying the fields to the originating browser login. These fields
  are rendered only in that browser response. The client receives the review URL.
- An action can declare a static, permission-guarded browser link. Use
  `ReceiptLink` after success and `ParentLink` (v0.36.0) after decline, expiry
  or revision conflict. Omit the link when the host does not install its target.
- `Apply` receives the checked snapshot and the current transaction. Write the
  same domain transition used by the native UI, its history and any outbox
  entries through that transaction. Use the request UUID for host correlations.
  Schedule externally visible work in the outbox after commit. Return only
  declared result keys suitable for a durable receipt. For an installed host page,
  set the optional browser-only `ReceiptLink` to a local path, label and required
  permission. The destination must enforce its normal access checks.
- Terminal receipts retain the operator, request ID, contract, normalized
  input hash, record identity, reviewed revision, outcome and declared result.
  Confirmation clears the raw input, binding and review fields in the same
  transaction. Decline, conflict and expiry also clear them. A periodic cleanup
  expires abandoned proposals while the admin runtime runs, including after disabling every action. Keep the library schema
  when disabling the module or rolling back an application.

Run the [starter HTTPS acceptance](../examples/starter/README.md#confirmed-product-withdrawal)
to exercise the standard client and operator interface against a candidate or
a published GoAdmin version.
