Feature: the emoji and the order of the saved views of the new dashboard

  Scenario: the human gives a view an emoji
    Given the new dashboard is open with a saved view "Mine"
    When the human opens the emoji picker of the view "Mine", types "rocket" and chooses the first emoji
    Then the view "Mine" shows the rocket emoji
    And no emoji picker is open

  Scenario: the picker narrows by keyword
    Given the new dashboard is open with the emoji picker of a view open
    When the human types a keyword of one emoji that is not in its name
    Then the picker shows that emoji

  Scenario: Escape closes the picker with no change
    Given the new dashboard is open with the emoji picker of a view open
    When the human presses the key "Escape"
    Then no emoji picker is open
    And the view "Mine" shows the default emoji

  Scenario: no key of the page acts while the picker is open
    Given the new dashboard is open with the emoji picker of a view open
    When the human moves to an emoji of the picker and presses the key "1"
    Then the view "Mine" is open
    When the human clicks a heading of the picker and presses the key "["
    Then the left column is still shown
    When the human moves the focus out of the open picker and presses the key "1"
    Then the view "Mine" is open

  Scenario: the emoji data is loaded when the picker first opens
    Given the new dashboard is open with a saved view "Mine"
    When the human reloads the page
    Then the page did not load the emoji data
    When the human opens the emoji picker of the view "Mine"
    Then the page loaded the emoji data

  Scenario: the human puts a view in another place
    Given the new dashboard is open with the saved views "Mine" and "Later", in this order
    When the human drags the view "Later" above the view "Mine"
    Then the view "Later" is above the view "Mine"
    And the key 2 opens the view "Later"

  Scenario: a view moves with the keyboard
    Given the new dashboard is open with the saved views "Mine" and "Later", in this order
    When the human moves the focused view "Later" up with the keyboard
    Then the view "Later" is above the view "Mine"
    When the human moves the focused view "Later" up with the keyboard
    Then the view "Needs you" is still the first view
    When the human moves the focused view "Later" down with the keyboard
    Then the view "Mine" is above the view "Later"

  Scenario: the emoji and the order survive a reload
    Given the new dashboard is open, the view "Later" is above the view "Mine" and has the rocket emoji
    When the human reloads the page
    Then the view "Later" is above the view "Mine" and shows the rocket emoji

  Scenario: the view "Needs you" stays first
    Given the new dashboard is open with a saved view "Mine"
    When the human drags the view "Mine" above the view "Needs you"
    Then the view "Needs you" is still the first view

  Scenario: the emoji of "Needs you" is fixed
    Given the new dashboard is open with a saved view "Mine"
    Then the view "Needs you" has an emoji and no picker

  Scenario: the picker does not scroll sideways when scrollbars take room
    Given the new dashboard is open
    When the human opens the emoji picker of a view
    Then the list of the picker cannot scroll sideways
    And the last emoji of the first row is whole
