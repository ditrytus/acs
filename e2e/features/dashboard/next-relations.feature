Feature: the order by dependencies of the new dashboard and the two ways to show the relations

  Scenario: a task comes after the task it waits for
    Given a task "Base" and a task "Next" that waits for "Base"
    And the new dashboard is open
    When the human orders the list by dependencies
    Then the row of "Base" is above the row of "Next"

  Scenario: the tree puts a task under the task it waits for
    Given a task "Base" and a task "Next" that waits for "Base"
    And the new dashboard is open, ordered by dependencies
    When the human chooses the tree
    Then the row of "Next" is indented under the row of "Base"

  Scenario: the marks say what a task waits for and what waits for it
    Given a task "Base", and the tasks "Next" and "Other" that wait for "Base"
    And the new dashboard is open, ordered by dependencies
    When the human chooses the marks
    Then the row of "Next" has a chip that says it waits for "Base"
    And the row of "Base" has the chip "2 wait for it"

  Scenario: the pointer on a row highlights its relations
    Given a task "Base" and a task "Next" that waits for "Base"
    And the new dashboard is open, ordered by dependencies, with the marks
    When the human puts the pointer on the row of "Next"
    Then the row of "Base" is highlighted

  Scenario: the highlight leaves with the pointer
    Given a task "Base" and a task "Next" that waits for "Base"
    And the new dashboard is open, ordered by dependencies, with the marks
    When the human puts the pointer on the row of "Next"
    And the human takes the pointer off the list
    Then no row is highlighted

  Scenario: the pointer on a task highlights what waits for it in another way
    Given a task "Base" and a task "Next" that waits for "Base"
    And the new dashboard is open, ordered by dependencies, with the marks
    When the human puts the pointer on the row of "Base"
    Then the row of "Next" is highlighted as waiting

  Scenario: a row that is not shown takes no part in the highlight
    Given a task "Base" in new and a task "Next" that waits for "Base"
    And the new dashboard is open, ordered by dependencies, with the marks
    When the human unticks "new" in the Status block
    And the human puts the pointer on the row of "Next"
    Then no row is highlighted
    And the row of "Next" is not faint

  Scenario: a blocker that is done is no relation
    Given a done task "Base" and a task "Next" that waits for "Base"
    And the new dashboard is open, ordered by dependencies, with the marks
    Then the row of "Next" has no chip that says it waits

  Scenario: the page keeps the choice between the tree and the marks
    Given a task "Base" and a task "Next" that waits for "Base"
    And the new dashboard is open, ordered by dependencies, with the marks
    When the human reloads the page
    Then the list shows the relations as marks
