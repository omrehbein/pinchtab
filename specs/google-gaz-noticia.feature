# language: en
@GOOGLE-GAZ-NOTICIA
Feature: Discover and summarize the main GAZ news article through Google
  Version: 1.1.
  Execute through the isolated project MCP pinchtab-dev.
  The companion google-gaz-noticia.md defines the required execution procedure,
  stop conditions and evidence contract; these are local PinchTab conventions.
  This specification does not imply a passing execution or a Cucumber runner.

  Background:
    Given the native APPLICATION - PinchTab bridge is running with its isolated configuration
    And the project MCP pinchtab-dev is available with a task-owned browser tab
    And browsing is public and unauthenticated

  Scenario: Read the main article reached through the Google search form
    Given Google is open at "https://www.google.com/" in the task-owned tab
    When I submit "gaz noticias" through the Google search field using Enter
    Then Google displays results for "gaz noticias"
    When I click the observed GAZ result link targeting "gaz.com.br"
    Then the GAZ homepage is reached through that click
    When I identify the main headline from current page evidence and click its article link
    Then the corresponding article page is reached through that click
    When I read the article body and verify its actual URL and title
    Then I provide a summary grounded in that article with at most 10 words
    And I cite the actual article URL
