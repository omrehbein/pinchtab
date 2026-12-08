# GOOGLE-GAZ-NOTICIA — PinchTab execution guide

The reusable behavior specification is [google-gaz-noticia.feature](google-gaz-noticia.feature), version 1.1, written in official Cucumber Gherkin syntax. This companion preserves the local execution procedure, safety rules and evidence requirements. The agent executes through PinchTab MCP; no Cucumber runner or step-definition implementation is installed. A previous execution was blocked; conversion is not a passing result.

## Environment and prerequisites

- Execute IntelliJ `BUILD - All Platforms`, then run exactly `C:\utc\dev\pinchtab\bin\windows-amd64\pinchtab.exe` with bridge and an isolated local configuration. Keep its profile, port and credentials separate from the Harness plugin.
- Use only the project's exposed MCP pinchtab-dev browser tools. Do not substitute the Harness plugin, CLI, direct HTTP or another browser.
- Before navigating, verify that pinchtab-dev points to the candidate endpoint; call `list_tabs`; record `instanceId`; correlate it with the candidate PID, executable, command line, port and `PINCHTAB_CONFIG` as required by the [agent functional validation guide](../docs/guides/agent-functional-validation.md). If the MCP reaches the plugin-managed instance or correlation is missing, record `BLOCKED`; successful browsing does not validate the build.
- Record the verified build path, size and SHA-256. Record the action engine returned by each action; never infer it from the tool name.
- Public unauthenticated browsing only. No account operations, purchases, submissions other than the search query, installations or configuration changes.
- Identify a task-owned tab using list_tabs. Reuse that tab; if none exists, create one for this execution. Retain the exact returned tabId. Never reuse human tabs.
- Test data: Google URL https://www.google.com/, query `gaz noticias`, expected destination domain gaz.com.br. News content is dynamic; do not hard-code an article.

## Procedure implementing the Gherkin steps

All snapshots explicitly set interactive: true and compact: true. All tab-scoped calls use the retained tabId. Serialize operations. Use refs from the latest observation immediately; do not insert another snapshot between discovery and action.

| Step | Action | Expected result / next-step condition |
| --- | --- | --- |
| 1 | Navigate the task tab to https://www.google.com/. | Google loaded; confirm tab identity after navigation. |
| 2 | Take a snapshot and identify the search combobox by role and name. | Current actionable reference for the search field. |
| 3 | Type gaz noticias into that reference. | Tool confirms typing into the intended field. |
| 4 | Press Enter. | Google results for the submitted query load. |
| 5 | Take a snapshot. Select the result with role link identifying GAZ and gaz.com.br. | Evidence identifies the actual link, not its heading or StaticText child. Do not replace this with get_text + find. |
| 6 | Click the observed link with waitNav: true. | GAZ homepage reached through the click. |
| 7 | Take a snapshot and identify the main headline from the page's prominence/structure. | Current link reference for the main article. If ambiguous, obtain bounded structured page/layout evidence; never assume the first link is the headline. |
| 8 | Click that article link with waitNav: true. | Article page reached through the click. |
| 9 | Read with get_text using a sufficient limit. | Verify actual URL, title and article body; obtain missing content if truncated. |
| 10 | Summarize the article in at most 10 words and cite its actual URL. | Summary grounded in the opened article, not search snippets. |

## Stop and recovery rules

- After an action error, take a compact snapshot to reconcile actual page state before concluding the outcome.
- On element_occluded with not-dispatched and unchanged origin, stop dependent steps and record BLOCKED. Never force the click, substitute a target, navigate directly to the extracted URL, change engine or retry unchanged evidence.
- On an expired reference, obtain a fresh snapshot and use the current reference. Never reuse superseded refs.
- At CAPTCHA, login or a consent wall requiring human intervention, hand off the task-owned tab through the authorized channel. Resume only after human confirmation.
- Never summarize an unopened article, Google snippets or an AI overview as the article.
- Do not alter product code or browser settings to make this scenario pass. Report product failures separately from automation and environmental failures.

## Expected Results and Acceptance

PASS requires every procedure step and expected result: search submitted through the form, GAZ opened by click, main article selected by evidence and opened by click, article body read, cited summary at most 10 words. Reproducing the known failure is not acceptance. Report BLOCKED when a guard or prerequisite prevents continuation; report FAIL when a verified product outcome violates the expectation. Mark remaining steps NOT RUN.

## Execution evidence (separate from this scenario)

Write one report per requested execution, separately under tests/manual/results/google-gaz-noticia/<timestamp>.md; do not create a report merely when reading this scenario. Never overwrite an earlier execution.

Record:

- Scenario ID/version, timestamp with timezone, environment/endpoint, generated binary path, size and SHA-256, PID and command line, `PINCHTAB_CONFIG`, MCP namespace, `instanceId` correlation and task tab ID.
- Ordered calls: tool name, arguments, returned response, previous observable evidence and next-step criterion. Preserve raw returns before presentation filtering; redact secrets and incidental personal data explicitly. Do not record private reasoning.
- Engine and dispatchStatus when returned; final observed URL/title; PASS, FAIL or BLOCKED and NOT RUN steps.
- Article URL and summary only if the body was actually read.
- Cleanup: close only task-created tabs when requested; leave the user's Run/Debug and unrelated processes untouched.

Historical diagnostic signature: HTTP 409, element_occluded: top=span, dispatchStatus: not-dispatched, engine internal-dev-tools-chrome-js-fallback on the Google → GAZ click. This is evidence from a previous run, not an expected successful outcome.

## Format and sources

- [Cucumber Gherkin reference](https://cucumber.io/docs/gherkin/reference/): authoritative syntax for the `.feature` specification, including Feature, Background, Scenario and Given/When/Then.
- [GivenWhenThen dataset](https://zenodo.org/records/17573782): evidence of real-world Cucumber adoption, not a ranking of formats used by AI agents.

The `specs/` directory, this companion guide, PinchTab tool procedure and report location are local conventions, not requirements of Gherkin. The format is independent of the AI provider; it is not claimed to be a universal mandate or the worldwide market leader. Sources checked on 2026-11-27. No dependencies, new skills or AGENTS.md changes are required.
