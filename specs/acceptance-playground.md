# Acceptance playground — PinchTab execution guide

Specification: [acceptance-playground.feature](acceptance-playground.feature), version 1.0.
Playground: [acceptance.html](../tests/e2e/fixtures/acceptance.html).

## Scope and setup

The specification covers the controls in the existing HTML: plain, open shadow DOM, nested shadow DOM, slotted modal content, modal opening/closing, real overlays, disabled/hidden controls and modal-blocked background. It does not claim to cover transport fault injection, phase recovery or the complete product suite.

Use only the isolated project MCP pinchtab-dev and a task-owned browser tab. On Windows AMD64, execute IntelliJ `BUILD - All Platforms` and start exactly `C:\utc\dev\pinchtab\bin\windows-amd64\pinchtab.exe`. Before the first browser action, verify the MCP endpoint, call `list_tabs`, record `instanceId`, and correlate it with the candidate PID, executable, command line, port and `PINCHTAB_CONFIG` under the [agent functional validation guide](../docs/guides/agent-functional-validation.md). A plugin-managed or uncorrelated instance leaves the scenario `BLOCKED`, even when the browser action succeeds. Verify the actual served URL and build identity; do not assume a historical port. If the playground is unavailable, record BLOCKED rather than substituting another page. No server launch, dependency installation or configuration change is implied by reading this guide.

The HTML is a self-contained repository test asset, with no external dependencies. The existing [E2E Compose service](../tests/e2e/docker-compose.yml) mounts this directory read-only into its fixtures nginx server. From the repository root, an operator with Docker available can start that service with `docker compose -f tests/e2e/docker-compose.yml up -d fixtures`. Within that Compose network its URL is http://fixtures:80/acceptance.html. This hostname is not a Windows-host URL: the existing service does not publish a host port. A native PinchTab browser needs an approved local static server serving tests/e2e/fixtures; record and verify its actual URL before execution. Do not silently use a container-only URL for a native browser. Starting the fixtures service alone does not configure the project MCP to use a container browser.

Reload the verified playground before each scenario and each Examples row. Confirm #events displays `No events` and the application-state display is empty before any setup click. Open the modal once for modal scenarios and record its separate open event. Each Examples row is an independent case (13 cases total).

## Actions and observations

Use current snapshot references for visible controls. Retain the exact tabId and serialize actions. For hidden controls absent from the accessibility snapshot, use the verified fixture selector #hidden through the ordinary guarded MCP click; do not reveal it. Map the other targets to their actual rendered names and shadow-root structure, not invented selectors.

Read #events, #application-state and #trace independently after each action. The event record's effect field counts events; it is not the independent application-state counter. Missing counter keys mean zero. For open/close, use the dialog open state and event counts because the HTML does not create application-state counters for those controls.

Capture the actual MCP response, isTrusted and event ordering from the page. The standard route has no engine selector or dispatchStatus field. Do not infer trust from success. For fragment cases, verify multiple nonempty client rectangles and a union center outside the link before the click; preserve both event and application-state counters after reload. Record the observation interval and check the counts again later without another activation; this proves stability only over that interval. Never claim indefinite absence of duplicates.

For occlusion, hidden and modal-background guard cases, a refusal is expected, not a blocked scenario, when the intended guard is verified and both counters remain unchanged. The disabled case instead requires that the control stays disabled, records no click event and produces no application-state change, including the later observation. An explicit refusal is not required: `clicked: true` means the routine completed without error, not that the control activated, as defined in [Click delivery and observed effect](../docs/reference/click.md#delivery-and-observed-effect). Record the actual response separately; do not infer activation from it. A missing target or unavailable tool does not prove a visibility guard; record BLOCKED when the intended target cannot be addressed. Stop on uncertain dispatch and reconcile current state; never repeat an activation to make the result pass. Never bypass overlays, force dispatch, alter DOM or change engines to evade a refusal.

## Results and evidence

PASS requires every expected result for the case. A verified outcome violating an expectation is FAIL. An unmet prerequisite is BLOCKED; remaining dependent steps are NOT RUN. Preserve the MCP response and observed page state separately, including discrepancies.

On a requested execution, create a separate report under tests/manual/results/acceptance-playground/<timestamp>.md. Record timezone, scenario tag and Examples row, source page/served URL, generated binary path, size and SHA-256, PID and command line, `PINCHTAB_CONFIG`, endpoint and port, MCP namespace, `instanceId` correlation, tabId, ordered tool arguments and returns, initial/final event and application-state counts, trace and later observation. Redact secrets and incidental personal data; do not record private reasoning. Do not overwrite historical results or treat earlier acceptance status as a new pass. Leave the user's Run/Debug and unrelated tabs untouched.

## Standard

The .feature file follows the [official Cucumber Gherkin syntax](https://cucumber.io/docs/gherkin/reference/). The specs directory, companion guide and report location are local conventions. Execution remains agent-driven through PinchTab, without installing Cucumber or step-definition code. The HTML includes multiline links with separated fragments and a complete overlay; historical reports remain unchanged.
