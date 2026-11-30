@old-dashboard
Feature: The dependency view
  The board as one graph of what blocks what, left to right as a timeline,
  with the workflow and status inside the chip. It is the view a fresh
  browser opens on; the workflow view is a switch away.

  Background:
    Given a fixture project with the e2e profile

  Scenario: a fresh browser opens on the dependency view
    Given a task "Alone"
    When the human opens the dashboard
    Then the dependency view is shown
    And the task's chip shows the workflow "delivery" and the status "draft"
    And no status boxes are drawn

  Scenario: the switch goes to the workflow view and the choice is kept
    Given a task "Alone"
    When the human opens the dashboard
    And the human switches the view to workflows
    Then the delivery graph shows the statuses left to right in the order draft, new, in-development, review, done
    And the address carries view set to workflows
    When the human reloads the dashboard
    Then the workflow view is shown
    When the human opens the dashboard with view set to dependencies
    Then the dependency view is shown

  Scenario: a blocker sits left of what it blocks, joined by an arrow at right angles
    Given a task "Blocker" in draft
    And a task "Blocked" in new that is blocked by "Blocker"
    When the human opens the dashboard
    Then the chip of "Blocker" is entirely left of the chip of "Blocked"
    And an arrow leaves the right edge of "Blocker" and lands on the left edge of "Blocked"
    And every arrow is made of horizontal and vertical segments only

  Scenario: a task that finishes after another ends further right
    Given a task "Early" in draft
    And a task "Late" in draft that finishes after "Early"
    When the human opens the dashboard
    Then the right edge of "Late" is right of the right edge of "Early"
    And an arrow leaves the right edge of "Early" and lands on the right edge of "Late"

  Scenario: a stacked task is drawn like a task that finishes after its base
    Given a task "Base" in draft
    And a task "Stacked" in draft stacked on "Base"
    When the human opens the dashboard
    Then the right edge of "Stacked" is right of the right edge of "Base"
    And an arrow leaves the right edge of "Base" and lands on the right edge of "Stacked"

  Scenario: a chain of three keeps its order
    Given a task "One" in draft
    And a task "Two" in draft that is blocked by "One"
    And a task "Three" in draft that is blocked by "Two"
    When the human opens the dashboard
    Then the chips of "One", "Two" and "Three" are ordered left to right

  Scenario: the chip's colour follows the status's category
    Given a task "Todo" in draft
    And a task "Active" in in-development with a developer session
    And a task "Frozen" in parked
    And a task "Finished" in done that is blocked by "Todo"
    When the human opens the dashboard
    Then the chip of "Todo" has the category todo
    And the chip of "Active" has the category active
    And the chip of "Frozen" has the category frozen
    And the chip of "Finished" has the category done and is muted

  Scenario: finished tasks show within one hop of open work by default
    Given a task "Open" in new
    And a task "One" in done that blocks "Open"
    And a task "Two" in done that blocks "One"
    And a task "Three" in done that blocks "Two"
    And a task "Old" in done
    And a task "Gone" in dropped that blocks "Open"
    When the human opens the dashboard
    Then the finished control shows 1
    And the chip of "One" is shown muted
    And no chip is shown for "Two", "Three", "Old" or "Gone"

  Scenario: none hides every finished task
    Given a task "Open" in new
    And a task "One" in done that blocks "Open"
    When the human opens the dashboard
    And the human clicks none on the finished control
    Then the finished control shows 0
    And no chip is shown for "One"
    And the chip of "Open" is shown
    And no arrow lands on "Open"

  Scenario: a larger number reaches further along a chain of finished tasks
    Given a task "Open" in new
    And a task "One" in done that blocks "Open"
    And a task "Two" in done that blocks "One"
    And a task "Three" in done that blocks "Two"
    And a task "Old" in done
    When the human opens the dashboard
    And the human sets the finished control to 2
    Then the chips of "One" and "Two" are shown muted
    And no chip is shown for "Three" or "Old"
    And an arrow leaves the right edge of "Two" and lands on the left edge of "One"

  Scenario: the walk does not pass through a dropped task
    Given a task "Open" in new
    And a task "Gone" in dropped that blocks "Open"
    And a task "Before" in done that blocks "Gone"
    When the human opens the dashboard
    And the human sets the finished control to 3
    Then no chip is shown for "Gone" or "Before"

  Scenario: hops count in both directions
    Given a task "Open" in new
    And a task "After" in done that is blocked by "Open"
    And a task "Later" in done that is blocked by "After"
    When the human opens the dashboard
    Then the chip of "After" is shown muted
    And no chip is shown for "Later"
    When the human sets the finished control to 2
    Then the chip of "Later" is shown muted

  Scenario: all shows every finished task, connected or not
    Given a task "Open" in new
    And a task "Old" in done
    And a task "Gone" in dropped
    When the human opens the dashboard
    And the human clicks all on the finished control
    Then the finished control shows all
    And the chip of "Old" is shown muted
    And no chip is shown for "Gone"

  Scenario: the choice is kept across a reload and carried in the address
    Given a task "Open" in new
    And a task "One" in done that blocks "Open"
    When the human opens the dashboard
    And the human clicks none on the finished control
    Then the address carries finished set to 0
    When the human reloads the dashboard
    Then the finished control shows 0
    And no chip is shown for "One"
    When the human opens the dashboard with finished set to all
    Then the finished control shows all

  Scenario: a board update leaves the number the human is typing alone
    Given a task "Open" in new
    When the human opens the dashboard
    And the human clears the finished control
    And the task "Open" changes on the board
    Then the finished control is empty
    When the human leaves the finished control
    Then the finished control shows 1

  Scenario: the finished control belongs to the dependency view
    Given a task "Open" in new
    When the human opens the dashboard
    Then the header has the finished control
    When the human switches the view to workflows
    Then the header has no finished control

  Scenario: a dropped dependency is left out, arrow and all
    Given a task "Gone" in dropped
    And a task "Blocked" in new that is blocked by "Gone"
    When the human opens the dashboard
    Then the chip of "Blocked" is shown
    And no chip is shown for "Gone"
    And no arrow lands on "Blocked"

  Scenario: a task in an interrupt is drawn with its interrupt badge
    Given a task "Asker" in in-development with a developer session
    When the developer asks "Which colour?" on the task
    And the human opens the dashboard
    Then the task's chip shows the status "in-development" and carries the interrupt badge

  Scenario: the label filter narrows the graph and the layout follows
    Given a task "Kept" with the label team=a
    And a task "Hidden" with the label team=b that is blocked by "Kept"
    When the human opens the dashboard
    And the human filters the labels to team=a
    Then the chip of "Kept" is shown
    And no chip is shown for "Hidden"
    And no arrow leaves "Kept"

  Scenario: selection works as in the workflow view
    Given a task "Blocker" in draft
    And a task "Blocked" in new that is blocked by "Blocker"
    When the human opens the dashboard
    And the human clicks the chip of "Blocked"
    Then the chip is highlighted
    And the right column shows the task's tab
    And the arrow from "Blocker" to "Blocked" is highlighted
    When the human presses Escape
    Then no chip is highlighted

  Scenario: the arrow keys move the selection in layout order
    Given a task "One" in draft
    And a task "Two" in draft that is blocked by "One"
    When the human opens the dashboard
    And the human clicks the chip of "One"
    And the human presses the right arrow key
    Then the chip of "Two" is highlighted
    And the right column shows the tab of "Two"

  Scenario: a deep link selects a task in the dependency view
    Given a task "Linked"
    When the human opens the dashboard with select set to the task's id
    Then the dependency view is shown
    And the task's chip is highlighted
    And the right column shows the task's tab

  Scenario: a new task appears, and a moved task changes colour, without a reload
    Given a task "Blocker" in draft
    When the human opens the dashboard
    And the human creates a task "Fresh" blocked by "Blocker" with the CLI
    Then within two seconds the chip of "Fresh" is shown right of "Blocker" with an arrow between them
    When the human releases "Blocker" to new with the CLI
    Then within two seconds the chip of "Blocker" shows the status "new"

  Scenario: a redraw keeps the selection and the graph's scroll position
    Given forty tasks in draft
    And a task "Picked" in draft
    When the human opens the dashboard
    And the human clicks the chip of "Picked"
    And the human scrolls the graph down by 200 pixels
    And another task is created with the CLI
    Then within two seconds the new task's chip is shown
    And the chip of "Picked" is still highlighted
    And the graph's scroll position is unchanged

  Scenario: the all-dependencies toggle belongs to the workflow view
    Given a task "Alone"
    When the human opens the dashboard
    Then the header has no "all dependencies" toggle
    When the human switches the view to workflows
    Then the header has the "all dependencies" toggle
