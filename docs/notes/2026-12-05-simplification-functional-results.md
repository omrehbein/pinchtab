# PinchTab simplification: functional evidence (candidate)

## Identity and configuration
- Candidate commit: `16f0b55fe9fb8492f7b12a9b584a6a6de56fc198`; branch `refactor/simplify-instance-forwarding-release`. Local Windows executable SHA-256: `6EF27AE442637B070D697D915B6D1024F519E4FEE72719E52DCE8B89BF5088EC`; its `--version` says `pinchtab dev`, not a release asset. VERSION: `0.15.9`.
- Dates: 2026-12-05 Etc/GMT+3. Suite timestamps below are UTC. Standard `PINCHTAB_CONFIG=tests/e2e/config/pinchtab.json`, SHA-256 `D4B217C77B8DCB128528EA35EA18722959DDC6DB485089040CD0CE59223E64F1`, `GOPROXY=off`, `GOTOOLCHAIN=local`. Synthetic Docker fixtures; no human profiles.
- Expected: preserve HTTP, WebSocket, browser, activity, auth, session and MCP behavior while consolidating forwarding in the standard reverse proxy.

## Procedure and results
| Step | Action | Expected | Observed and evidence | Status |
|---|---|---|---|---|
| 1 | `go run ./tests/tools/runner e2e --suite basic` | All core API/CLI/infra cases pass | API 232/232, CLI 163/163, infra 106/106; zero failures (`tests/e2e/results/summary-api.txt`, `summary-cli.txt`, `summary-infra.txt`, timestamps 2026-12-06T01:28:41Z–01:30:26Z). Ran after final transport corrections. | PASS |
| 2 | `go run ./tests/tools/runner e2e --suite extended`, followed by isolated `--suite api --filter dialog-guard-basic --logs show` | Extended cases pass | Final-source API 402/403 (one dialog-guard batch returned HTTP 000 at 10s), CLI 279/279, infra 254/254 at 2026-12-06T03:25:39Z–03:30:38Z. The same three dialog-guard API cases passed 3/3 in isolation at 03:31:31Z, with no source changes; intermittent full-suite failure remains unqualified. An earlier candidate run passed API 403/403, CLI 279/279, infra 254/254, but does not qualify final source. | PARTIAL (intermittent dialog guard failure) |
| 3 | Existing plugin and smoke suites | All scenarios pass | Plugin 20/20, API smoke 18/18, CLI smoke 4/4, infra smoke 17/17, plugin smoke 5/5; orchestrator 3/3, security 2/2, lifecycle 9/9. Historical candidate runs, not final source. | PARTIAL |
| 4 | `go run ./tests/tools/runner e2e --suite smoke` with Git Bash first in `PATH` and `MSYS_NO_PATHCONV=1`; focused `--filter docker --logs show` | All container cases pass | API smoke 18/18, CLI smoke 4/4, infra smoke 17/17, plugin smoke 5/5 at 2026-12-06T03:13:10Z–03:14:32Z. Focused Docker smoke 6/6 at 2026-12-06T03:16:25Z. Port conflict returned HTTP 409 and its detailed response; Windows `docker cp` failed with `invalid output path: directory "C:\tmp" does not exist`, so the script now captures stdout. Earlier full runs failed at bootstrap before isolated success, and MCP tools/list falsely reported zero tools because host `python3` was absent; Node parsing passed. Generated evidence: `tests/e2e/results/summary-{api,cli,infra,plugin,docker}-smoke.txt`. | PASS for current smoke source; prior bootstrap flakiness noted |
| 5 | `go build ./...`, `go test -run ^$` for affected packages, `git diff --check HEAD` | Compile and whitespace clean | Exit 0; eight affected packages report `[no tests to run]`. Local unit tests intentionally not executed. | PASS for compilation only |
| 6 | Real MCP stdio and published artifact | Inputs compatible; release binary matches source and checksums | Docker MCP smoke passed `initialize`, `tools/list` (47 tools), `pinchtab_health`, auto-start and navigation in the release image; input aliases/coercion remain unqualified, and no published candidate exists yet. SDK schema adoption deferred. | PARTIAL |

## F01–F17 acceptance matrix
Aggregate suite passes show broad coverage, not each precise boundary. Status below does not extrapolate unobserved requirements.
| ID | Status | Evidence gap |
|---|---|---|
| F01 routes/addressing | PARTIAL | Individual strategy and no-instance traces not correlated. |
| F02 request fidelity | PARTIAL | Duplicate encoded query, body hash and malformed query side-effect evidence missing. |
| F03 response fidelity | PARTIAL | Exact 64 KiB threshold and interrupted body not individually proven. |
| F04 credentials/metadata | PARTIAL | Distinct tokens and injected sensitive headers not traced at backend. |
| F05 traceability/failures | PARTIAL | Cross-process request ID and activity/failure correlation missing. |
| F06 activity/tab state | PARTIAL | State linkage not individually correlated. |
| F07 redirect/target policy | NOT RUN | Allowed/forbidden redirect and direct-target side effects not recorded. |
| F08 deadline/cancellation | NOT RUN | 135-second timeout/cancellation and stream duration not timed. |
| F09 WebSocket/screencast | PARTIAL | Two-way frame fidelity, closure and invalid upgrade not individually recorded. |
| F10 live stream revocation | PARTIAL | Active SSE/WS expiry and credential revocation not timed. |
| F11 concurrent isolation | PARTIAL | Distinct session concurrent request/stream failures not correlated. |
| F12 recovery/strategies | PARTIAL | Owned backend stop and state-preserving restart not individually traced. |
| F13 MCP contract | PARTIAL | Real Docker stdio initialize, tools/list (47), health, auto-start and navigate passed; canonical/aliases/coercion/invalid arguments not individually qualified. |
| F14 configuration | PARTIAL | Legacy and persisted false/zero/null not individually evidenced. |
| F15 sessions/grants/persistence | PARTIAL | Elevation, revocation and restart persistence not individually correlated. |
| F16 product surface | PARTIAL | UI/MCP/download/screencast candidate-specific results incomplete. |
| F17 published artifact | NOT RUN | Fork release source SHA, assets, checksums and executable behavior pending. |

## Exit and preservation
Overall NOT COMPLETE: no local unit tests were run or added. Windows Docker response transfer and MCP host JSON parsing are fixed and their focused Docker smoke is 6/6; an earlier full smoke run failed intermittently at bootstrap, then isolated bootstrap passed without product changes. Final-source extended API was 402/403 due to a dialog guard HTTP 000 timeout; isolated dialog guard passed 3/3. The existing DSH application, unrelated worktree edits, human sessions and profiles remained untouched. Raw generated results remain ignored under `tests/e2e/results`. Missing F01–F17 scenario and published-artifact evidence cannot be reported as PASS.
