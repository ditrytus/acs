@old-dashboard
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

  Scenario: the menu offers the fixed properties before the labels
    When the human opens the filter's add menu
    Then it lists id, status, category, type, workflow, needs-you, priority, then team

  Scenario: a status filter keeps the tasks in those statuses
    Given a task "Drafted" in draft
    And a task "Fresh" in new
    And a task "Parked" in parked
    When the human filters status to new, parked
    Then the chips of "Fresh" and "Parked" are shown
    And no chip is shown for "Drafted"
    And the hidden count says 4 hidden

  Scenario: the category finished is the profile's done
    Given a task "Finished" in done
    And a task "Parked" in parked
    When the human switches the view to workflows
    And the human adds category to the filter
    And the human opens the dropdown of category
    Then it lists todo, active, frozen, finished
    When the human clicks only-this on the row finished
    Then the done box of delivery shows the count 1 and no chips
    And no chip is shown for "Parked"
    And the address carries category set to finished

  Scenario: type, workflow and priority filter alike
    Given a task "Bug" of type bug with priority 1
    And a task "Ops" of type ops
    When the human filters type to bug
    Then the chip of "Bug" is shown and no chip is shown for "Ops"
    When the human clears the filter
    And the human filters workflow to operations
    Then the chip of "Ops" is shown and no chip is shown for "Bug"
    When the human clears the filter
    And the human filters priority to 1
    Then the chip of "Bug" is shown and no chip is shown for "Ops"
    When the human filters priority to none
    Then the chip of "Ops" is shown and no chip is shown for "Bug"

  Scenario: needs-you follows the board live
    Given a task "Shape me" in draft
    And a task "Fresh" in new
    When the human filters needs-you to yes
    Then the chip of "Shape me" is shown
    And no chip is shown for "Fresh"
    When the human releases "Shape me" to new with the CLI
    Then within two seconds no chip is shown for "Shape me"

  Scenario: an explicit list of ids, pasted
    Given tasks "One", "Two" and "Three"
    When the human adds id to the filter
    And the human opens the dropdown of id
    And the human pastes the ids of "One" and "Three", separated by a comma, into the dropdown's search
    Then the chips of "One" and "Three" are shown
    And no chip is shown for "Two"
    And the dropdown's search is empty
    And the address carries id set to the ids of "One" and "Three"

  Scenario: a typed list of ids waits for Enter
    Given tasks "One", "Two" and "Three"
    When the human adds id to the filter
    And the human opens the dropdown of id
    And the human types the ids of "One" and "Three" separated by a comma into the dropdown's search
    Then the dropdown's search is not empty
    And the chips of "One", "Two" and "Three" are shown
    When the human presses Enter in the dropdown's search
    Then the chips of "One" and "Three" are shown
    And no chip is shown for "Two"
    And the dropdown's search is empty

  Scenario: properties combine as an AND
    Given a task "Drafted bug" of type bug in draft
    And a task "Drafted feature" of type feature in draft
    And a task "New bug" of type bug in new
    When the human filters status to draft
    And the human filters type to bug
    Then the chip of "Drafted bug" is shown
    And no chip is shown for "Drafted feature" or "New bug"

  Scenario: the filter narrows the Needs you panel and the event panel
    Given a task "Shape me" in draft
    And a task "Shape me too" in draft
    When the human filters id to the id of "Shape me"
    Then the Needs you tab lists "Shape me" and not "Shape me too"
    And the panel says 4 hidden by the filter
    When the human opens the event panel
    Then it lists the creation of "Shape me" and not of "Shape me too"

  Scenario: the filter is carried in the address and survives a reload
    Given a task "Fresh" in new
    And a task "Drafted" in draft
    When the human filters status to new
    And the human filters team to a
    Then the address carries status set to new and label set to team:a
    When the human reloads the dashboard
    Then the filter shows the chips status and team in that order
    And no chip is shown for "Drafted"

  Scenario: a property with nothing selected matches no task
    When the human adds status to the filter
    And the human opens the dropdown of status
    And the human clicks deselect all
    Then no chip is shown at all
    And the status chip's summary reads "0 of 1"
