# Browser Workspace Identity

PinchTab offers three levels of automation attribution, from simple to fully managed. Pick the one that fits your setup.

## Server Token

Every PinchTab server has a bearer token configured in `server.token`. This is the baseline authentication method — it proves the caller is authorized to use the server, but says nothing about *which* agent is making the request.

The CLI reads it from the local config automatically. To supply it explicitly (for example against another server), use the environment variable — there is no `--token` flag:

```bash
export PINCHTAB_TOKEN=your-server-token
pinchtab nav https://example.com
```

**When to use:** Local automation that does not need named run attribution.

**Limitation:** All requests appear under the same activity source.

## Legacy Agent ID Attribution

The existing `--agent-id`, `PINCHTAB_AGENT_ID` and `X-Agent-Id` inputs retain legacy activity attribution. They are not Workspace credentials and do not replace an authenticated `(profileId, workspaceId)` pair. The executor Agent remains a separate host concept.

```bash
pinchtab --agent-id bosch nav https://example.com
```

Or via environment variable:

```bash
export PINCHTAB_AGENT_ID=bosch
pinchtab nav https://example.com
```

The `X-Agent-Id` header is sent with every request. No server-side setup required — any string works.

PinchTab keeps the current browser tab for multi-step flows, so `tabId` may be omitted after navigation. Use an agent ID only for activity attribution.

**When to use:** Named automation runs that need activity attribution.

**Limitation:** No revocation, no idle tracking, no labels. The agent ID is self-declared — any caller can claim any identity.

## Registered Workspaces and Credentials

A Workspace is identified by the immutable pair `(profileId, workspaceId)` within a browser profile. Credentials authenticate access; they are not ownership identities or browser sessions. A real executor Agent, its host chat session, the browser profile and the Workspace remain distinct. Use this API only on trusted, controlled servers. Workspace credentials cannot manage profiles, instances, credentials, dashboard settings, or configuration, and are not a multi-tenant isolation boundary.

### Enable Workspaces

Set `workspaces.enabled: true` and `workspaces.mode: "preferred"` in your configuration. Mode `off` disables Workspace authentication; `required` is not implemented and is refused at configuration load. Dashboard login sessions remain under `sessions.dashboard`. Workspaces have no automatic expiry, exclusive reservation or release/delete API. Credentials have no idle expiry, maximum lifetime or capability grants.

### Register an Identity

Send `POST /profiles/{profileId}/workspaces` with server bearer authentication and JSON `{"workspaceId":"bosch","label":"research task","browser":"chrome"}`. Encode each profile and Workspace path component. Registration returns `profileId, workspaceId, label, browser, createdAt, status`, never a token. Re-registering the same pair returns the existing identity.

- `GET /profiles/{profileId}/workspaces` lists unique registered identities.
- `GET /profiles/{profileId}/workspaces/{workspaceId}` returns one identity.

### Issue and Use a Credential

Send `POST /profiles/{profileId}/workspaces/{workspaceId}/credentials` with server bearer authentication. The response contains `credentialId, workspaceId, profileId, token, createdAt, status`. Store the token securely: it is returned once, and the server persists only its hash. Never expose it through activity telemetry or logs.

Use `Authorization: Workspace <token>` for HTTP automation requests, or set `BROWSER_WORKSPACE_TOKEN` for the CLI. `GET /workspace/me` returns the authenticated Workspace and credential ID without its token. The identity takes precedence over self-declared `X-Agent-Id` attribution.

Current-tab ownership belongs to `[profileId, workspaceId]`. Multiple credentials for the same pair share browser tabs and the current tab. A different Workspace in the same profile has distinct ownership. Revoking a credential does not create a Workspace, transfer ownership or close its tabs.

### Revoke a Credential

Send `POST /profiles/{profileId}/workspaces/{workspaceId}/credentials/{credentialId}/revoke` with server bearer authentication. Revocation affects that credential, not the Workspace or other credentials.

### Compatibility

The `/profiles/{profileId}/agents` route family, `agentId` wire field, `/agent/me`, `Authorization: Agent <token>`, `Authorization: Session <token>`, `PINCHTAB_AGENT_TOKEN` and `PINCHTAB_SESSION` remain compatibility adapters. New integrations use Workspace routes, `workspaceId`, Workspace authentication and `BROWSER_WORKSPACE_TOKEN`. Conflicting nonempty token environment aliases are rejected before transmission. The `agent` CLI command and `workspace create --agent-id` remain aliases; conflicting `--workspace-id` and `--agent-id` values are rejected. Legacy `agents` and `sessions.agent` configuration is migration/rollback input, not another ownership model. Saved TTL fields do not enable active expiry. Browser sessions, dashboard login sessions and activity grouping retain their session terminology; `/api/agents` remains a legacy activity-attribution surface.

## Choosing the Right Level

| Scenario | Recommendation |
|----------|----------------|
| Local automation | Server token is enough |
| Named automation runs | Add `--agent-id` or `PINCHTAB_AGENT_ID` |
| Revocable automation credentials | Register a profile Workspace and issue a credential |
| Untrusted automation | Deploy a separate PinchTab service boundary |
