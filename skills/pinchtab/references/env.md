# PinchTab Environment Variables

This reference is intentionally narrow.

For agent workflows, most runtime behavior should be configured through `config.json` or the `pinchtab config` commands, not environment variables.

## Agent-relevant variables

| Var | Typical use | Notes |
|---|---|---|
| `PINCHTAB_TOKEN` | Authenticate CLI or MCP requests to a protected server | Sent as `Authorization: Bearer ...` |
| `PINCHTAB_CONFIG` | Override the config file path | Prefer this over ad hoc env overrides when automating |
| `BROWSER_WORKSPACE_TOKEN` | Credential for an authorized profile/Workspace pair | Sent as `Authorization: Workspace ...`; takes precedence over `PINCHTAB_TOKEN` |
| `PINCHTAB_AGENT_TOKEN` | Legacy Workspace credential input alias | New workflows use `BROWSER_WORKSPACE_TOKEN`; the current client sends the `Workspace` scheme |
| `PINCHTAB_SESSION` | Legacy Workspace credential input alias | New workflows use `BROWSER_WORKSPACE_TOKEN`; the current client sends the `Workspace` scheme |
| `PINCHTAB_SERVER` | Same as `--server` | Targets that server instead of auto-starting a local one |
| `PINCHTAB_AGENT_ID` | Same as `--agent-id` | Records caller identity in activity |
| `PINCHTAB_HINTS` | `off` silences CLI advisory hints | |

## Targeting remote servers

Use the `--server` CLI flag instead of environment variables, and pair it with that host's credential — the CLI never sends the local config's `server.token` to a remote host, so without `PINCHTAB_TOKEN` (or `BROWSER_WORKSPACE_TOKEN`) it exits with an error:

```bash
PINCHTAB_TOKEN=<that-host-token> pinchtab --server http://192.168.1.50:9867 snap
PINCHTAB_TOKEN=<that-host-token> pinchtab --server https://pinchtab.com snap
```

There is deliberately no `--token` flag: a credential in argv is visible to every user on the host via the process list and lands in shell history, so the env-var form is the supported pairing.

## What is intentionally not listed

- Browser tuning should generally live in `config.json`, not in ad hoc env vars.
- Internal process wiring and inherited env passthrough are implementation details, not part of the skill contract.

## Recommended default

For authorized Workspace browser work, use the credential supplied for the exact `[profileId, workspaceId]`:

```bash
BROWSER_WORKSPACE_TOKEN=<issued-token>
```

For multi-step flows on the same tab, run `pinchtab nav URL` once and then use
unscoped commands. PinchTab remembers the current tab automatically. Use
`--tab <id>` only when you need to target a specific tab explicitly.

For privileged setup before Workspace authentication, use the server credential only when authorized:

```bash
PINCHTAB_TOKEN=<server-token>
```

Register with `POST /profiles/{profileId}/workspaces` and a `workspaceId`, then issue a credential with `POST /profiles/{profileId}/workspaces/{workspaceId}/credentials`. URL-encode each ID as a path segment. Multiple credentials for the exact `[profileId, workspaceId]` share tabs and the current tab; `credentialId` is not ownership. In DSH the Workspace ID is the exact trusted `agent.session.id`, not the executor Agent ID.

A Workspace credential cannot use admin routes (`/instances*`, `/profiles*`, config): perform authorized instance/profile setup, Workspace registration and credential issuance with `PINCHTAB_TOKEN` before exporting `BROWSER_WORKSPACE_TOKEN`. Workspace authentication exists on `pinchtab server`, not a standalone `pinchtab bridge`.

Legacy `/profiles/{profileId}/agents` routes and `/agent/me`, CLI `agent` / `--agent-id`, token environment aliases and HTTP `Agent` / `Session` schemes remain compatibility inputs. Primary routes use `/workspaces` and `/workspace/me`; primary clients emit `Authorization: Workspace`. Conflicting nonempty environment credential aliases are rejected rather than selected silently.

Configure `workspaces.enabled` and `workspaces.mode` (`off` / `preferred`). Each supplied field takes precedence over legacy `agents`, then `sessions.agent`; invalid explicit values are rejected. Legacy session timeout fields are rollback data only, not a Workspace expiry, renewal or ownership policy.

Everything else should be handled through config, profiles, instances, and the `--server` flag.
