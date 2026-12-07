Feature: an action by keyboard on the new dashboard keeps the keyboard focus on a control

  Scenario: a walk by keyboard never loses the focus
    Given a project with tasks, a question and a note
    When the human goes through the detail's tabs, writes a note, answers the question, sets a filter and opens and closes a menu, all by keyboard
    Then after each action the keyboard focus is on a control of the page

  Scenario: a closed box gives the focus back to what opened it
    Given a project with tasks, a question and a note
    When the human opens the box of a note in the detail by keyboard and closes it with Escape
    Then the keyboard focus is on the button that writes a note

  Scenario: Enter on the selected row keeps the keyboard on the row
    Given a project with tasks, a question and a note
    When the human selects a row with j and opens it with Enter
    Then the keyboard focus is on the selected row
    When the human presses Escape where the focus is
    Then the keyboard focus is on the selected row

  Scenario: j takes the focus from the list back to a row
    Given a project with tasks, a question and a note
    When the human selects a row with j
    And the human presses Escape where the focus is
    And the human selects a row with j
    Then the keyboard focus is on the selected row

  Scenario: a key that does nothing moves no focus after a click
    Given a project with tasks, a question and a note
    And the human has clicked into the box of the question
    When the human presses Shift and the question is answered elsewhere
    Then no control has the keyboard focus
