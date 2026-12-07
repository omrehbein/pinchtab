# Functional test template

## Identity and scope

- Scenario ID/title/version:
- Requirement and expected observable result:
- Candidate revision and binary SHA-256:
- Date/time and time zone:

## Run and configuration

- Default Run: `TESTS - PinchTab - E2E` ([definition](../../.run/tests/PinchTab-E2E.run.xml)).
- Default source: [config/pinchtab.json](config/pinchtab.json).
- Effective `PINCHTAB_CONFIG` and source SHA-256:
- Suite/filter and exact arguments:
- Atypical scenario only: dedicated `TESTS - PinchTab - <Scenario>` Run, configuration path, reason and complete differences from the default. Create the pair before execution; never improvise another acceptance JSON.

## Preconditions

- Owned environment, endpoint, processes and profile:
- Required capabilities verified against effective configuration, including `security.allowCookies` for cookie scenarios:
- Local pages and synthetic persistent data prepared:
- Windows candidate: project-root `pinchtab.exe` from `go build ./cmd/pinchtab`, with SHA-256; no second active candidate:
- Existing process identity (PID, executable, command line, creation time, port) and predecessor/child exit checked before replacement:
- Restrictions, including no local unit tests when requested:

## Procedure and results

| Step | Action | Expected result | Observed result | Evidence | Status |
|------|--------|-----------------|-----------------|----------|--------|
| 1 | | | | | NOT RUN |

## Exit and preservation

- Overall PASS / FAIL / BLOCKED / NOT RUN and reason:
- Verified exit of task-owned project-root `pinchtab.exe`, child and bound port after test; Docker runs: Compose stack empty:
- Remaining gaps, cleanup and retained synthetic state:
- Unrelated processes, human data and active DSH preserved:

Keep reports separate from this reusable template. Follow the [configuration contract](CONFIGURATION.md); never record secret values.
