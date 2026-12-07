# PinchTab End-to-End Simplification Implementation Plan

> **Document status:** active delivery plan. The human explicitly directed this session to deliver the new PinchTab version, validate the existing implementation and use subagents with maximum safe active parallelism. Plan changes do not establish functional passes, integration or publication; acceptance requires revision-bound evidence.

**Reading order.** Sections 1–4, 6–7 and 8–10 retain the objective, exclusions and acceptance contracts. Section 7h is the single active coordination policy; corrected §7e and §9 define publication order. Section 5 is the original construction checklist. Sections 7a–7d and 7f–7g preserve historical decisions/evidence: their old assignments, batch barriers and stop/resume wording do not create another queue or override current human authorization. Do not repeat completed work because its original checkbox is empty.

**Goal:** deliver the new PinchTab version as a functionally verified GitHub Release in `omrehbein/pinchtab`: validate the implementation already present, finish only the remaining approved simplification and repairs, preserve live product outcomes, and verify the published binaries. Use independent subagents continuously; do not restart completed implementation or create new unit tests.

**Architecture:** keep instance selection and credentials in orchestration, authorization in the existing application boundary, and HTTP/WebSocket transport in a small adapter over Go's `httputil.ReverseProxy`. Apply SOLID through focused responsibilities and narrow dependencies; apply DDD through existing product language and ownership, not new layers, repositories, aggregates, or frameworks.

**Technology:** existing Go toolchain, standard `net/http`, `net/http/httputil`, installed `mcp-go v1.0.0`, existing E2E runner, PinchTab browser tools, IntelliJ/Serena, and existing GitHub Actions fork-release workflow.

## 1. Evidence and objective boundaries

- Baseline inspected: `main` at `7f00f249aa3ad62a505ced33b9a2adc6a06688d4`. Revalidate at implementation start; do not overwrite newer work.
- Decision source: [critical analysis](<../../notes/2026-12-05-revisao-critica-simplificacao.md>). The [initial analysis](<../../notes/2026-12-05-analise-impacto-simplificacao.md>) remains comparative background, not the current recommendation.
- Verified destination: `origin=https://github.com/omrehbein/pinchtab.git`. The original baseline [VERSION](<../../../VERSION>) was `0.15.8`; the current file read on 2026-12-07 contains `0.15.9`. [v0.15.8](<https://github.com/omrehbein/pinchtab/releases/tag/v0.15.8>) was the published baseline. Intended release: `0.15.9`, subject to section 9 collision handling. The local version file does not prove publication.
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

The current human instruction authorizes direct continuation in this session on `C:/utc/dev/pinchtab`, with subagents preparing, validating, reviewing and repairing independent task-owned work. It supersedes the earlier review-only restriction and the requirement to command a different session through the DSH GUI. The principal owns integration and acceptance, reconciles current resources before conflicting operations, and preserves completed work. Verify explicit authorization for each consequential effect, including push, merge and release publication to this fork; reuse verified authorization without asking again for each covered file, batch, repair or continuation. The plan itself grants no additional permission.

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

## 5. Original construction checklist

Reconcile these tasks against current evidence; dispatch only the remaining work through §7h. Do not recreate existing isolation, rebuild completed features or reopen covered outcomes without an affected dependency.

### Task 1 — Establish an isolated baseline

- [ ] Record current branch/HEAD, remote, uncommitted files, effective tools and running services. Bind IntelliJ and Serena to the exact implementation checkout and verify a narrow native semantic call.
- [ ] Verify configured GitHub publication capability, repository access and branch protections before integration. Verify artifact-download capability against actual published assets after publication under §7e. Recover supported bindings within authorized channels; a missing asset-download capability blocks F17 acceptance, not prior publication.
- [ ] Inspect existing task isolation first. The branch observed on 2026-12-07 is `refactor/simplify-instance-forwarding-release`; reuse its verified task ownership and preserve the dirty worktree. Only when no task-owned isolation exists, create `refactor/simplify-instance-forwarding` through authorized project tools. Inspect a name collision before selecting a deterministic unused suffix. Do not switch the dirty human worktree or stash its files.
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
- [ ] Close applicable F01–F16 source-built outcomes and required existing suites on the final candidate under §7h. Repair attributable failures and requalify affected coverage. Published-artifact F17 runs only after release under §7e/§9; it is not a prerequisite for integration.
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

Use a real candidate process, real HTTP/MCP boundaries and an agent-owned browser. Controlled upstream services may return deliberate responses, but the candidate must not be mocked. Prepare data within scope before running. Record setup, action, expected result, observed result, evidence, cleanup and PASS/PARTIAL/FAIL/BLOCKED/NOT RUN for every scenario. These acceptance statuses are distinct from §7h task states.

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
- Save evidence under `tests/e2e/results/simplification-<candidate-sha>/<run-id>/` and the existing [functional report](<../../notes/2026-12-05-simplification-functional-results.md>). Distinguish repeated runs at one SHA. Before another invocation overwrites fixed summaries, preserve the bounded summary, required assertions, exit/cleanup result, source SHA plus dirty-input identity, configuration hash, executable/image identity, selected Run/provider, endpoints and redacted failures. Do not commit secrets or unbounded logs.

## 7a. Execution acceleration amendment (2026-12-06; superseded by §7b)

The architecture, F01–F17 requirements, no-local-unit-test rule and release conditions above remain unchanged. Current branch is `refactor/simplify-instance-forwarding-release`, PR [#27](<https://github.com/omrehbein/pinchtab/pull/27>), with production Go source last changed at `c3118b92ff2b99981b9809c58c17dceba7d0f167`; later commits through `caa7211c` add functional evidence and an E2E isolation correction. Do not merge based solely on a green PR: the functional report still marks F01–F06 and F09–F16 partial, and F17 unrun. Preserve existing unrelated unstaged files.

- [ ] **Freeze and reuse evidence.** Reconcile the actual PR head, runner summaries and report with the F01–F17 table. Keep still-valid source-built F07/F08 proofs; do not rerun a 157-second stream merely to monitor CI. For each remaining row, record the missing observable result, existing scenario that can prove it, owned test data, source revision and exact failure condition. Do not turn partial coverage into PASS by inference.
- [ ] **Close functional rows in three complete batches.** Batch A: F01–F06 (routing, HTTP fidelity, credentials and activity) on the same isolated managed-instance and controlled-upstream setup. Batch B: F09–F12 and F15 (WebSocket frame/closure, stream revocation, concurrent ownership, recovery and sessions) with task-owned browser/profile/session instances; do not mutate the active DSH instance or treat the known same-origin ambiguity as fixed. Batch C: F13–F14 and F16 (real stdio MCP, configuration and API/CLI/UI/browser product flow). Reuse existing E2E suites and fixtures; add only indispensable functional scenarios, never unit tests. Record expected and observed outcomes and cleanup in the existing report. Validate each batch in one bounded run after its required data and routes are ready; investigate failures before editing.
- [ ] **Verify publication identity before integration.** Resolve version/tag availability, fork identity and authorized release workflow. Preserve the `v0.15.8` HTTP 200 attachment followed by `net::ERR_ABORTED` as a post-publication F17 risk, not an acceptance prerequisite. After publication, obtain real release assets into isolated acceptance storage through authorized channels, verify all six binaries and `checksums.txt` against recomputed hashes, and execute applicable binaries. Never substitute an HTTP client, shell-browser, alternate session, local rebuild or preexisting file for published bytes.
- [ ] **Close one candidate revision.** After all applicable F01–F16 rows have independent evidence, commit only task-owned scenario/report changes in a consolidated push. Rerun affected flows and full supported source-built E2E aggregates once on that exact head; preserve previously valid independent proofs. Follow all mandatory PR checks for this final SHA and repair only evidenced failures, invalidating affected results after each correction. No further evidence-only push solely to restart CI.
- [ ] **Conditional integration and artifact acceptance.** Only after F01–F16, aggregate suites and required PR checks pass, merge PR #27 into fork `main`, confirm merge SHA and integration checks, dispatch the existing `release.yml` workflow for unused stable patch `0.15.9` subject to the collision rule, and inspect that same run. Verify tag/source identity, six assets and SHA-256 checksums, execute native Windows and compatible Linux published binaries in isolated environments, then close applicable F17 evidence. Do not mark the task complete with an unverified artifact or unexplained matrix gap.

## 7b. Replan after the explicit stop request (2026-12-06, Etc/GMT+3)

**Decision:** Stop implementation now. The earlier three-batch sequence would spend time closing F01–F16 before proving that published binaries can be downloaded and executed through authorized channels. This amendment supersedes §7a's execution order; architecture, F01–F17 acceptance, no-local-unit-test rule, branch and release target remain unchanged. This turn is planning only.

**Frozen state and ownership.** Branch head `caa7211c8e1f5719665509e8ba425baca14141de`; PR [#27](<https://github.com/omrehbein/pinchtab/pull/27>) showed 16 successful and 2 skipped checks on that SHA. CI does not validate uncommitted changes. The functional report leaves F01–F06 and F09–F16 PARTIAL, F17 NOT RUN; F07/F08 evidence remains reusable if source behavior stays unchanged. No merge or release occurred. The plan and `tests/e2e/scenarios/infra/auth-extended.sh` are task-owned unstaged edits. The new cookie-authenticated live SSE/logout scenario passed `bash -n` and `git diff --check`, but **has not run**; review it for cleanup and real expected status before execution. Preserve all four unrelated modified files and seven unrelated untracked paths. The published `v0.15.8` remains intact; a not-found `v0.15.9` release URL does not prove the tag is absent.

**Critical dependency:** Clicking the existing `v0.15.8/checksums.txt` asset in the agent-owned browser yielded a captured HTTP 200 attachment response but `net::ERR_ABORTED`, with neither accessible bytes nor a saved file. Direct new-tab navigation timed out. Browser-visible names and digests are metadata, not executable acceptance. After publication, establish an authorized byte-level method for acquiring the actual new release assets into isolated storage and running them there. A request for download permission alone cannot establish capability. Existing commands that fetch web pages are prohibited; a source-built binary cannot substitute for release bytes. Do not claim F17 accepted until the actual published assets are acquired and verified under §7e.

### Ordered continuation after this stop

1. **Confirm release identity first:** verify fork, main/tag availability and workflow contract. Preserve the prior-release download failure as a risk observation; do not make another equivalent `v0.15.8` probe a prerequisite. Verify actual asset bytes only after successful publication under §7e.
2. **Freeze the evidence ledger:** reconcile PR SHA, source revision, F01–F17 report, existing runners and task-owned work once. For each partial row identify one missing observable outcome, existing scenario/data, failure condition and evidence location. Reuse valid F07/F08 proofs; never infer F17 from a source build.
3. **Close three complete functional deliverables:** F01–F06 through one controlled routing/request/response/auth/activity flow; F09–F12/F15 through owned stream, session and instance lifetimes (including frames, closure, expiry, revocation and recovery); F13–F14/F16 through real stdio MCP, config persistence and API/CLI/UI/browser flows. Preserve the documented same-origin instance/token ambiguity without an unapproved compatibility fix. Reuse existing E2E suites and fixtures; add only indispensable functional scenarios, never unit tests. Prepare expected results and cleanup first, run each complete group once, then investigate actual failures before changes.
4. **Close one candidate:** stage only task-owned files and commit/push the final candidate after independent F01–F16 evidence. Run affected flows and supported aggregate E2E suites once on its exact SHA; do not run local unit tests. Verify required PR checks and assess skipped checks' applicability. A corrective source change invalidates affected evidence and requires a new final aggregate; avoid evidence-only pushes to restart CI.
5. **Conditional merge/release:** only with complete F01–F16 source-built matrix, final aggregate suites and required checks, merge PR #27 into fork main, verify integration/source SHA, and dispatch existing fork release workflow for unused stable patch `0.15.9` subject to the collision rule. Verify exact run/tag/source, six binaries, `checksums.txt`, independently computed hashes, version and real published Windows/Linux executable behavior in isolated environments. Mark F17 PASS only then. No npm publication.

**Stop condition:** This turn edits only the plan. Do not run F10, commit, push, merge or release while replanning. The official [Playwright Test Agents guide](<https://playwright.dev/docs/test-agents>) describes its own planner/generator/healer conventions, not a universal rule for this shell E2E runner. The [ISO/IEC/IEEE 29119-3 landing page](<https://ieeexplore.ieee.org/document/9591577/>) confirms test documentation template scope; its full text was not verified and no compliance claim follows.

## 7c. Parallel workstream replan at user's stop instruction (2026-12-06, Etc/GMT+3)

**Decision and stop.** The user ordered implementation to stop and the plan to be adjusted for delegable work. At the time, this amendment superseded §7b's sequential preparation schedule but retained its artifact prerequisite; §7e later removes only that prerequisite while preserving the acceptance matrix, approved scope and other release conditions. This turn changes the plan only. No more implementation, E2E execution, Git integration or publication until the user reviews this revision. Preserve valid evidence: the isolated proxy scenario passed 1/1 at 2026-12-06T18:50:06Z, including exact 65,535/65,536/65,537-byte JSON responses; F03 remains PARTIAL. Three prior read-only subagents mapped remaining independent domains. Branch head remains `caa7211c8e1f5719665509e8ba425baca14141de`; task-owned unstaged files include this plan, functional report, auth/proxy E2E scenarios and nginx config; the three untracked exact-byte JSON fixtures are task-owned. Preserve all other modified and untracked files. §7b's frozen F10 status was historical; the current report records passing SSE and WebSocket revocation cases.

**Concurrency ruling.** The current child inventory exposes one provider, `cliproxyapi`; no second provider was verified, so the plan does not claim a mixed-provider roster. Assign exact models only after the runtime lists them. Independent source preparation can overlap with exclusive files. Local E2E runs cannot overlap in this checkout: Compose stacks share port 9999, image tags and `tests/e2e/results`; suite output files are overwritten. Compose project naming alone does not isolate those resources. The main agent exclusively owns the exact-project IntelliJ execution queue, authoritative report, selected browser and release channel. Delegation does not authorize agents to bypass tool policy or project binding.

**Parallel preparation wave, conditional on approved continuation and active executable child routes.**

| Owner and exclusive files | Deliverable, acceptance and dependency |
|---|---|
| A — HTTP/routing specialist: `tests/e2e/scenarios/infra/proxy-redirect-policy-extended.sh`, `tests/e2e/nginx/default.conf`, `tests/e2e/fixtures/proxy-response-6553*.json` | Preserve existing passing query/token/redirect/JSON-boundary evidence; prepare indispensable F01–F06 cases for POST empty/nonempty body hash, missing-instance routing, binary/unknown-length/interrupted response and failure/activity correlation. Specify expected outputs and cleanup. Production fixes wait for main-agent diagnosis and separate file ownership. |
| B — stream/session specialist: `tests/e2e/scenarios/infra/auth-extended.sh` and one uniquely named new F09–F12/F15 scenario | Prepare natural session expiry, agent-session WebSocket frame/closure and distinct client/upstream closure plus concurrent isolation. Reuse session and screencast helpers, preserving the known same-origin instance/token ambiguity. Recovery cases touch only task-owned instances and profiles and require PID/port revalidation. Never edit A's nginx files. |
| C — MCP/config/product specialist: uniquely named scenario files under `tests/e2e/scenarios/cli/` and `tests/e2e/scenarios/api/` | Prepare unproven F13–F14/F16 real stdio MCP, false/zero/null persistence and candidate-specific API/CLI/UI/browser acceptance. Browser actions await main-agent ownership of the authorized tab. Never edit A/B files, the shared manifest or authoritative report. |
| D — release-readiness analyst: read-only workflow, plan and report | Determine fork/PR SHA/tag-collision checks, required jobs and exact post-publication byte-level Windows/Linux acceptance. Browser and IntelliJ download operations remain main-agent owned. HTTP 200 attachment ending `net::ERR_ABORTED` does not prove downloaded bytes; no network client or alternate browser. Publication follows F01–F16 and checks under §7e. |

If fewer independent child routes exist, do not simulate parallelism: main agent handles uncovered work inline after the review decision. The earlier three read-only reviews satisfy initial localization; repeat only a newly necessary question. Main agent edits shared `tests/e2e/scenarios/manifest.json` and the functional report after reconciling specialist outputs. Preparation never changes a PARTIAL row to PASS by itself.

**Execution and checkpoints after review.** 1. Reconcile actual branch/worktree, child routes, exact file ownership and post-publication artifact acceptance requirements. 2. Prepare eligible exclusive-file workstreams concurrently; main agent compares each result against existing evidence. Record a short written alignment checkpoint at each wave boundary: owner, observed proof, uncovered criterion, blocker and next dependency. No scheduled meetings. 3. Main agent runs bounded source-built E2E groups A, B and C serially through the exact-project IntelliJ console, one Compose stack at a time, with expected and observed results, candidate SHA and cleanup in the report. Preserve unaffected F07/F08 evidence. 4. Perform a single independent whole-branch review, repair only evidenced defects and rerun affected checks plus final aggregates on the exact final candidate SHA. 5. Commit/push only task-owned files and verify required PR checks. Conditional merge/release follows §7e after F01–F16 source-built acceptance and required checks; actual asset-byte verification follows publication. Independently isolate published Windows/Linux artifact execution after real binary bytes and checksums are established; F17 stays NOT RUN until then.

**Safety.** No concurrent local runner without a separately approved and demonstrated isolation design for ports, image names, project name and results. No local unit tests; no DSH or shared process control; no modification of unrelated state. If published release asset bytes remain inaccessible through authorized channels, retain F17 as unverified and do not report task completion; the prior-release limitation alone does not suspend merge/release under §7e.

## 7d. Execution correction after stalled artifact investigation (2026-12-06, Etc/GMT+3)

**Cause and scope.** The latest source-built infra aggregate passed 264/264 on unchanged HEAD `caa7211c8e1f5719665509e8ba425baca14141de` after the F04 forged-header scenario, but F01–F06 and F09–F16 still have individual gaps. The authorized browser received HTTP 200 for the prior release `checksums.txt` attachment and then `net::ERR_ABORTED`; network detail exposed no response body or saved file. Repeated polling and equivalent attachment clicks did not produce bytes, so they do not advance F17. At the time, this correction changed §7b step order and §7c checkpoint pacing without changing the architecture, acceptance contract, exclusive ownership or approved effects. §7e subsequently corrected the release prerequisite.

1. **Stop the repeated artifact probe now.** Record the observed download limitation once. Do not repeat the same click, tab navigation, metadata inspection or network polling without a new authorized capability or a changed condition. After publication, attempt the actual new release asset through a distinct supported byte-persistence mechanism in the selected agent-owned browser, then demonstrate a nonempty published asset file in isolated acceptance storage and independently recompute its SHA-256. Browser metadata and preexisting local files cannot substitute for that demonstration. If the distinct mechanism is absent, mark only byte acquisition and F17 BLOCKED, and continue source-built work; never fetch through IDE shell, HTTP clients, an alternate browser, another agent or a new integration. No F17 acceptance or overall completion before actual published bytes are verified under §7e.
2. **Freeze one evidence queue.** Use the existing F01–F17 matrix and §§7b–7c as the source of requirements. For each PARTIAL row, identify one observable missing outcome, the smallest existing controlled scenario/data that exercises it, its expected failure signal, the exact-project runner invocation and ownership-safe cleanup. Reuse passing F07/F08 and current API 403/403, CLI 281/281, infra 264/264, plugin 20/20 aggregates until an affected edit invalidates them. The main agent owns the ledger, browser, Git/release channel and sole E2E queue.
3. **Complete functional deliverables rather than individual probes.** A owns one coherent F01–F06 HTTP/route/auth/activity flow, including the remaining no-instance, no-instance-token, interrupted-body and trace/state observations. B owns a coherent F09–F12/F15 lifetime and isolation flow. C owns coherent F13–F14/F16 real MCP/config/product flows. Prepare independent exclusive-file changes concurrently only when verified child routes exist; otherwise prepare inline. Preserve A/B/C file boundaries and the preexisting same-origin token ambiguity. Do not create or run local unit tests, add broad infrastructure or edit unrelated files. A missing mechanism is reported as an exact uncovered criterion, not papered over with aggregate results.
4. **Run once per ready deliverable.** Main agent verifies each group’s setup, expected results and teardown, then runs A, B and C serially through the exact-project IntelliJ console with one Compose stack on port 9999. After an IDE response timeout, inspect the original runner output, final generated summary, exit state and stack before any changed retry; do not launch a duplicate. Record source SHA, observed assertions, failures and cleanup once per group. Fix only an evidenced failure at its owner and rerun the affected group.
5. **Integrate conditionally.** After individual F01–F16 closure, final affected/full source-built aggregates and one independent whole-branch review, stage only task-owned files, commit/push the candidate and verify PR checks according to §7c. Use §7e instead of §7b step 5 for release ordering: F01–F16 and required checks precede merge/release `0.15.9`; real published Windows/Linux asset-byte acquisition and F17 acceptance follow publication. Preserve valid source-built results without representing F17 as complete.

**Execution record after amendment.** The no-token bridge assertion was added to the existing `proxy-client-cancel-extended.sh` scenario and its focused source-built run passed 1/1 at 2026-12-06T23:22:39Z. This scenario change invalidates the prior full infra aggregate until rerun. No commit, push, merge or publication occurred.

## 7e. Publication and post-publication artifact acceptance correction (2026-12-06, Etc/GMT+3)

**Decision and scope.** The user corrected the release ordering: a published `0.15.9` binary cannot be downloaded before that release exists. The prior-release `v0.15.8` download attempt was only a risk probe, not a technical acceptance prerequisite. This amendment supersedes only the pre-publication byte-capability/byte-acquisition requirements in §§7a–7d and §9; it preserves the F01–F17 matrix, source-built evidence requirements, branch/fork identity, exclusive ownership, no-local-unit-test rule, authorized browser/IDE channels, tag-collision rule and no-npm-publication rule. Historical HTTP 200 followed by `net::ERR_ABORTED` remains recorded, without treating it as proof of bytes.

1. **Before integration and release:** finish applicable F01–F16; freeze the candidate and complete independent review plus affected/full local aggregates. Stage/commit/push only task-owned changes, then verify required PR checks for that pushed SHA. Reuse local evidence only when committed inputs match tested inputs. Verify fork, protection, unused version/tag and candidate identity before merge; verify the integrated SHA and integration checks before dispatching fork `release.yml`. Do not require a prior-release download or F17 before publication. Do not publish with an unverified pre-publication criterion.
2. **After release publication:** confirm the actual workflow succeeded and the public tag/source SHA and seven assets match the intended release. Through the authorized agent-owned browser and exact-project IDE, acquire real published assets into isolated acceptance storage, recompute SHA-256 against `checksums.txt`, check version, execute the native Windows binary and the compatible Linux binary without touching the active DSH instance, and record applicable F17 functional outcomes. No HTTP client, shell-browser, alternate browser, local rebuild or preexisting file may substitute for the actual published bytes.
3. **If post-publication acceptance fails:** preserve the published release and previous releases, keep F17 BLOCKED/FAIL as observed, and never report the task complete. Diagnose using authorized channels; when correction requires source changes, follow §9 failure handling through a verified forward patch release without rewriting existing tags/assets. A released workflow alone is not F17 acceptance.

## 7f. Parallel subagent execution to accelerate release readiness (2026-12-07, Etc/GMT+3)

**Decision.** Replace the inline fallback in §7d with concurrent subagents when routes are available, preserving §7e publication order. The completed source-built `infra-extended` run had `failed=0` at `2026-12-07T12:18:19Z`; it does not close still-PARTIAL F01–F16 rows. The currently exposed subagent inventory has only `cliproxyapi/gpt-6-sol`; recheck at dispatch, use a suitable different provider for independent review only if exposed, and never invent a mixed roster.

**Exclusive fronts.** Dispatch A, B, C and D concurrently after confirming file ownership. A owns `tests/e2e/scenarios/infra/proxy-redirect-policy-extended.sh`, `tests/e2e/nginx/default.conf` and uniquely named HTTP scenarios for F01–F06. B owns `tests/e2e/scenarios/infra/auth-extended.sh` and uniquely named stream/session scenarios for F09–F12/F15. C owns uniquely named CLI/API scenarios for F13–F14/F16, excluding files owned by another front. D performs read-only fork, workflow, PR, release-version and F17-prerequisite inspection. Each owner reports missing observable outcomes, expected results, teardown and reviewed diff; assign an independent reviewer after each delivery without waiting for other fronts. The main agent coordinates authorized browser actions and task-owned tabs.

**Shared-state critical path.** Children never edit the plan, authoritative evidence report, shared manifest, production Go files, run configurations, candidate executable or Git state. Children do not build, run E2E, control processes, browse through another session or create/run local unit tests. The main agent integrates each reviewed front when its dependencies are ready, serializes shared-file edits and runs real-candidate E2E through the exact-project IntelliJ console. Only one task-owned Compose stack uses port 9999; verify teardown before the next run. Diagnose failures before a changed rerun while independent fronts continue. Before local Windows acceptance, confirm the exact executable produced by the standard Go build; never use an IDE temporary executable or renamed homologation binary. After the final relevant edit, conduct one independent whole-branch review and affected/full aggregates on the exact final SHA.

**Integration order.** Follow §7h for assignments and corrected §7e/§9 for release. Close local F01–F16, review and final aggregates on the frozen candidate; commit/push task-owned changes; then require PR checks for that exact SHA before merge. Verify integration checks before release. Actual published-byte F17 follows publication. Preserve exclusive ownership, no new unit tests and unrelated state.

## 7g. Continuous parallel task queue (2026-12-07, Etc/GMT+3)

**Objective and limits.** Keep every independent acceptance, diagnosis and review front active as early as its own inputs permit; do not manufacture concurrent work from a shared dependency. This updates §7f execution scheduling, not F01–F17 acceptance, release authorization, ownership or §7e ordering. An inactive specialist with no independent deliverable is not kept busy artificially. The main agent retains authority over source-built checks, candidate process/ports, browser, shared files, Git and publication.

**Work-ready queue and ownership.** After an A/B/C owner hands off a file, a different read-only reviewer may inspect it while the remaining owners continue. After a review finding, assign the smallest correction back to that file owner; the main agent may correct a handed-off file only after ownership transfer. In parallel with reviews, delegate read-only investigations of currently distinct gaps (F01/F12 strategy lifecycle; F05 cross-process logs/activity; F09 bidirectional frames and closure; F13–F16 schema/product coverage; Windows child-launch diagnosis; fork workflow readiness). Assign exact files and acceptance questions, and stop duplicated or superseded investigations. When a fresh independent gap appears, dispatch its owner without waiting for unrelated E2E; when an owner finishes, collect its evidence and free its exclusive files.

**Critical path, rather than global waves (details consolidated in §7h).** One coordinator owns the serial runner. Already-reviewed scenarios with compatible setup/input revisions may share one bounded invocation; never wait for an unready unrelated front. Reserve every selected scenario and transitive helper/config/data/manifest/build input until exit, evidence capture and teardown. Reserve all invocation resources, not only port 9999. Concurrent preparation is allowed only outside that set.

**Dependency chain.** Distinct-file preparation and read-only investigations → independent scoped review → one focused serial runner per ready scenario → shared evidence update → final candidate freeze → one whole-branch independent review and affected/full aggregates → verified fork PR/required checks → merge/integration checks → release workflow → published-byte Windows/Linux F17. No step waits for unrelated work unless a real shared-input, ownership or pre-publication dependency requires it. Remain active through verified completion; never report parallelism as evidence of passing tests or publish while required results are PARTIAL.

## 7h. Current coordination policy: bounded continuous flow (2026-12-07, Etc/GMT+3)

### Scope and reconciled evidence

This is the single delivery queue. The current principal coordinates direct project work and its subagents; `session-9b367fdf-47cc-42d6-86e0-5f8b2781f8b3` is a source of historical evidence, not a required execution endpoint. Reconcile current files, visible children, native run evidence and resource reservations before dispatch. Do not duplicate a confirmed live owner or test run. A historical assignment alone neither proves present activity nor blocks unrelated work. No scheduler, hooks, framework, installation or permanent integration is introduced.

At review time, the [functional report](<../../notes/2026-12-05-simplification-functional-results.md>) records PASS for F02–F10/F13/F14; PARTIAL for **F01, F11, F12, F15 and F16**; F17 NOT RUN. Its closing summary omits F01; use row-level evidence and current inputs. These are recorded results, not fresh passes on the dirty tree. Do not reopen covered outcomes to fill agent slots. Final aggregates, required checks and release acceptance remain explicit dependencies. Preserve all existing staged, unstaged and untracked work.

### Recovered execution handoff — historical cutoff 2026-12-07T16:11:53.973Z

This historical evidence prevents unnecessary repetition; it does not establish current agent/process activity or close an acceptance row. The current principal reconciles its applicability against current inputs and resource state. The direct-execution authorization in section 3 supersedes the old review-only coordination model.

- **F11 historical assignment:** `614a30c9-d46e-49c9-a66d-b6b238df226e` was assigned the integrated two-profile scenario in [auth-extended.sh](<../../../tests/e2e/scenarios/infra/auth-extended.sh>). The [recorded assignment](<viking://user/osmar/sessions/dsh-session-9b367fdf-47cc-42d6-86e0-5f8b2781f8b3/history/archive_223/messages.jsonl>) at 2026-12-07T16:05:13.067Z (`msg_f8fabfd8701b4c159688ab41992b0371`, activation `msg_1df1e5b3060a469a8ff68fb88282511d`) forbids child-run tests/build/Compose/process operations. Current source inspection confirms the integrated two-profile scenario is present; validate it before considering further implementation.
- **F12 historical assignment:** preparer `22224866-4e3b-4514-b228-43bba82a63d4` received the [explicit no-launch instruction](<viking://user/osmar/sessions/dsh-session-9b367fdf-47cc-42d6-86e0-5f8b2781f8b3/history/archive_221/messages.jsonl>) at 2026-12-07T15:51:11.895Z (`msg_f59cbcbae3c140fc82681aa1be4a7e26`). That historical child restriction does not revoke the current direct execution request; native validation still requires exact process ownership and reservations. Installed permitted Chromium discovery is preparation, not native crash/recovery acceptance. F01 has no exclusive current owner established by this historical review.
- **F15:** [recorded runner output](<viking://user/osmar/sessions/dsh-session-9b367fdf-47cc-42d6-86e0-5f8b2781f8b3/history/archive_223/messages.jsonl>) `msg_9c84b6d0a18048e7a7a0a29a52141509` shows runner `f15verify202612071604-runner` exited with code `0` at `2026-12-07T16:08:04.244571517Z`, duration `129230ms`, and nine observed persistence assertions. Preserve the warning `tabs did not return to baseline (start 1, end 1)`; equal counts do not prove unchanged tab identities. Service-stop output `msg_dcdfd94fbb694cbfaea9db03f1f19f8f` returned code `0`. Reconcile coverage, cleanup and input identity before reusing this proof; do not repeat the run merely because the matrix has not been updated. Bounded touch/revoke overlap does not prove deterministic stale-writer induction or all of F15.
- **F16:** the original coordinator started the candidate `pinchtab` and `fixtures` services at `2026-12-07T16:08:44.553Z`; [output](<viking://user/osmar/sessions/dsh-session-9b367fdf-47cc-42d6-86e0-5f8b2781f8b3/history/archive_223/messages.jsonl>) `msg_31546d6324084ce1b3275f13b28182f0` reports both healthy. Preserve that ownership until current state is checked; the historical absence of later teardown is not proof of a live stack or a free runner.

### Direct project execution; no DSH self-access dependency

1. Work through the authorized tools bound to `C:/utc/dev/pinchtab`. Inspect the existing candidate, current functional evidence, visible subagents and exact test resources. Reuse the task branch and preserve staged, unstaged and untracked work.
2. Launch independent required assignments together with exact file/resource reservations. The principal integrates results and verifies acceptance; it does not wait for another chat to dispatch work.
3. Validate the already-implemented public behavior before adding code. Correct only demonstrated failures and missing approved outcomes; requalify affected proof after changes.
4. When a resource has a confirmed live owner, preserve that reservation and advance independent work. When current ownership is unresolved, investigate that exact resource through authorized native evidence; hold only the conflicting operation.
5. Do not read DSH launcher credentials, open the host DSH GUI, connect the Harness repository or send messages to another session as a prerequisite for this delivery. The old authentication-handoff procedure is withdrawn. Do not restart, install into or modify the DSH instance hosting this chat. Never place secrets in plans, evidence, prompts or replies.

### Auxiliary Chrome DevTools MCP for testing

On 2026-12-07, the human reported adding the following project MCP entry solely to assist testing:

```json
{
  "chrome-devtools": {
    "command": "npx",
    "args": [
      "-y",
      "chrome-devtools-mcp@latest",
      "--no-usage-statistics",
      "--no-performance-crux"
    ]
  }
}
```

This is auxiliary test support, not a replacement for PinchTab functional acceptance. This documentation change does not install, modify, activate or validate the server. Before complementary access to an existing PinchTab browser, verify that Chrome DevTools MCP targets the exact same authorized agent-owned instance and task-owned tab; the supplied configuration alone does not establish that binding. Preserve the coordinator's browser reservation, human sessions and unrelated tabs. Never use this channel to bypass an access denial or broaden the approved test scope.

### Verified coordination basis

Google discovery included `parallel task scheduling dependencies critical path bounded concurrency backpressure official documentation`, `site.docs.ray.io ray.wait limit pending tasks ray.get loop parallelism` and `site.kanbanguides.org kanban guide control work in progress pull`. Primary sources below were opened and read; search snippets were leads only.

| Verified source | Mechanism applied | Evidence boundary |
|---|---|---|
| [HPC2N task-based parallelism](<https://hpc2n.github.io/Task-based-parallelism/branch/master/motivation/>) | Schedule ready dependency nodes; prioritize work releasing downstream dependencies; remove barriers without a real data/resource dependency. | Established scheduling principles, not measured LLM throughput. |
| [Ray: blocking after submission](<https://docs.ray.io/en/latest/core/patterns/ray-get-loop.html>) and [completion-order processing](<https://docs.ray.io/en/latest/core/patterns/ray-get-submission-order.html>) | Dispatch independent tasks together; process each completed handoff without waiting for an earlier slow task. | Documented runtime examples, applied through DSH notifications without installing Ray. |
| [Ray: limit pending tasks](<https://docs.ray.io/en/latest/core/patterns/limit-pending-tasks.html>) and [The Kanban Guide, May 2025](<https://kanbanguides.org/the-kanban-guide/>) | Pull according to downstream capacity; bound unfinished work, including review/test queues and blocked items; actively unblock and inspect flow. | Consolidated flow practices; no universal optimal agent count. |
| [Anthropic multi-agent research report](<https://www.anthropic.com/research/multi-agent-research-system>) and [official subagent documentation](<https://code.claude.com/docs/en/sub-agents>) | Self-contained assignments, independent contexts, explicit boundaries and concise results. | Vendor delegation evidence; research gains are not PinchTab measurements. The report's prospective asynchronous design is not used as proof. |

[AAIF projects](<https://aaif.io/projects>) were checked: MCP integrates tools/data, Agent2Agent supports cross-platform agent communication, and AGENTS.md guides coding agents. Those summaries do not define this scheduling policy or require a new integration. [ISO/IEC/IEEE 29119-3:2021](<https://ieeexplore.ieee.org/document/9591577/>) public abstract/scope were consulted for test documentation; the full normative text was not inspected and compliance is not claimed. [Playwright Test Agents](<https://playwright.dev/docs/test-agents>) supplies implementation conventions for setup, steps, expected outcomes and distinct planning/generation/repair roles, not a universal standard or permission to install tools or skip failures.

### One queue and bounded work

The coordinator is the sole writer of the existing task list and functional report; do not create a competing status document. Each task records: ID, required outcome, predecessor IDs, owner/agent and attempt ID, exact writable files, allowed actions, read/write/resource reservations, input revision including dirty changes, expected result, evidence destination and next handoff. Resolve exact files before dispatch; directory-wide ownership is insufficient. Reuse current authorization and installed execution skills without introducing another approval for covered work.

Task states are READY → ACTIVE → REVIEW → READY_TO_RUN → RUNNING → VERIFIED. Read-only investigations end at VERIFIED when their scoped answer/evidence is checked; they do not make an F-row PASS. Functional tasks require reviewed preparation, observed outcomes and cleanup. A defect returns its package to ACTIVE with evidence. BLOCKED records the missing dependency/capability, responsible owner and resumption condition. Match notifications to task/attempt/input identity; a superseded result cannot verify a newer attempt.

Start with up to three independent specialist tasks and three started-but-unfinished acceptance packages, including ACTIVE, REVIEW, READY_TO_RUN, RUNNING and BLOCKED. This is an initial capacity budget, not a permanent limit on subagents. At each scheduling event, increase useful parallel work when exact independent scopes, available tools and downstream review/execution capacity support it; record the resource justification. Preparation completion frees agent capacity but not the package's unfinished-work slot. Give freed capacity to ready review, correction and unblocking immediately. Do not wait for batch waves, hide blocked work, invent work to fill seats or leave required independent work idle behind an unrelated blocker.

Across all owners, allow at most two lightweight native IDE reads in flight and one mutation reservation on the shared IDE. Grant slots explicitly; agents continue offline analysis on already-read inputs while another owner uses the IDE. A child must receive and acknowledge its exact write reservation before editing. The principal may assign the sole runner/process reservation to one validation subagent with exact commands, inputs, evidence collection and cleanup scope; no other owner executes against those resources until release. Assign browser actions only with explicit ownership of the authorized candidate instance and task-owned tabs. Git integration and publication remain principal-owned. These are coordinated reservations, not automatic locks. Reconcile uncertain effects before reassignment. No OS console, local unit tests or unrequested environment changes.

### Remaining work and dependencies

Logical fronts are not simultaneous launch requirements. Reconcile existing coverage and ownership first; assign only uncovered, unowned work.

| Front and owner | Next independently verifiable deliverable | Existing boundary and prerequisites |
|---|---|---|
| P01-12 — routing/recovery specialist | Close remaining F01 per-strategy routing and F12 recovery/explicit-stop outcomes, with distinct assertions and shared setup. | Start from `tests/e2e/scenarios/infra/orchestrator-extended.sh`, existing native F12 configurations and recorded lifecycle evidence. Reserve exact input files and native processes. The principal may delegate validation to the sole assigned process owner. The prepared always-on and autorestart configurations share child ports 19876–19877 and must not run simultaneously. |
| P11 — isolation validation specialist | Run and verify the already-implemented two-profile concurrent session/stream scenario, including failure and A revocation without affecting B. | Current `tests/e2e/scenarios/infra/auth-extended.sh` contains the two-profile setup and ownership assertions. Start with the focused existing case; add code only for a proven failure or missing required outcome. Shared manifests/Compose and result paths stay reserved to the sole runner owner. |
| P15 — persistence specialist | Identify and close only elevation/touch/snapshot outcomes still missing after F10 and persistence proofs. | Reconcile `tests/e2e/isolated/infra/simplification-session-persistence-extended.sh` and its config/Compose inputs with the current owner. An isolated filename does not permit another concurrent runner. |
| P16 — product-flow specialist; one assigned browser owner | Validate uncovered dashboard and cross-surface F16 outcomes on the actual candidate. | Reuse `tests/e2e/scenarios/cli/simplification-product-surface-extended.sh` and API/CLI/MCP evidence. Verify exact candidate browser/tab identity and reserve it exclusively. F16 download means the product feature; release asset acquisition belongs to F17. |
| R(package) — independent reviewer | Review each stable handoff against required outcomes and ownership; return evidence and specific repairs. | Different from the implementation owner; no moving input set. Begin on that package's completion, not after unrelated fronts. Review stays inside its package's unfinished-work slot. |
| A — sole assigned validation owner | Resolve the recorded Docker-smoke runner invocation mismatch and finish required runner suites. | Direct smoke-script passes do not replace the incomplete runner lane. Reconcile current runner/shell contract through the exact-project IDE; use actual selected steps/build-reuse rules, not an assumed 6/6 total. The principal retains integration and final acceptance. |
| Final source closure — coordinator | Freeze candidate; finish whole-candidate review and required local aggregates; commit/push task-owned changes. | Waits for applicable F01–F16, runner qualification and local acceptance. Committed inputs must match tested inputs. |
| Integration/release/F17 — coordinator | Exact-SHA PR checks, merge, integration checks, publication, then actual published-byte acceptance. | Each stage requires its predecessor's verified outcome. Historical prior-release download failure does not block source integration or publication. |

Each functional package follows input/owner reconciliation → preparation → independent review → shared wiring/review when needed → READY_TO_RUN → one reserved run → evidence/cleanup → VERIFIED. Repairs cycle only affected work. Final closure joins required outcomes; it is not a barrier between independent preparation/review tasks. Whole-candidate read-only review may overlap final aggregates only when supported by the native execution channel and both use frozen inputs. A resulting source/config change invalidates affected proof and requires final aggregate requalification.

### Active dispatch

1. On start/resume, restore only missing current evidence and reconcile owners. Prioritize a ready task that releases a required dependency; then fill the next runner slot; then select the oldest ready independent required task. Without measured durations, call this dependency priority, not a measured longest path. Do not interrupt safe running work just to reshuffle priorities.
2. Dispatch selected independent assignments together, then continue useful coordinator work. Provide bounded inputs, exact deliverable, reservations and prohibited effects rather than copying the whole historical chat. Verify actual provider/model availability when selecting routes; never invent presets or add a mandatory integration.
3. On each completion, validate its attempt/input identity, record the handoff, release confirmed reservations and schedule independent review immediately. Process completions in arrival order. Drain review, ready-to-run and correction work before pulling another package when unfinished-work capacity is full.
4. While a run is active, prepare/review unrelated work outside its reserved inputs. Group already-reviewed compatible scenarios in one bounded invocation when candidate/setup/resource contracts match. Do not wait for an unready unrelated front or force a fresh build/teardown for each assertion. Preserve final aggregate requirements.
5. On failure, capture the actual stage, output and input identity before correction. Route the defect to its sole owner, re-review changes and requalify affected proof. Do not repeat an unchanged failing attempt, weaken expected results or hide skips. A repeated symptom without new evidence needs a different authorized investigation.
6. On blocked work, record the exact resumption condition and advance independent work. On cancellation, confirm terminal status and reconcile uncertain edits/processes before ownership transfer. When only child results remain, end the turn and use completion notifications; do not poll or sleep. Collect running IDE work through its native run/evidence handle; never launch a duplicate.
7. On start/resume and after every handoff, dependency change, failure and runner release, identify required independent READY work, check ownership and downstream capacity, and dispatch immediately when both permit it. Do not wait for the next human message or an unrelated task. When no task can advance, record the actual dependency or reservation preventing dispatch. Keep independent reconciliation and preparation moving during an access failure without duplicating the executor. Idle capacity behind a real serial constraint is acceptable; speculative tasks and agent counts are not progress.

### Runner reservation and evidence lifetime

Reserve the entire invocation from selection/build through exit, evidence capture and teardown: all selected scenarios, transitive helpers/config/data, manifests, Dockerfiles/build inputs, executable/images, Compose projects/volumes, used ports and fixed result/log paths. Current multi-Compose configuration includes ports in 9993–9999; determine the selected run's exact set instead of assuming only 9999. Live-mounted E2E files stay frozen even before their turn executes. Production edits during a build can invalidate image provenance.

Exactly one assigned owner holds the runner/process reservation, including when delegated to a validation subagent. Stage and review shared wiring before the run. Other subagents prepare and review independent work outside its verified dependency set; no concurrent IDE-heavy operation may invalidate the run. Before replacing a process, revalidate PID, executable, command line and target/port ownership, then verify predecessor exit. Preserve host DSH, human browser/profiles, unrelated containers/processes and data.

Capture bounded summary/assertions and input identity before cleanup can destroy evidence; verify exit and owned cleanup, append that result to the same per-run record, update the ledger, then release the reservation. Only then start the next invocation, which may overwrite fixed summaries. An IDE timeout with unknown execution state keeps the reservation held until observation resolves it. Matching HEAD alone does not establish matching dirty inputs.

### Closure and observable efficiency

Follow corrected §7e/§9: local F01–F16, review and final aggregates on frozen inputs; task-only commit/push; exact-SHA PR checks; merge/integration checks; publication; actual published Windows/Linux F17. Source/config corrections repeat affected proof and final aggregates. A documentation-only amendment does not itself invalidate functional evidence; preserve required checks for every pushed SHA.

Record actual ready/start/handoff/run/end events in the existing queue/report. Use unfinished-work count, verified outcomes per period, unfinished-item age and cycle time, together with review/run waiting, duplicate effort and rework, to choose what to unblock. Preparation is not functional acceptance. Do not infer saved time or project speedup from agent counts. The plan applies established mechanisms; realized improvement requires execution evidence.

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

Release sequencing follows corrected §7e and §7h: local F01–F16, final aggregates and independent review; task-only commit/push; required checks on that SHA; merge/integration checks; publication; actual published-byte F17. Prior-release download capability is not a publication prerequisite.

1. Verify the exact fork, authenticated account, write permission and branch protection using authorized channels. Native IDE Git handles supported repository operations; the IDE console is limited to approved gaps. GitHub web operations use the authorized browser. Do not assume GitHub CLI/API tooling or credentials exist.
2. Commit only task-owned changes with focused messages. Push the task branch, create one PR targeting this fork's `main`, and capture its identity. Recover existing PR/run state before repeating an uncertain action.
   - The current `.gitignore` ignores `/docs/`. When committing the requested plan and final evidence report, stage those exact approved files explicitly through the supported Git operation for ignored files. Do not remove the broad ignore rule or stage the whole documentation tree. Keep raw reports/logs outside the commit.
3. Observe actual required checks for the PR SHA, not just the YAML list. Repair failures within scope and repeat checks. Do not merge while required checks are pending/failed or a substantive review finding remains.
4. Merge through the repository's supported method. Verify the merged main SHA and resulting integration checks. If main advanced, reconcile, rebuild and repeat affected validation; do not release a different untested source revision.
5. Dispatch `release.yml` on main with version without the `v` prefix. Record workflow run ID and source SHA; follow the same run until completion. The workflow validates VERSION, main identity and tag absence, builds before tagging and refuses existing tags.
6. Confirm the exact release job and every required predecessor succeeded. Confirm the public release/tag resolves to the intended source revision. An accepted dispatch is not a successful deploy.
7. Verify the published asset inventory: `pinchtab-linux-amd64`, `pinchtab-linux-arm64`, `pinchtab-darwin-amd64`, `pinchtab-darwin-arm64`, `pinchtab-windows-amd64.exe`, `pinchtab-windows-arm64.exe` and `checksums.txt`. Inventory alone does not prove byte integrity.
8. Use an authorized artifact-download capability to obtain the actual GitHub assets after publication; confirm nonempty bytes, recompute SHA-256 values against `checksums.txt` and verify the release version. If no such capability is exposed, recover it through supported configuration; do not replace artifact verification with an HTTP client/browser bypass or a local rebuild. A failed post-publication download leaves F17 unverified and does not retroactively claim the release passed acceptance.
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
