# Profile Workspaces and Credentials

A Workspace is identified by the immutable pair `(profileId, workspaceId)`. Credentials authenticate access to that Workspace; registering a Workspace does not issue a token. The executor Agent, host chat session and browser profile remain separate concepts.

## Configuration

`config.json` uses the root Workspace settings:

```json
{"workspaces":{"enabled":true,"mode":"preferred"}}
```

`workspaces.mode` accepts `off` and `preferred`. `off` and `enabled: false` disable Workspace authentication and management. `preferred` accepts Workspace credentials alongside server bearer authentication and dashboard cookies. `required` is not implemented and is rejected. Dashboard cookie settings remain under `sessions.dashboard`. Legacy `agents` and `sessions.agent` settings remain migration/rollback inputs. Saved TTL values do not enable active expiry.

## Identity and credential lifecycle

1. Register `POST /profiles/{profileId}/workspaces` with `{workspaceId,label?,browser?}`. This returns the identity, not a token.
2. Issue `POST /profiles/{profileId}/workspaces/{workspaceId}/credentials`. The response contains `credentialId`, `workspaceId`, `profileId`, `token`, `createdAt`, and `status`. Save the plaintext token now; it is returned only at issuance.
3. Authenticate with `Authorization: Workspace <token>`. Existing `ses_` token values and the legacy `Agent` and `Session` schemes remain compatibility inputs.
4. Revoke one credential through `POST /profiles/{profileId}/workspaces/{workspaceId}/credentials/{credentialId}/revoke`.

Credentials are durable and revocable. They have no automatic idle expiry, maximum lifetime, or capability grants. Multiple credentials for the same pair share the identity’s current tab and tabs. Revoking a credential invalidates that credential; it does not close tabs. Another valid credential for the pair continues using those tabs. There is no new Workspace TTL, exclusive reservation, lock or release/delete API.

## CLI

```bash
# Register the Workspace, then issue its first credential. Stdout contains only the token.
export BROWSER_WORKSPACE_TOKEN=$(pinchtab workspace create --workspace-id workspace-1 --profile-id profile-1)
pinchtab snap

# Inspect the identity authenticating this request, including credentialId.
pinchtab workspace info

# Operator commands: clear Workspace token inputs and use the server credential.
unset BROWSER_WORKSPACE_TOKEN PINCHTAB_AGENT_TOKEN PINCHTAB_SESSION
pinchtab workspace list --profile-id profile-1
pinchtab workspace info workspace-1 --profile-id profile-1
PINCHTAB_TOKEN=<operator-token> pinchtab workspace credentials workspace-1 --profile-id profile-1
pinchtab workspace credential workspace-1 --profile-id profile-1
pinchtab workspace revoke workspace-1 ses_credential_id --profile-id profile-1
```

`workspace create` requires `--workspace-id` and `--profile-id`; optional `--label` and `--browser` set identity metadata. `workspace credential` issues another credential for an existing identity. Both accept `--json` to print the full issuance response. `workspace credentials` performs one operator-authenticated GET and prints compact JSON containing the requested `profileId`, `workspaceId`, and only each credential's `credentialId` and `status`; it never prints tokens. It requires an explicit nonempty `PINCHTAB_TOKEN` and rejects nonempty Workspace token aliases before the request. CLI route components are URL-encoded.

CLI and native MCP use `BROWSER_WORKSPACE_TOKEN`. `PINCHTAB_AGENT_TOKEN` and `PINCHTAB_SESSION` remain legacy input aliases. Conflicting nonempty values are rejected before transmission; failed Workspace authentication is not retried with the server bearer token.

## API

| Method and path | Purpose |
| --- | --- |
| `POST /profiles/{profileId}/workspaces` | Register an identity without issuing a credential |
| `GET /profiles/{profileId}/workspaces` | List unique identities in one profile |
| `GET /profiles/{profileId}/workspaces/{workspaceId}` | Inspect one identity |
| `POST /profiles/{profileId}/workspaces/{workspaceId}/credentials` | Issue a credential |
| `GET /profiles/{profileId}/workspaces/{workspaceId}/credentials` | List credentials without plaintext tokens |
| `POST /profiles/{profileId}/workspaces/{workspaceId}/credentials/{credentialId}/revoke` | Revoke one credential |
| `GET /workspace/me` | Inspect the authenticated identity and its credentialId |

The old `/sessions` agent endpoints are removed. Browser saved-state sessions and dashboard login sessions are separate concepts and are unchanged. The `/profiles/{profileId}/agents` route family, `agentId` wire field and `/agent/me` remain compatibility adapters to the same Workspace model. The `agent` CLI command and `workspace create --agent-id` are aliases; conflicting primary and legacy owner arguments are rejected.

## Security

Tokens are persisted as SHA-256 hashes, not plaintext. Workspace credentials are for trusted automation in controlled environments, not hostile multi-tenant isolation. Workspace callers cannot administer profiles, instances, configuration, dashboard data, or other Workspaces. Server-level security switches still apply to automation routes; credentials do not enable disabled capabilities. Registration, identity inspection/listing, and credential issuance require operator authority; `/workspace/me` requires Workspace authentication. Revocation also requires operator authority; a Workspace credential cannot revoke itself.

Use separate service and network boundaries for untrusted automation. See [API endpoints](../endpoints.md#profile-workspaces-and-credentials) and [security guidance](../guides/security.md#credential-issuance-and-authentication).
