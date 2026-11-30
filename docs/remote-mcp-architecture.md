# Remote MCP for GoAdmin v0.35.0

This decision covers the product implementation of MCP-04 and MCP-05. The
[client acceptance record](design-mcp-acceptance.md#remote-mcp-client-compatibility)
documents the HTTPS probe. The source candidate implements the opt-in issuer,
shared read and delegated operations, durable confirmed review, and the
starter's browser file transfer. External acceptance tracks a deployed build
of the combined candidate.

## Transport and authorization server

Remote MCP is an explicit host module. It serves Streamable HTTP over HTTPS
using the same Go SDK as stdio (`v1.8.0`). Use a stateless JSON transport for the
hosted ChatGPT profile, which negotiated MCP `2026-07-28`. Validate the Codex CLI
transport profile separately against the same product adapter. Transport
sessions carry no permission grants. When disabled, the module owns no routes
and requires no secrets or runtime infrastructure. Existing stdio pairing,
session binding and eight-hour limits remain in effect.

Use a separate opt-in OAuth authorization server backed by the host PostgreSQL
database and the existing GoAdmin login and consent. The first implementation
uses Fosite for the authorization-code, PKCE, token, refresh and revocation
protocol. Fosite `v0.49.0` is the tested compatibility baseline. Production
adoption requires dependency and integration checks. The module reserves its
resource and issuer endpoints in host assembly. An existing host route conflict
fails assembly. Use canonical operator-configured HTTPS URLs for the issuer and
the protected resource, independent of request forwarding headers.

An external issuer could own the OAuth protocol and persistence. Its integration
would need to bind a GoAdmin-approved grant to each access and refresh token and
to enforce that grant's revocation. No compatible issuer is provisioned for the
starter. AuthHub's current profile uses confidential OIDC clients with login
scopes. The documented Hydra OSS profile lacks OAuth resource indicators. These
do not satisfy the observed client and exact resource requirements. [Ory Hydra
OSS profile](https://www.ory.com/docs/guides/mcp/hydra-oauth-oss)

Serve protected-resource and authorization-server discovery. Require
authorization code with PKCE S256, exact client and redirect binding, and the
resource identifier on authorization and token requests. The verified ChatGPT
profile uses dynamic public-client registration with a per-connection callback.
Enable it explicitly for the documented ChatGPT HTTPS callback pattern. The
verified Codex profile uses a pre-registered public client and its allowed
loopback callback. This profile has no CIMD or arbitrary redirect discovery.
Dynamic registration is bounded by issuer and resource. Repeating a request
for the exact callback returns its existing public client. An unclaimed
registration with no live credentials or grant can be collected after 24 hours.
Use the authorization server's token verifier for bearer authentication and
enforce exact issuer and resource audience at GoAdmin's MCP boundary.
[Resource indicators](https://www.rfc-editor.org/rfc/rfc8707) ·
[Protected resource metadata](https://www.rfc-editor.org/rfc/rfc9728) ·
[ChatGPT OAuth](https://developers.openai.com/plugins/build/auth)

## Consent, grants and operations

An authenticated administrator selects operations in GoAdmin consent. Reuse the
catalog and permission templates. Require the same-origin browser session and
CSRF checks and one pending authorization request. Applying a template provides
a selection. Submitting consent checks the current administrator and each
selected operation against the current catalog and permissions.

Store the issuer, resource, OAuth client, canonical subject, administrator ID,
selected operation versions and policy fingerprints, expiry and revocation in a
PostgreSQL grant. The default grant is eight hours. It survives ordinary browser
logout and web-process restart. Existing in-memory stdio grants keep their
lifecycle. For Remote MCP, access tokens are short-lived and refresh tokens
rotate within the grant lifetime. Expired or revoked grants deny refresh and
tool access. Check current membership, operation permissions and pinned policy
before listing schemas or invoking a tool. The receive path cannot use an
existing SSO, browser or stdio credential as an OAuth bearer.

Keep raw codes and bearer tokens out of persisted state, logs and URLs other
than the standard OAuth redirect code. Persist code consumption and PKCE state
together. Apply refresh rotation and token-family revocation atomically. A
transaction must include validation that changes storage, including the Fosite
PKCE path, and commit before returning new credentials. Test replay separately
from transient failures so rollback preserves the intended revocation and
single-use behavior. [OAuth security BCP](https://www.rfc-editor.org/info/rfc9700)

Use the same domain handler, admission checks, policies, audit and UUID receipts
for both MCP transports. Recheck Remote grants during mutation admission after
any wait for a competing UUID execution. A confirmed Remote mutation needs a
durable binding from the OAuth grant to the canonical owner and review request.
A fresh login by that same owner can resume review. Current role, owner and
grant checks still apply. Remote reviews and terminal receipts use the
original grant. The previous binary rejects Remote review receipts, while
their original UUIDs stay reserved. Keep the initial supported profile to one
active web process pending separate replica and transaction-boundary
validation.

## Remote file delivery

Keep GoUploads responsible for byte ingestion and finalization. Grant upload and
attachment permissions independently of draft edits. The MCP upload operation
issues a scoped, expiring capability for one owner, object and allowed file
class. The signed-in owner sends bytes through a same-origin browser TUS
handoff. Each request checks the draft revision, original grant and current
permissions. The browser displays the upload state and finalized file ID.
GoUploads persists the file identity and provenance. A separately authorized
attach operation checks those values, ownership and the current draft. A retry
must not duplicate the file, attach or product receipt.

ChatGPT native file input is an optional host adapter. The compatibility probe
successfully downloaded the original PNG from observed regional Azure Blob
origins. Documented `download_url` fields leave the origin unspecified. A
production adapter needs an explicit trusted source policy, bounded HTTPS
retrieval and the same content validation and grant checks as uploads. Use the
scoped browser upload when a source cannot pass that policy. The client never
receives S3 credentials or a staging key with public access. Verify both a
user attachment and a client-generated file in the selected clients and record
the digest after GoUploads finalization and after attachment.
[ChatGPT file inputs](https://developers.openai.com/plugins/reference#define-file-inputs)

## Acceptance

The PostgreSQL integration suite exercises the native browser session and CSRF,
consent, PKCE exchange, Remote read, logout, refresh rotation and revocation
through the assembled GoAdmin routes. It rejects a different issuer Host, an
unknown client, an unregistered callback and stale consent. This check uses a
synthetic local host.

Test exact client, redirect, issuer and audience, expiry, refresh rotation,
revocation, changed roles, restart and disabled routes. Include repeat and
interrupted uploads, denied MIME and size, and a different owner or draft.
Exercise the same catalog and operations with stdio and Remote MCP. Run both
real clients on the deployed starter through HTTPS and record the exact build
and storage mode. The synthetic probe establishes protocol compatibility.
Release acceptance requires the product workflow and the published consumer
checks in [RELEASING](../RELEASING.md#v0350-design-and-mcp-candidate).
