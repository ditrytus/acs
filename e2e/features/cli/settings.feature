Feature: a project setting reaches scripts and prose
  A library declares the values it needs and the project supplies them.
  Every check, action and probe sees them, and a prose file names one
  and gets the value.

  Background:
    Given a fixture project with the e2e profile

  Scenario: a declared setting with no value is refused
    Given the library profile declares the setting "review_team" as "the team that reviews a PR"
    And the project supplies no settings
    When the human runs acs check
    Then it refuses
    And the output names the setting, the library profile file and the project file

  Scenario: a value with no declaration is warned and passes
    Given the project supplies the setting "review_team" with the value "platform"
    And no profile declares it
    When the human runs acs check
    Then it passes
    And the output warns that the setting has no declaration

  Scenario: a check, an action and a probe each see the value
    Given the library profile declares the setting "review_team" as "the team that reviews a PR"
    And the project supplies the setting "review_team" with the value "platform"
    And the hand-over transition has a check, an action and a trigger probe that each record their environment
    When the developer hands over the task
    Then each of the three recorded ACS_SETTING_REVIEW_TEAM as "platform"

  Scenario: a note names a setting and the prompt carries the value
    Given the library profile declares the setting "review_team" as "the team that reviews a PR"
    And the project supplies the setting "review_team" with the value "platform"
    And the reviewer's note for in-review says "ask the {{setting.review_team}} team"
    When the reviewer's prompt is composed
    Then it says "ask the platform team"

  Scenario: a reference to a setting with no value fails composition
    Given the reviewer's agent file says "ask the {{setting.review_team}} team"
    And the project supplies no settings
    When the reviewer's prompt is composed
    Then it fails
    And the output names the agent file and the setting

  Scenario: a project with no settings is unchanged
    Given the project supplies no settings
    And no profile declares one
    When the human runs acs check
    Then it passes
    And the output has no line about settings

  Scenario: a setting written with a leading tilde reaches a check expanded
    Given the library profile declares the setting "wiki" as "the root of the knowledge base"
    And the project supplies the setting "wiki" with the value "~/notes"
    And the hand-over transition has a check that records its environment
    When the developer hands over the task
    Then the check saw ACS_SETTING_WIKI as the home directory followed by "/notes"

  Scenario: a setting written with a leading tilde reaches the prompt expanded
    Given the library profile declares the setting "wiki" as "the root of the knowledge base"
    And the project supplies the setting "wiki" with the value "~/notes"
    And the reviewer's note for in-review says "the page under {{setting.wiki}}"
    When the reviewer's prompt is composed
    Then it says "the page under " followed by the home directory and "/notes"

  Scenario: the dashboard's address is printed without starting it
    Given a fixture project with the e2e profile
    When the human asks for the dashboard's address
    Then the command prints one address on the local machine
    And no dashboard runs for the project

  Scenario: the printed address is the one the dashboard serves
    Given a fixture project with the e2e profile
    When the human asks for the dashboard's address
    And the dashboard is started
    Then the dashboard answers at the printed address
