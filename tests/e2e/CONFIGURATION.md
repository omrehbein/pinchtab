# Test configuration and Run contract

## Standard functional run

Use [TESTS - PinchTab - E2E](../../.run/tests/PinchTab-E2E.run.xml) for ordinary functional tests. It runs the existing Go runner with `e2e --suite basic`, without invoking Go unit tests. The single default configuration is [pinchtab.json](config/pinchtab.json). Both E2E Compose stacks mount that source read-only and copy it into the container configuration directory. The runtime copy is not another source of defaults.

Always set `PINCHTAB_CONFIG` explicitly in a new functional Run. Never inherit a user configuration, reconstruct a minimal acceptance JSON, use `--yolo`, or silently enable individual endpoints after failure. The default already enables cookies and the other E2E capabilities. Preserve production defaults. Existing Go unit-test Runs and Dashboard tests are not server-launch configurations.

## Atypical runs

When a scenario needs different platform paths, lifecycle policy, permissions, ports or persistence, create a named Run in `.run/tests/` using `TESTS - PinchTab - <Scenario>`, folder `TESTS`, the project working directory and the existing native Go Application structure. Pair it with one explicit configuration under `tests/e2e/config/`. Start from the default, retain unaffected settings, document each intentional difference and review those differences when the default changes. Do not modify the default for an exceptional case.

[Auto-Restart](../../.run/tests/PinchTab-Auto-Restart.run.xml) starts the candidate server, not the F01–F18 matrix. Its [configuration](config/pinchtab-auto-restart.json) retains the default security capability flags, scheduler settings, navigation timeout and tab limit. Intentional differences:

- Loopback port 19871 and the existing acceptance state/profile directories preserve separation from DSH.
- Installed Windows Chrome and the repository extension replace container-only paths.
- Headless mode, profile `acceptance-a` and `noRestore: false` support persistence checks.
- `simple-autorestart`, five retries and a 30-second backoff support explicit-stop checks.
- Navigation, download and attach host lists contain only loopback addresses, excluding container DNS names and external test hosts.

JSON paths resolve relative to the containing directory. The fixed `e2e-token` is synthetic test data, not a production credential. Never use these permissive configurations with human profiles or expose them outside the intended local environment.

The [native Debug template](../../configs/pinchtab-debug.json) belongs to `APPLICATION - PinchTab` and the project MCP environment; it is not the E2E default and does not identify the binary required for acceptance. Do not overwrite that active configuration while preparing acceptance tests.

## Local MCP test credential

After building the generated Windows binary, run [RUN - Generate Test Session Credential](../../.run/tests/Generate-Test-Session-Credential.run.xml) against the already-running local test server. The Run executes [scripts/testing/generate-test-session.ps1](../../scripts/testing/generate-test-session.ps1), reuses or creates the synthetic `session-auth-functional` profile, creates an active session and writes the credential only to ignored `.tools/pinchtab-debug/test-session.env`. It never writes the token to Run output or a tracked file. Set the local MCP `PINCHTAB_SESSION` from that file, reload the MCP registration and verify one harmless authenticated call before the scenario. Each execution creates a new session; revoke obsolete session IDs manually.

## Preparation and evidence

Use the [scenario template](TEST_TEMPLATE.md). Record Run name, source config path and SHA-256, candidate revision/binary hash, effective endpoint, owned process/profile, required local pages, results and gaps. Provision authorized synthetic data before testing; missing prerequisites are not new permission requests. Tool-policy denials never authorize bypass.

For locally built Windows acceptance runs, execute IntelliJ `BUILD - All Platforms` and run exactly `C:\utc\dev\pinchtab\bin\windows-amd64\pinchtab.exe`. Use only this task-owned build output for acceptance; rebuild it for each source candidate, never retain numbered or renamed copies as active test servers. Before building, replacing or starting it, enumerate existing test-owned PinchTab processes and validate each PID, executable path, command line, creation time and bound port. If a previous task-owned candidate is active or holds the executable, stop that verified process and its task-owned child only, confirm both have exited and the port is free, then overwrite and launch exactly one candidate with the selected configuration. Never stop the DSH PinchTab, unrelated applications, shared infrastructure or a process whose ownership cannot be proven. For MCP-driven validation, verify that the selected project MCP endpoint points to this candidate, call `list_tabs`, record its `instanceId`, and correlate that identifier with the verified PID, endpoint, port and `PINCHTAB_CONFIG` before the first functional action. An operation through the plugin-managed instance or any uncorrelated instance does not validate the generated binary; mark the build-validation scenario `BLOCKED`. Follow the [agent functional validation guide](../../docs/guides/agent-functional-validation.md). At the end of each test, stop the verified test-owned candidate and child, confirm exit and release of its port; preserve logs and synthetic results. The Docker E2E runner uses its container-built PinchTab and Compose teardown instead of this Windows executable; serialize the runner so only one task-owned Compose stack uses its fixed ports at a time. A JSON edit alone does not prove it was loaded. Verify harmless operations for required capabilities. Preserve DSH, unrelated servers, human profiles and historical evidence. Do not execute local unit tests when prohibited by the task.

## References

[ISO/IEC/IEEE 29119-3](https://ieeexplore.ieee.org/document/9591577/) is the normative test-documentation reference; only its public abstract and scope were consulted, so no compliance is claimed. [Playwright Test Agents](https://playwright.dev/docs/test-agents) illustrates reusable setup and Markdown plans as implementation conventions, not universal standards. Keep the existing PinchTab tools and Go runner; no new integration is required.
