# PinchTab Environment Variables

This reference is intentionally narrow.

For agent workflows, most runtime behavior should be configured through `config.json` or the `pinchtab config` commands, not environment variables.

## Agent-relevant variables

| Var | Typical use | Notes |
|---|---|---|
| `PINCHTAB_TOKEN` | Authenticate CLI or MCP requests to a protected server | Sent as `Authorization: Bearer ...` |
| `PINCHTAB_CONFIG` | Override the config file path | Prefer this over ad hoc env overrides when automating |
| `PINCHTAB_AGENT_TOKEN` | Profile agent credential | Sent as `Authorization: Agent ...`; takes precedence over `PINCHTAB_TOKEN` |
| `PINCHTAB_SERVER` | Same as `--server` | Targets that server instead of auto-starting a local one |
| `PINCHTAB_AGENT_ID` | Same as `--agent-id` | Records caller identity in activity |
| `PINCHTAB_HINTS` | `off` silences CLI advisory hints | |

## Targeting remote servers

Use the `--server` CLI flag instead of environment variables, and pair it with that host's credential — the CLI never sends the local config's `server.token` to a remote host, so without `PINCHTAB_TOKEN` (or `PINCHTAB_AGENT_TOKEN`) it exits with an error:

```bash
PINCHTAB_TOKEN=<that-host-token> pinchtab --server http://192.168.1.50:9867 snap
PINCHTAB_TOKEN=<that-host-token> pinchtab --server https://pinchtab.com snap
```

There is deliberately no `--token` flag: a credential in argv is visible to every user on the host via the process list and lands in shell history, so the env-var form is the supported pairing.

## What is intentionally not listed

- Browser tuning should generally live in `config.json`, not in ad hoc env vars.
- Internal process wiring and inherited env passthrough are implementation details, not part of the skill contract.

## Recommended default

For most agent tasks, the only variable you need is:

```bash
PINCHTAB_TOKEN=...
```

For multi-step flows on the same tab, run `pinchtab nav URL` once and then use
unscoped commands. PinchTab remembers the current tab automatically. Use
`--tab <id>` only when you need to target a specific tab explicitly.

For revocable authentication, use:

```bash
PINCHTAB_AGENT_TOKEN=ses_...
```

When `PINCHTAB_AGENT_TOKEN` is set, the CLI uses `Authorization: Agent <token>` instead of bearer auth. The credential can be revoked independently by an operator. `PINCHTAB_SESSION` remains a read fallback; if both variables are nonempty and differ, requests are rejected. The server accepts legacy `Session` headers; clients send `Agent` even for existing `ses_` tokens. Agent authentication failure never triggers bearer retry.

An agent credential cannot use admin routes (`/instances*`, `/profiles*`, config): use operator credentials for profile-agent registration, credential issuance, and revocation before exporting `PINCHTAB_AGENT_TOKEN`. Agent credentials exist only on `pinchtab server`, not on a standalone `pinchtab bridge`. They are durable without automatic expiry or grants; credentials for the same `(profileId, agentId)` share tabs, and revocation does not close tabs.

Everything else should be handled through config, profiles, instances, and the `--server` flag.
