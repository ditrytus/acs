Feature: the author of an assumption can withdraw it

  Scenario: an assumption is written as an item
    Given a task "First" in draft
    When the architect records an assumption on "First"
    Then the log has an item opened on "First" of the type "assumption"
    And the task shows the assumption as open

  Scenario: the role that assumed withdraws its assumption
    Given a task "First" in draft with an assumption by the architect
    When the architect withdraws that assumption with the note "the plan changed"
    Then the task shows the assumption as withdrawn, with "the plan changed"
    And the task has no open assumption

  Scenario: another role cannot withdraw it
    Given a task "First" in draft with an assumption by the architect
    When the developer withdraws that assumption with the note "not mine"
    Then the command is refused and names the architect
    And the assumption is still open

  Scenario: the human can withdraw any open assumption
    Given a task "First" in draft with an assumption by the architect
    When the human withdraws that assumption with the note "superseded"
    Then the task shows the assumption as withdrawn, with "superseded"

  Scenario: an acknowledged assumption cannot be withdrawn
    Given a task "First" in draft with an assumption by the architect that the human acknowledged
    When the architect withdraws that assumption with the note "late"
    Then the command is refused and says that the assumption was acknowledged

  Scenario: a withdrawal needs a reason
    Given a task "First" in draft with an assumption by the architect
    When the architect withdraws that assumption with no note
    Then the command is refused and asks for the reason

  Scenario: acknowledging everything skips what was withdrawn
    Given a task "First" in draft with two assumptions by the architect, the first withdrawn
    When the human acknowledges the task's assumptions
    Then the second is acknowledged and the first is still withdrawn
