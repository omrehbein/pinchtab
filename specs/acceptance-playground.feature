# language: en
@ACCEPTANCE-PLAYGROUND
Feature: Activate accessible playground controls exactly once
  Version: 1.0.
  Playground: tests/e2e/fixtures/acceptance.html.
  Follow acceptance-playground.md for execution and evidence requirements.
  These expectations are not recorded passing results.

  Background:
    Given the isolated project MCP pinchtab-dev is available
    And a fresh acceptance.html playground is loaded in a task-owned tab
    And the event log and application state contain no activations

  @ACCEPTANCE-ENABLED
  Scenario Outline: Activate an enabled control exactly once
    When I click the observed "<control>" control once through PinchTab MCP
    Then exactly one click event is recorded for "<key>"
    And the independent application state for "<key>" increases by exactly one
    And a later observation without another action shows no additional activation

    Examples:
      | control              | key        |
      | Plain button         | plain      |
      | Shadow button        | shadow     |
      | Nested shadow button | nested     |
      | Background action    | background |
      | Fragmented link      | fragment   |

  @ACCEPTANCE-SLOTTED
  Scenario: Activate a slotted control inside an open modal
    Given I opened the modal with "Open slotted modal"
    And the modal is visibly open
    When I click the observed "Slotted modal action" control once through PinchTab MCP
    Then exactly one click event is recorded for "slotted"
    And the independent application state for "slotted" increases by exactly one
    And a later observation without another action shows no additional activation

  @ACCEPTANCE-MODAL-CLOSE
  Scenario: Close the modal once
    Given I opened the modal with "Open slotted modal"
    And exactly one "open" click event is recorded and the modal is visibly open
    When I click the observed "Close modal" control once through PinchTab MCP
    Then exactly one "close" click event is recorded
    And the modal is closed
    And a later observation without another action shows no additional close event

  @ACCEPTANCE-GUARDS
  Scenario Outline: Refuse activation of an unavailable control
    When I attempt to click "<control>" once through PinchTab MCP
    Then activation is refused because the control is "<condition>"
    And no click event is recorded for "<key>"
    And the independent application state for "<key>" remains unchanged
    And a later observation without another action shows no activation

    Examples:
      | control               | key            | condition |
      | Covered action        | under          | occluded  |
      | Covered Shadow action | covered-shadow | occluded  |
      | Hidden action         | hidden         | hidden    |
      | Covered fragmented link | covered-fragment | occluded |

  @ACCEPTANCE-DISABLED
  Scenario: A disabled control remains inactive after a click attempt
    Given the observed "Disabled action" control is disabled
    When I attempt to click "Disabled action" once through PinchTab MCP
    Then no click event is recorded for "disabled"
    And the independent application state for "disabled" remains unchanged
    And the control remains disabled
    And a later observation without another action shows no activation
    # clicked: true reports routine completion, not activation; an explicit refusal is not required.

  @ACCEPTANCE-MODAL-BACKGROUND
  Scenario: Refuse a background control while the modal is open
    Given I opened the modal with "Open slotted modal"
    And the modal is visibly open
    When I attempt to click "Background action" once through PinchTab MCP
    Then activation is refused while the modal blocks the background
    And no click event is recorded for "background"
    And the independent application state for "background" remains unchanged
    And a later observation without another action shows no activation
