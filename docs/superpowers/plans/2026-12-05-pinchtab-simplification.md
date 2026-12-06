# PinchTab End-to-End Simplification Implementation Plan

> **Execution status:** planning only. This document does not report implementation, passing functional tests, or a published release. Use the local `executing-plans` skill when implementation is requested. Track the checkboxes against actual evidence.

**Goal:** remove unused capabilities and duplicated transport mechanics, preserve live product outcomes, and deliver a functionally verified GitHub Release in `omrehbein/pinchtab` without creating new unit tests.

**Architecture:** keep instance selection and credentials in orchestration, authorization in the existing application boundary, and HTTP/WebSocket transport in a small adapter over Go's `httputil.ReverseProxy`. Apply SOLID through focused responsibilities and narrow dependencies; apply DDD through existing product language and ownership, not new layers, repositories, aggregates, or frameworks.

**Technology:** existing Go toolchain, standard `net/http`, `net/http/httputil`, installed `mcp-go v1.0.0`, existing E2E runner, PinchTab browser tools, IntelliJ/Serena, and existing GitHub Actions fork-release workflow.

## 1. Evidence and objective boundaries

- Baseline inspected: `main` at `7f00f249aa3ad62a505ced33b9a2adc6a06688d4`. Revalidate at implementation start; do not overwrite newer work.
- Decision source: [critical analysis](<../../notes/2026-12-05-revisao-critica-simplificacao.md>). The [initial analysis](<../../notes/2026-12-05-analise-impacto-simplificacao.md>) remains comparative background, not the current recommendation.
- Verified destination: `origin=https://github.com/omrehbein/pinchtab.git`. [VERSION](<../../../VERSION>) currently contains `0.15.8`; [v0.15.8](<https://github.com/omrehbein/pinchtab/releases/tag/v0.15.8>) is already published. Initial target: `0.15.9`, subject to the deterministic collision rule in section 9.
- “Deploy to GitHub” means publishing this fork's GitHub Release and verifying downloaded binaries. It does not mean deploying a hosted service, publishing upstream, publishing npm/Homebrew/Docker Hub, or updating the active DSH installation.
- No speculative line-savings target. Record production and test deltas separately and demonstrate that the old transport owner disappeared. Added adaptation must not reproduce the removed engine.
- No new unit tests, unit-test files, table entries, or subtests. Do not relocate new unit coverage into an existing file. Existing tests may be removed, consolidated, or adjusted only for retained product outcomes. New functional scenarios are permitted and must exercise the real candidate through public boundaries.
- Do not execute local unit suites. Preserve existing mandatory CI, including its current unit tests; the user prohibited creating new unit tests, not disabling CI. Do not weaken checks, use `continue-on-error`, or accept unexplained skips.

## 2. Closed decision register

| Candidate | Decision for this delivery | Evidence-driven disposition |
|---|---|---|
| Orphan proxy registration and bridge methods | Remove after final reachability confirmation | Remove `RegisterDefaultProxyRoutes`, `DefaultProxyShorthands`, `ProxyToTab`, `ProxyWithTabID` and exclusive tests/helpers when no live entry exists. A test-only caller does not block removal. |
| Manual HTTP and WebSocket transport | Replace | One standard-library transport path, including direct screencast forwarding. No second legacy engine or migration flag. |
| Arbitrary request rewriting | Remove | Replace the mutable request callback with explicit outgoing headers. Do not retain URL/body/method/Host mutation just for tests. |
| Versioned configuration schema lookup with an empty catalog | Remove | Use the current `ConfigSchemaURL`; remove the unused catalog, resolver/comparison machinery and exclusive tests after confirming the catalog is still empty. |
| `sessionRequestAllowed` and `typedArgsOf` | Remove if still test-only | Active authorization remains `sessionRequestRefusal`. Do not change authorization decisions. |
| SDK input validation | Bounded compatibility qualification, then one owner | Section 6 provides an automatic adopt/retain decision. A failed qualification leaves the current production validator intact; it does not justify two validators or an API break. |
| Koanf and configuration accessor rewrite | Excluded | No demonstrated net simplification; no second map, reflection framework, or generator. |
| SCS and session replacement | Excluded | Preserve elevation, credential invalidation, activity-touch semantics, snapshots and agent sessions. |
| JSON representation consolidation and `browser.provider` write fidelity | Excluded from mutation | Omitted/false/zero and persisted/effective distinctions are not fully resolved. Keep current rejection of unsupported provider values. Do not silently drop inputs. |
| Legacy configuration conversion | Retain | Active compatibility path, unknown installed consumers. No breaking removal in a patch release. |
| Shared snapshot writer | Excluded | Windows rename behavior, ordering and failure semantics are not yet proven equivalent. No storage abstraction added. |
| Deriving all grants from route catalog | Excluded | Catalog lacks the complete administrative/session policy. No second permission table. |
| AttemptLimiter, deepMerge, always-on, scheduler, browser stack | Retain | Product semantics or already reused libraries; no demonstrated replacement gain. |
| `gobwas/ws` dependency | Retain | Still used outside the removed proxy engine. Remove imports from changed files only. |

These exclusions are deliberate scope decisions, not unfinished mandatory work. Document qualification outcomes and newly discovered live consumers. Do not silently retain dead code, expand the project, or claim an unqualified candidate was implemented.

## 3. Execution authority and continuity

This turn produces only the plan. A subsequent direct instruction to execute this entire plan supplies task authorization for its named reversible local changes, functional runs, branch/worktree creation, commits, push to this fork, pull request, merge after required checks, workflow dispatch, release publication, and verification. Do not ask separately for each file, batch, test run, repair, commit, continuation, or already-covered publication step.

The executor must continue through implementation, review repairs, functional evidence, CI, merge, release and artifact verification. A plan is not permission to bypass platform approvals, repository protection, channel policy, MFA, unavailable credentials, or effects outside this fork. A genuine mandatory approval stops only the dependent operation. Resolve recoverable environment problems automatically within scope; never fabricate credentials or disable protection. Do not request permission merely because the next planned phase begins.

Preserve the active DSH instance and its browser, all unrelated containers/processes, human sessions, existing releases, and unrelated worktree changes. No force-push, existing-tag replacement, destructive reset, automatic stash, unrelated cleanup, permanent integration, or third-party publication. Task-owned test files/processes may be cleaned up after evidence capture; human data may not.

## 4. Architecture and naming contract

### Ownership and SOLID

- **Single responsibility:** orchestration chooses the destination and instance token; middleware authorizes the caller; the proxy adapter forwards; existing activity handlers update the domain state. No authentication lookup inside a generic transport loop.
- **Open/closed:** use ReverseProxy's actual extension points. Do not invent a plugin system for hypothetical transports.
- **Liskov substitution:** preserve the public request/response contracts specified below. Do not call a behavior-changing rewrite “transparent”.
- **Interface segregation:** consume `http.RoundTripper` and `http.ResponseWriter`. No new multi-method gateway interface solely for mocking.
- **Dependency inversion:** product decisions supply destination/header data to the adapter. Domain packages must not depend on a second transport engine or test-only hook.
- **DDD:** retain Instance, Tab, BrowserSession, AgentSession, Grant and Activity meanings in their existing owners. HTTP is infrastructure, not a new domain aggregate. Browser sessions and agent sessions remain distinct. Capability is not the same as grant; GrantAll is not administrator access.

### Intended file and symbol map

| Existing/new path | Intended responsibility and naming |
|---|---|
| [internal/proxy/proxy.go](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy.go>) → `internal/proxy/instance_forwarder.go` | Replace transport implementation; `ForwardToInstance(w http.ResponseWriter, request *http.Request, targetURL *url.URL, options InstanceForwardOptions)` becomes the internal entry point. |
| [internal/proxy/proxy_ws.go](<https://github.com/omrehbein/pinchtab/blob/7f00f249aa3ad62a505ced33b9a2adc6a06688d4/internal/proxy/proxy_ws.go>) | Remove after both normal upgrades and screencast use the same adapter. |
| `internal/proxy/instance_forwarder.go` | `InstanceForwardOptions` contains only live dependencies: `Transport http.RoundTripper`, `AllowedURL func(*url.URL) bool`, `RequestHeaders http.Header`, `OnResponseHeaders func(*http.Request, *http.Response)` and `OnResponseBody func(*http.Request, []byte)`. Remove any unused member discovered during wiring. |
| [internal/orchestrator/proxy.go](<../../../internal/orchestrator/proxy.go>) | Build trusted headers once and supply the selected target. Keep cache invalidation and activity/session linkage here. Use `instanceURL`, `instanceToken`, `outgoingHeaders` and `responseBody` rather than ambiguous `data`/`manager2` names. |
| [internal/httpx/proxyheaders.go](<../../../internal/httpx/proxyheaders.go>) | Retain shared header policy used by active paths; do not duplicate it in a new utility package. |
| [internal/server/helpers.go](<../../../internal/server/helpers.go>), [internal/instance/bridge_client.go](<../../../internal/instance/bridge_client.go>) | Remove confirmed orphan symbols only; preserve unrelated helpers and typed bridge operations. |
| [internal/config/config_file.go](<../../../internal/config/config_file.go>) | Simplify schema URL selection in place; no new configuration service. |
| [internal/mcp/server.go](<../../../internal/mcp/server.go>), [internal/mcp/tools.go](<../../../internal/mcp/tools.go>), [internal/mcp/handlers.go](<../../../internal/mcp/handlers.go>), [internal/mcp/argcheck.go](<../../../internal/mcp/argcheck.go>) | Conditional SDK ownership migration only after section 6 qualification. Prefer `validateToolSchemas` for registration validation and `normalizeCompatibleToolArguments` only when a verified pre-validation hook is necessary and smaller. |
| [internal/handlers/middleware_session_grants.go](<../../../internal/handlers/middleware_session_grants.go>) | Remove test-only boolean wrapper; preserve refusal detail and active authorization semantics. |

Go has structs, functions, interfaces and methods rather than Java-style classes. Names must describe responsibility and purpose at the package's level; avoid needless prefixes on idiomatic receiver names. Do not rename unrelated identifiers, create `Base`/`Abstract`/`Common` services, or retain compatibility wrappers for internal symbols merely to avoid updating callers.

### Explicit transport decisions

1. Use `ReverseProxy.Rewrite`, not Director. Assign the already-resolved final URL exactly once; do not join its path/query with the request a second time. Set outgoing Host from the selected target. Preserve valid duplicate/encoded query values; reject malformed query input clearly rather than forwarding an ambiguous interpretation.
2. Remove incoming client credentials and untrusted forwarding/internal metadata before applying trusted request ID, activity metadata and selected-instance authorization. No intermediary WebSocket authorization header. Preserve only justified Origin/User-Agent behavior from the real handshake contract.
3. Validate the actual final target before sending. No callback may replace the URL afterwards. Return backend 3xx responses without following redirects; this is an intentional externally visible transport correction and must appear in the release notes and functional matrix.
4. Finite HTTP retains the existing 135-second total budget using request-context cancellation, not just a response-header timeout. SSE and authorized WebSocket streams remain open until caller cancellation, session revocation, upstream closure or their existing stream-specific policy. Do not impose the finite response deadline on these streams. Discover SSE routes from actual registrations before implementation; do not guess from a path substring alone.
5. Allow WebSocket upgrades only; reject unsupported upgrade protocols. Let ReverseProxy own the handshake and bidirectional copying. Verify existing ResponseWriter wrappers expose the interfaces/context behavior needed by the standard library.
6. Preserve immediate streaming through the appropriate FlushInterval setting; no custom pump/flush goroutines. A truncated upstream response must not be reported as a successful complete payload.
7. In ModifyResponse, observe trusted metadata before removing internal headers from the public response. Preserve outer-chain headers without duplicates. Buffer only qualifying JSON up to the existing 64 KiB observation limit and restore exactly the bytes delivered. Larger and unknown-length responses stream; they must never be silently truncated to that limit.
8. Notify activity/cache handlers exactly once after a qualifying body was read successfully. Do not infer successful client delivery from this notification. Keep header-only enrichment for other responses.
9. Use the existing PinchTab error representation in ErrorHandler. Preserve useful failure metadata and request correlation. Do not expose tokens, internal addresses or raw transport errors in public output.
10. Reuse the existing shared transport; do not create a new connection pool per request. Keep the orchestrator's shared client for health/lifecycle operations that still use it.

## 5. Ordered implementation work

### Task 1 — Establish an isolated baseline

- [ ] Record current branch/HEAD, remote, uncommitted files, effective tools and running services. Bind IntelliJ and Serena to the exact implementation checkout and verify a narrow native semantic call.
- [ ] Verify configured GitHub publication and artifact-download capabilities before implementation, including repository access and branch protections. Recover supported bindings automatically. A missing external capability blocks delivery, not an invented fallback; surface the concrete requirement early.
- [ ] Create `refactor/simplify-instance-forwarding` in a task-owned worktree through authorized project tools. If the name exists, inspect ownership and reuse only the matching unfinished task; otherwise append a deterministic numeric suffix. Do not switch the dirty human worktree or stash its files.
- [ ] Preserve the current unrelated modifications to testing guides, run configurations and data. Reuse their effective contracts; do not commit their contents as this task's work. Carry only explicitly needed test setup into isolation with provenance and minimal attributable changes.
- [ ] Inventory callers through Serena and exact textual searches for reflective/generated registrations. Trace from actual server/strategy entry points, not from tests. If a presumed orphan has a real consumer, migrate that consumer and preserve its product result; do not blindly delete it.
- [ ] Create the functional scenario document `docs/testing/instance-forwarding-simplification.md` from the existing [scenario template](<../../../tests/e2e/TEST_TEMPLATE.md>). Prepare synthetic pages, JSON bodies, a controlled loopback upstream, and two isolated credentials/profiles. Do not add unit tests.
- [ ] Run a targeted baseline of the affected public flows before changes. Record intended changes separately from regressions and existing failures. No release can pass by inheriting an unexplained failing baseline.

**Deliverable:** exact candidate identity, reachability inventory and reproducible functional baseline; no ambiguity about data/process ownership.

### Task 2 — Remove unused code and exclusive tests

- [ ] Remove confirmed orphan registration/list/wrapper and bridge proxy methods, then remove their exclusive imports, helpers and test files. Do not delete mixed-purpose test files wholesale.
- [ ] Apply the [34-test classification and six adjacent cases](<../../notes/2026-12-05-revisao-critica-simplificacao.md#5-inventário-crítico-dos-testes-do-proxy>): eight strategy duplicates and their helpers leave; package tests tied to removed mechanics leave; live outcomes move to existing boundary coverage and the functional matrix, not newly invented unit functions.
- [ ] Update stale source-census exemptions in [bridge client authentication](<../../../internal/instance/bridge_client_auth_test.go>), [stream authorization](<../../../internal/handlers/middleware_stream_auth_test.go>) and [header naming](<../../../internal/api/types/headers_census_test.go>). Do not preserve dead production files to satisfy a census.
- [ ] Remove schema-version machinery only if the catalog is still empty. Keep the current schema URL and existing legacy conversion. Remove `typedArgsOf` and `sessionRequestAllowed` only after confirming test-only reachability.
- [ ] Inspect the resulting graph and diagnostics. Use build/type checking without running local unit tests; verify active strategy routes through functional requests.

**Deliverable:** dead capabilities are absent, not renamed or wrapped. Retained outcomes have an explicit functional scenario ID.

### Task 3 — Replace the transport, including screencast

- [ ] Implement the adapter and signatures in section 4. Route normal forwarding and the direct screencast entry through it.
- [ ] Replace RewriteRequest with trusted header data; eliminate generic body/Host/URL replacement and inbound-body markers. Apply propagation once in each active path.
- [ ] Preserve the defined timeout, redirect, query, error, response-body, request-ID, activity and authorization contracts. Avoid a second engine, compatibility shim, goroutine pump or independently maintained hop-by-hop list.
- [ ] Remove the manual WebSocket engine, its intermediary authorization header/setter and all exclusive mechanics. Keep shared authentication functions and `gobwas/ws` consumers outside this engine.
- [ ] Adjust only existing meaningful tests broken by the boundary change. Remove generic library-behavior and dead-API tests. No new test functions/subcases.
- [ ] Run the targeted functional matrix F01–F12. Diagnose and repair regressions at their responsible owner, then repeat affected scenarios and the relevant aggregate suite.

**Deliverable:** both HTTP and WebSocket use the standard library, with demonstrated live outcomes and no manual transport left behind.

### Task 4 — Qualify existing SDK validation without an API break

- [ ] Inventory every tool schema and handler, including RawInputSchema, required fields, extra properties, aliases, numeric strings, boolean strings and distinct selector/query/nodeId/coordinate targets.
- [ ] Execute protocol-level representative valid/invalid calls against the current candidate through a real MCP client. Calls directly into handlerMap do not qualify as boundary proof.
- [ ] Follow the deterministic decision in section 6. Do not release an unqualified “partially enabled” validator.
- [ ] Remove the confirmed test-only extractor regardless of SDK adoption. Remove nearest-name suggestion machinery only as part of an adopted replacement with clear field-specific errors, not as unrelated UX deterioration.
- [ ] Record chosen ownership and measured added/deleted code in the functional report. If SDK adoption is retained as excluded, explain the concrete unsupported compatibility case, not a speculative risk.

**Deliverable:** one validated owner, no silent compatibility loss and no duplicate generic validation stack.

### Task 5 — Review and prove the entire candidate

- [ ] Apply native formatting/import optimization to changed code; inspect affected diagnostics and build errors. Review the diff against every requirement and against accidental unrelated changes.
- [ ] Run all scenarios in section 7 and existing full suites through the existing runner. Repair attributable failures and repeat required coverage against the final candidate, not an earlier binary.
- [ ] Verify no new unit test function, table case, test-only production seam or unnecessary dependency was introduced. Do not use deletion count as a substitute for correctness.
- [ ] Measure production/test/doc deltas, list removed symbols and explain each remaining adapter responsibility. Total changed line count alone cannot prove simplification.
- [ ] Prepare version/change notes and the evidence report. Review end-to-end wiring, not only package-local compilation. Close review findings before publication.

**Deliverable:** release-ready candidate with complete functional evidence and exact source/binary identity.

### Task 6 — Integrate, publish and verify

- [ ] Execute section 9 through post-publication checks. Do not stop after a local pass, commit, push, PR creation or workflow dispatch.
- [ ] Deliver the release URL, merged SHA, successful workflow run, asset checksums, functional report and any explicit exclusion from section 2. No claimed completion with a failed or unverified mandatory item.

## 6. MCP qualification decision (no repeated permission)

**Adopt SDK validation when all conditions are met:** every registered schema compiles; unknown arguments are rejected before upstream side effects; current aliases and successful numeric/boolean-string inputs remain accepted; invalid values produce clear errors; all public addressing modes continue to work; and the native SDK removes the custom generic owner rather than adding another one.

Use schema-native unions/alternatives where they describe the existing accepted contract. If normalization is necessary, inspect the installed SDK's actual middleware/validation order before choosing its hook. The normalization must occur before native validation, preserve canonical-over-alias precedence actually used today, and avoid converting invalid values into valid defaults. Do not invent an SDK API or add a general-purpose coercion framework. Keep business checks in handlers.

With adoption, enable `WithInputSchemaValidation` and `WithStrictInputSchemaDefault`, explicitly address RawInputSchema, ensure all schemas compile using an already available compiler interface, and fail registration with a named tool error when compilation fails. The documented SDK behavior of ignoring uncompiled schemas must not silently weaken validation. Remove custom caching/extraction/generic wrappers only after protocol-level proof.

**Retain the existing validator when any compatibility/ownership condition cannot be satisfied with a smaller adapter.** Revert only the task's qualification edits, retain existing runtime behavior, document the blocker and do not add dependencies. This is the preauthorized conservative branch of this plan, not a request to the human and not a claim that SDK migration was completed. The mandatory simplification objective remains orphan removal plus the transport replacement.

## 7. Complete functional acceptance matrix

Use a real candidate process, real HTTP/MCP boundaries and an agent-owned browser. Controlled upstream services may return deliberate responses, but the candidate must not be mocked. Prepare data within scope before running. Record setup, action, expected result, observed result, evidence, cleanup and PASS/FAIL/BLOCKED/NOT RUN for every scenario.

| ID | Preconditions and actions | Required observable result |
|---|---|---|
| F01 Routes and addressing | Start each supported strategy; exercise discovery, instance/tab selection, open/list/close and no-instance states. | Active routing works; selected instance owns the tab; no removed registrar is needed; correct product errors for missing targets. |
| F02 HTTP request fidelity | Through gateway send GET/POST, empty and nonempty payloads, valid duplicate/encoded query values and final target paths; submit malformed query. | Correct method/body/hash/target once; no duplicated query/path; explicit malformed-input refusal without downstream side effect. |
| F03 HTTP response fidelity | Return JSON below/at/above 64 KiB, unknown-length data, binary/download response and intentionally interrupted body. | Exact complete payload bytes; no 64 KiB truncation; correct status/content type; interruption not falsely reported as complete. |
| F04 Credentials and metadata | Use distinct front-door and instance tokens; inject Cookie, forwarding headers and fake internal metadata; repeat with no instance token. | Only selected-instance authority reaches backend; no promotion of client token; sensitive metadata does not leak publicly. |
| F05 Traceability and failures | Exercise success, transport refusal and a business failure carried by HTTP 200; capture both process logs and activity/failure views. | One correlated request ID, no duplicate outer headers, useful failure reason in trusted observability, no public internal reason leakage. |
| F06 Activity and tab state | Open/navigate/close through proxy, inspect activity URL/tab, session linkage and cache refresh. | Correct single activity update, current tab URL/identity, no stale/duplicate registration or cache. |
| F07 Redirect and target policy | Controlled upstream sends same-host and disallowed-host 3xx; attempt an unauthorized direct target. | Gateway returns 3xx without issuing a follow-up request; forbidden target never contacted; status/Location match declared policy. |
| F08 Deadline and cancellation | Finite request crosses the actual 135-second budget; cancel another request from its client; keep authorized SSE/WS active beyond that budget. | Finite request cancels at its configured budget; client cancellation reaches upstream; valid streams are not terminated by finite HTTP timeout. |
| F09 WebSocket and screencast | Open both ordinary proxied upgrade and direct screencast, exchange frames both ways, close from each peer; submit invalid/non-WS upgrade. | Both real paths work through one adapter; frame fidelity and clean closure; unsupported upgrade rejected. |
| F10 Live stream revocation | While SSE and WS are active, revoke agent/browser-session access; test expiration and credential invalidation. | Streams cease producing protected data within the current configured revalidation interval; a new request is refused; revalidation does not extend idle validity. |
| F11 Concurrent isolation | Two agents/sessions, distinct profiles/tabs, concurrent requests and streams; include cancellation and failures. | No cross-session tab/credential/activity leakage; unrelated request and browser remain usable. |
| F12 Recovery and strategies | Exercise simple, autorestart and always-on lifecycles; stop the owned backend during work and recover using existing policy. | Correct refusal/recovery, no duplicate process, preserved profile ownership and task data; explicit stop does not trigger unwanted restart. |
| F13 MCP contract | Call real MCP tools with canonical fields, all declared aliases, nodeId/query/coordinates, numeric/boolean strings, unknown fields and malformed values. | Preserved successful inputs; invalid inputs rejected before action; all schemas and tool coverage recorded; no bypass by direct handler invocation. |
| F14 Configuration | Load current and supported legacy configuration; read/update/persist/reload untouched/false/zero/null values; check schema URL and unsupported provider. | Current URL retained, effective versus persisted values preserved, unrelated fields survive, unsupported provider still rejected. |
| F15 Sessions, grants and persistence | Login, elevate, expire, revoke, restart task-owned instance; exercise scoped grant and attempted administrative operation. | Credential/elevation/touch/persistence behavior unchanged; GrantAll does not confer administration; no stale snapshot rollback. |
| F16 Product surface | Through owned UI/API/CLI/MCP exercise page navigation, find/click/fill/select, snapshot, screenshot, download and screencast; check console/server errors. | Functional responses and visible outcomes agree; no new unexplained errors; full request-to-browser-to-response integration. |
| F17 Published artifact | Download actual fork release asset, verify checksum/version, run in isolated profile/config and repeat F01–F16 applicable to this platform. | Published binary—not local source build—demonstrates required behavior; release source SHA and tested artifact match. |

“Complete” means every applicable row plus all supported existing E2E suites, not every theoretical input. No unexplained NOT RUN/BLOCKED row is acceptance. Platform-inapplicable details require concrete evidence and equivalent coverage on the supported platform; lack of a tool is not a passing result.

### Runner and environment contract

- Reuse [test configuration contract](<../../../tests/e2e/CONFIGURATION.md>) and [default E2E config](<../../../tests/e2e/config/pinchtab.json>). Always set PINCHTAB_CONFIG. Do not use human profiles, `--yolo`, or silently enable capabilities after a failure.
- Ordinary native Run: [TESTS - PinchTab - E2E](<../../../.run/tests/PinchTab-E2E.run.xml>) invokes the existing runner with `e2e --suite basic`. It is the initial suite, not complete acceptance.
- Reuse the runner's verified suite names: `api`, `cli`, `infra`, `api-extended`, `cli-extended`, `infra-extended`, `plugin` and the applicable `smoke` suites. Use existing native Runs; for missing suite Runs, create task-specific Go Application configurations following the same runner contract. Do not run local `go test`.
- Run each supported configured browser provider required by the affected flow; record provider-specific evidence. Do not invent support for an unavailable provider or report it as tested. Preserve the existing release matrix as the minimum CI requirement, not the full local acceptance matrix.
- Use an isolated loopback endpoint and task-owned browser/profile. Before any replacement, inspect exact PID/executable/command line/port ownership; stop only that task's instance, verify exit, then start one replacement. Never replace the DSH's running PinchTab to test this candidate.
- Use only authorized exposed browser/MCP channels. If candidate routing is not exposed, recover the configured task binding within policy; never silently test the host's older instance and attribute it to the candidate.
- Save evidence under `tests/e2e/results/simplification-<candidate-sha>/` and a concise durable report at `docs/notes/<release-date>-simplification-functional-results.md`. Record configuration SHA-256, binary hash, source SHA, selected Run/provider, endpoints, expected/observed results and redacted failures. Do not commit secrets or unbounded logs.

## 8. Review and quantitative completion checks

- [ ] No manual HTTP streaming/WS tunnel survives for the migrated paths; no duplicate engine remains behind a feature flag.
- [ ] Every removed symbol has reachability evidence; every retained product result maps to a functional scenario. Existing tests do not veto dead-code removal.
- [ ] No new unit tests or disguised unit scenarios, no gratuitous interfaces, no new library for configuration/session/persistence, and no unrelated renames.
- [ ] Production ownership, filenames, function/field names and call sites reflect the responsibility map. Explain any necessary deviation with evidence, not taste.
- [ ] Public routes, output contracts and compatible MCP inputs remain functional; intentional redirect/malformed-query corrections are documented explicitly.
- [ ] Remaining adaptation is smaller in responsibility and generic mechanics than the removed implementation. Report raw added/deleted counts by category; do not promise a particular number of lines.
- [ ] Required functional rows and suites pass on the final source revision. After a corrective edit, invalidate and repeat affected evidence plus the full final aggregate suites before release.

## 9. GitHub integration, release and artifact verification

### Version and publication identity

Use [Release](<../../../.github/workflows/release.yml>) on `main`. It routes `omrehbein/pinchtab` into [Reusable / Fork Release](<../../../.github/workflows/reusable-fork-release.yml>), whose release job depends on Go, Dashboard, documentation, npm, plugin, all six E2E suites and smoke checks. Do not use upstream publishing jobs.

Default version is `0.15.9`. At execution, read VERSION and existing stable fork tags/releases. When that version is already occupied, select the next unused patch after the highest stable version in the current release line, update the repository's version-owned files using its established process, and revalidate. Never reuse, delete or overwrite an existing tag/release. If satisfying the plan requires an incompatible public API removal, do not conceal it as a patch release; keep compatibility within this scope.

### Required sequence

1. Verify the exact fork, authenticated account, write permission and branch protection using authorized channels. Native IDE Git handles supported repository operations; the IDE console is limited to approved gaps. GitHub web operations use the authorized browser. Do not assume GitHub CLI/API tooling or credentials exist.
2. Commit only task-owned changes with focused messages. Push the task branch, create one PR targeting this fork's `main`, and capture its identity. Recover existing PR/run state before repeating an uncertain action.
   - The current `.gitignore` ignores `/docs/`. When committing the requested plan and final evidence report, stage those exact approved files explicitly through the supported Git operation for ignored files. Do not remove the broad ignore rule or stage the whole documentation tree. Keep raw reports/logs outside the commit.
3. Observe actual required checks for the PR SHA, not just the YAML list. Repair failures within scope and repeat checks. Do not merge while required checks are pending/failed or a substantive review finding remains.
4. Merge through the repository's supported method. Verify the merged main SHA and resulting integration checks. If main advanced, reconcile, rebuild and repeat affected validation; do not release a different untested source revision.
5. Dispatch `release.yml` on main with version without the `v` prefix. Record workflow run ID and source SHA; follow the same run until completion. The workflow validates VERSION, main identity and tag absence, builds before tagging and refuses existing tags.
6. Confirm the exact release job and every required predecessor succeeded. Confirm the public release/tag resolves to the intended source revision. An accepted dispatch is not a successful deploy.
7. Verify the complete asset set: `pinchtab-linux-amd64`, `pinchtab-linux-arm64`, `pinchtab-darwin-amd64`, `pinchtab-darwin-arm64`, `pinchtab-windows-amd64.exe`, `pinchtab-windows-arm64.exe` and `checksums.txt`. Match nonempty downloads and SHA-256 values; verify version against the requested release.
8. Use an authorized artifact-download capability to obtain the actual GitHub assets. If no such capability is exposed, recover it through supported configuration; do not replace artifact verification with an HTTP client/browser bypass or a local rebuild. Availability of that capability is checked before publication.
9. Run the native Windows asset in the isolated acceptance environment, never over the active DSH executable; run F17. Verify the Linux artifact through the existing compatible functional environment. Validate archive/binary metadata and checksums for the other cross-compiled targets; explicitly distinguish built/verified assets from natively executed platforms.
10. Attach/link the redacted acceptance report to the PR/release through authorized publishing. Verify the evidence is reachable. Preserve previous releases, including v0.15.7 and v0.15.8.

### Important workflow mismatch already resolved by this plan

[Release / Post-Verify](<../../../.github/workflows/release-post-verify.yml>) waits for `pinchtab@<version>` on npm and runs the macOS npm CLI. The fork workflow publishes six binaries to GitHub and does not publish that npm version. **Do not use this workflow as proof of a successful fork deployment and do not publish npm merely to satisfy it.** Use the direct fork-asset verification above; no new release workflow is required by this plan.

### Failure handling without recurring approvals

- Before merge: repair only task-owned changes and rerun affected checks. Preserve unrelated work.
- After merge but before publication: repair on a follow-up branch/PR, require CI again and release only the verified updated main. Do not move tags.
- Existing release/tag collision: select the next unused patch by the rule above; never overwrite assets.
- Publication outcome uncertain: inspect the same workflow, tag and release before resubmission. A partial publication is not success; recover through supported existing workflow behavior without deleting immutable artifacts.
- Published artifact fails verification: do not report completion or install it into DSH. Preserve evidence and the previous working release; produce a forward patch release after correction and full checks. The task's publication authorization covers that bounded corrective delivery to the same fork.
- Missing mandatory credentials/MFA/protected-branch approval: stop that dependent action and state the concrete human-only requirement. Continue independent work; do not repeatedly ask for blanket permission.

## 10. Final acceptance contract

Completion requires all of the following:

1. Mandatory simplification delivered with no unnecessary replacement framework and a clear disposition for every candidate.
2. SOLID/DDD responsibility and naming review passed; no new unit tests; existing CI requirements preserved.
3. Full functional matrix and existing required suites passed on the final candidate, with traceable, redacted evidence.
4. Changes merged into `omrehbein/pinchtab` main with successful required checks.
5. Fork Release workflow succeeded; immutable new tag, correct release and all six binaries/checksums verified.
6. Downloaded published artifact passed isolated functional acceptance; prior releases, active DSH and human data preserved.
7. Final response links the plan, functional report, PR, release and workflow run, states the exact version/SHA, and distinguishes SDK adoption from the preauthorized retain outcome.

No completion claim based only on analysis, compilation, green unit tests, a running container, a submitted PR or an existing release from another commit.

## 11. References and verification limits

- [Critical simplification analysis](<../../notes/2026-12-05-revisao-critica-simplificacao.md>): repository evidence, live outcomes, test inventory and library tradeoffs.
- [ISO/IEC/IEEE 29119-3:2021](<https://ieeexplore.ieee.org/document/9591577/>): public abstract and scope consulted on 2026-12-05 for test documentation. Full normative text not inspected; no compliance claim.
- [Playwright Test Agents](<https://playwright.dev/docs/test-agents>): implementation reference for reusable setup, Markdown scenarios, expected/observed evidence and repair loops. These are not universal standards; this plan does not install Playwright agents or replace PinchTab.
- [Fork releases](<https://github.com/omrehbein/pinchtab/releases>): v0.15.8 observed at planning time; revalidate before selecting a release version.
- SDK/compiler hook order, final semantic orphan confirmation, runtime transport equivalence, account publication capability and actual artifact-download availability are execution checks, not facts established by this plan. Their deterministic handling is specified above.
