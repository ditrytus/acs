Feature: the cards of items with a choice, in the detail of the new dashboard

  Scenario: a found item has three buttons
    Given a task "Finder" in development with an open found item "the script has no test"
    And the detail of "Finder" is open on the new dashboard
    Then the card of the found item has the buttons "not at all", "in scope" and "new task"

  @slow
  Scenario: new task goes to the architect
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    And an architect session that is alive, with the type "found"
    And a coordinator session that is alive
    And a task "Finder" in development with an open found item "the script has no test"
    And the detail of "Finder" is open on the new dashboard
    When the human presses "new task" on the card of the found item
    Then the detail has no card for the found item
    And the architect's session is sent a pointer that says "Shape a task for this and release it."
    And the coordinator's session is sent no pointer

  @slow
  Scenario: in scope goes to the opener and the architect
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    And an architect session that is alive, with the type "found"
    And a task "Finder" in in-development with a developer session that is alive
    And the developer recorded found work "the script has no test" on "Finder"
    When the human chooses "in-scope" for that item
    Then the developer's session is sent a pointer
    And the architect's session is sent a pointer that says "Edit the task's body for this."

  Scenario: the opener gives the options
    Given a fixture profile with an item type whose options the opener gives
    And a task "First" in development with an open item of that type with the options "red" and "blue"
    When the human opens the detail of "First" on the new dashboard
    Then the card of the item has the buttons "red" and "blue"
