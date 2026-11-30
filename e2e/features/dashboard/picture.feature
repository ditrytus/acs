@old-dashboard
Feature: The picture
  The dashboard draws every workflow of the project as a layered graph with
  a task as a chip in its status box, live over one event stream.

  Background:
    Given a fixture project with the e2e profile
    And the dashboard is open
    And the human switches the view to workflows

  Scenario: statuses are laid out by the longest forward path from the initial status
    Then the delivery graph shows the statuses left to right in the order draft, new, in-development, review, done
    And dropped sits in a later layer than new
    And parked and blocked sit on the shelf below the path
    And awaiting-decision and awaiting-task are not drawn as status boxes

  Scenario: every workflow draws the same way under its own heading bar
    Then the operations graph shows the statuses left to right in the order new, rollout, done
    And each workflow has a heading bar with its name and "0 active · 0 need you"

  Scenario: a task appears as a chip in its status box without a reload
    When the human creates a task "Fix the footer" of type feature
    Then within two seconds a chip for the task shows in the draft box of delivery
    And the chip's first line is the task's emoji and its id
    And the chip's second line is "Fix the footer"

  Scenario: a chip carries badges for priority and type
    Given a task "Badges" of type bug with priority 2
    Then the task's chip shows the badges "P2" and "bug"

  Scenario: a task with an emoji label shows that emoji
    Given a task "Rocket" with the label emoji=🚀
    Then the task's chip shows the emoji 🚀 before its id

  Scenario: a task without an emoji label shows the same emoji on every load
    Given a task "Stable"
    When the human notes the emoji on the task's chip
    And the human reloads the dashboard
    Then the task's chip shows the same emoji

  Scenario: a moved task's chip moves to the new status box
    Given a task "Mover" in draft
    When the human releases the task to new with the CLI
    Then within two seconds the task's chip shows in the new box and not in the draft box

  Scenario: a task in an interrupt draws in the status it returns to
    Given a task "Asker" in in-development with a developer session
    When the developer asks "Which colour?" on the task
    Then the task's chip shows in the in-development box
    And the chip carries the interrupt badge
    And acs show says the task is in awaiting-decision

  Scenario: a click on a chip selects the task and opens its tab
    Given a task "Pick me"
    When the human clicks the task's chip
    Then the chip is highlighted
    And the right column shows a tab named with the task's emoji and id, with a close control
    And the header shows "selected <id>" with a clear control
    And no chip changed its position

  Scenario: a second click on the selected chip clears the selection
    Given a task "Pick me" is selected
    When the human clicks the task's chip
    Then no chip is highlighted
    And the right column shows the Needs you tab

  Scenario: the close control and Escape clear the selection
    Given a task "Pick me" is selected
    When the human clicks the close control on the task's tab
    Then no chip is highlighted
    When the human clicks the task's chip
    And the human presses Escape
    Then no chip is highlighted

  Scenario: Escape in a text box does not clear the selection
    Given a task "Pick me" is selected
    When the human types "hello" in the task's note box
    And the human presses Escape
    Then the task's chip is still highlighted

  Scenario: the arrow keys move the selection and the tab follows
    Given tasks "One" and "Two" in draft
    When the human clicks the chip of "One"
    And the human presses the right arrow key
    Then the chip of "Two" is highlighted
    And the right column shows the tab of "Two"

  Scenario: the Needs you tab can show while a task stays selected
    Given a task "Pick me" is selected
    When the human clicks the Needs you tab
    Then the right column shows the Needs you tab
    And the task's chip is still highlighted
    And the tab strip still offers the task's tab

  Scenario: a deep link selects a task on load
    Given a task "Linked"
    When the human opens the dashboard with select set to the task's id
    Then the task's chip is highlighted
    And the right column shows the task's tab

  Scenario: a task id in text is a link that selects the task
    Given tasks "First" and "Second"
    And a note on "First" that names the id of "Second"
    When the human clicks the chip of "First"
    And the human clicks the id of "Second" in the note
    Then the chip of "Second" is highlighted
    And the page did not reload

  Scenario: a done status folds to its count and lists newest first when opened
    Given tasks "Old" and "New" moved to done, "Old" first
    Then the done box of delivery shows the count 2 and no chips
    When the human opens the done list of delivery
    Then it lists "New" then "Old", each with its emoji, id and title

  Scenario: a done entry's id selects the task
    Given a task "Finished" in done
    When the human opens the done list of delivery
    And the human clicks the id of "Finished" in the list
    Then the right column shows the task's tab
    And the entry is marked selected
    When the human clicks the id of "Finished" in the list again
    Then the right column shows the Needs you tab

  Scenario: a deep link to a done task opens its list
    Given a task "Finished" in done
    When the human opens the dashboard with select set to the task's id
    Then the done list of delivery is open
    And the entry for "Finished" is marked selected

  Scenario: the header shows the project's emoji before its name
    Then the header shows "🧭" before the project's name

  Scenario: a theme parameter overrides the browser's preference
    When the human opens the dashboard with theme set to dark
    Then the page renders in the dark theme
    When the human opens the dashboard with theme set to light
    Then the page renders in the light theme

  Scenario: at phone width the right column drops below the graph
    When the human resizes the window to 600 pixels wide
    Then the right column is below the graph
    And the right column has no resize handle
