# Tests

Functional test Runs must use the [standard configuration contract](e2e/CONFIGURATION.md) and [test template](e2e/TEST_TEMPLATE.md). Ordinary E2E Runs use the same [default configuration](e2e/config/pinchtab.json); atypical scenarios require a named Run paired with an explicit scenario configuration before execution.

## Agent-executed browser scenarios

Agent-executed browser scenarios use official Cucumber Gherkin syntax in `.feature` files under `specs/`. The directory is a local convention. Agents execute through PinchTab MCP; no Cucumber runner, step-definition code or new dependencies are installed. Companion Markdown guides preserve local procedures and stop rules. Execution reports remain separate from reusable scenarios.

- [GOOGLE-GAZ-NOTICIA](../specs/google-gaz-noticia.feature): Google search form → GAZ → main news article, using the isolated project MCP. The [execution guide](../specs/google-gaz-noticia.md) contains prerequisites, the tool procedure, stop rules and the execution-report convention.

- [ACCEPTANCE-PLAYGROUND](../specs/acceptance-playground.feature): 11 cases using the existing acceptance.html playground, covering plain/shadow/nested controls, slotted modal content and activation guards. See the [execution guide](../specs/acceptance-playground.md).
