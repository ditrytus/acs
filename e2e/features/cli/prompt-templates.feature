Feature: a prose file is a template over the facts of the session's task

  Scenario: text under a label condition reaches only a task with the label
    Given a project whose developer prose holds a paragraph for a task with the label "repo"
    And a task "Tool" with the label "repo" and a task "Plain" without it
    Then the developer's prompt for "Tool" holds the paragraph
    And the developer's prompt for "Plain" does not

  Scenario: a condition on the task's type and on a link
    Given a project whose developer prose holds one sentence for a bug and one for a task with a link of kind "pr"
    And a bug "Broken" with no link and a feature "Linked" with a link of kind "pr"
    Then the developer's prompt for "Broken" holds only the sentence for a bug
    And the developer's prompt for "Linked" holds only the sentence for a link

  Scenario: the placeholders of a project and a setting fill as before
    Given a project whose developer prose names the project's prefix and a setting that has a value
    Then the developer's prompt holds both values

  Scenario: a project session reads the text for no task
    Given a project whose coordinator prose holds a paragraph for a task with the label "repo"
    Then the coordinator's prompt does not hold the paragraph

  Scenario: a prose file that does not parse fails the check
    Given a project whose developer prose holds a condition that is never closed
    When the human checks the project
    Then the check fails and names the prose file and the line

  @slow
  Scenario: a label that changes the text makes the session's prompt stale
    Given a project whose developer prose holds a paragraph for a task with the label "repo"
    And a task "Tool" in in-development with a developer session whose prompt is current
    When the human labels "Tool" with "repo"
    Then the developer's session is told that its prompt changed, and the difference holds the paragraph

  @slow
  Scenario: a label that changes no text leaves the session current
    Given a project whose developer prose holds no condition
    And a task "Tool" in in-development with a developer session whose prompt is current
    When the human labels "Tool" with "repo"
    Then the developer's session is not told that its prompt changed

  Scenario: a prose file that reads the dot outside a block fails the check
    Given a project whose developer prose holds "{{.}}"
    When the human checks the project
    Then the check fails and names the prose file and the line
