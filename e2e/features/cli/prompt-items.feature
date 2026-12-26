Feature: a role's prompt says which items it may open and close

  Scenario: a role reads when to open an item
    Given a fixture project with the e2e profile
    When the developer's prompt is composed
    Then it says the usage line of the assumption once
    And it says when to record an assumption once
    And it does not say "acs ack"
    And it does not say "acs reject"

  Scenario: the base prose leaves the assumption to the part for items
    Given a fixture project with the e2e profile
    When the developer's prompt is composed
    Then it says "acs assume" once
    And it says "acs withdraw" once
    And it says when to withdraw an assumption once

  Scenario: a project role reads it once too
    Given a fixture project with the e2e profile
    When the coordinator's prompt is composed
    Then it says "acs assume" once
    And it says "acs withdraw" once

  Scenario: a project role with the root's base prose reads it once
    Given a fixture project with the e2e profile
    And the profile declares the agent type architect
    When the architect's prompt is composed
    Then it says "acs assume" once
    And it says "acs withdraw" once
    And it says when to withdraw an assumption once

  Scenario: a role reads its own sentence
    Given a fixture profile whose assumption has a sentence for the tester
    When the tester's prompt is composed
    Then it says that sentence
    When the developer's prompt is composed
    Then it does not say that sentence

  Scenario: the help of a type holds the lines of the prompt and the description
    Given a fixture project with the e2e profile
    When the developer reads the help of the assumption
    Then the help holds the lines that the developer's prompt has for the assumption
    And the help holds the description of the assumption

  Scenario: a long when is refused
    Given a fixture profile whose assumption has a when of 41 words
    When the human checks the project
    Then the check fails and names the type "assumption" and the limit of 40 words
    And the human can still list the tasks

  @slow
  Scenario: a changed when makes a prompt stale
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    And a task "First" in in-development with a developer session that is alive
    When the profile changes the when of the assumption
    Then the diff of the developer's prompt shows the changed line
