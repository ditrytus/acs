Feature: The filter
  A bar under the header narrows the picture to the tasks that match. Each
  property of the filter is a chip with a dropdown of its values.

  Background:
    Given a fixture project with the e2e profile
    And a task "A" with the label team=a
    And a task "B" with the label team=b
    And a task "C" with the label team=c
    And the dashboard is open

  Scenario: only this appears on the row under the pointer
    When the human adds team to the filter
    And the human opens the dropdown of team
    Then no row shows an only-this button
    When the human hovers the row b
    Then the row b shows an only-this button
    And the rows a and c show none

  Scenario: only this selects that value alone
    When the human adds team to the filter
    And the human opens the dropdown of team
    And the human clicks only-this on the row b
    Then the row b is checked and the rows a and c are not
    And the chip of "B" is shown
    And no chip is shown for "A" or "C"
    And the dropdown of team is still open

  Scenario: only this reaches beyond the search
    Given tasks "D" to "L" with the labels team=d to team=l
    When the human adds team to the filter
    And the human opens the dropdown of team
    And the human searches the dropdown for "b"
    And the human clicks only-this on the row b
    And the human clears the dropdown's search
    Then the row b is checked and every other row is not
    And the dropdown's search is empty

  Scenario: only this is reached from the keyboard
    When the human adds team to the filter
    And the human opens the dropdown of team
    And the human tabs to the checkbox of the row b
    Then the row b shows an only-this button
    When the human presses Tab, then Enter
    Then the row b is checked and the rows a and c are not
