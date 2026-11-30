@old-dashboard
Feature: Two panes
  The graph and the right column sit side by side between the header and
  the event bar. Each scrolls on its own, and the page itself does not.

  Background:
    Given a fixture project with the e2e profile
    And the dashboard is open
    And the human switches the view to workflows

  Scenario: the page does not scroll
    Given forty tasks in draft
    Then the graph is taller than its pane
    And the page has no scroll of its own

  Scenario: scrolling the graph leaves the right column where it is
    Given forty tasks in draft
    When the human scrolls the graph down by 300 pixels
    Then the graph's content moved up
    And the right column's content did not move
    And the header did not move

  Scenario: scrolling the task tab leaves the graph where it is
    Given a task "Long" with a body of two hundred lines
    When the human selects the task
    And the human scrolls the right column down by 300 pixels
    Then the right column's content moved up
    And the graph's content did not move

  Scenario: the right column reaches the event bar
    Given a task "Short"
    Then the right column's bottom edge meets the top of the event bar
    And the right column's top edge meets the bottom of the header

  Scenario: the resize handle runs the whole height of the column
    Given a task "Short"
    Then the resize handle is as tall as the right column
    When the human drags the resize handle 100 pixels to the left, starting near the bottom of the window
    Then the right column is 100 pixels wider than before

  Scenario: a chip selected by a deep link scrolls into view inside the graph
    Given forty tasks in draft
    And a task "Last" in draft created after them
    When the human opens the dashboard with select set to the task's id
    Then the task's chip is within the graph's visible area

  Scenario: dependency lines follow a scrolled graph
    Given forty tasks in draft
    And a task "Blocker" in draft
    And a task "Blocked" in new that is blocked by "Blocker"
    When the human selects "Blocked"
    And the human scrolls the graph down by 200 pixels
    Then the dependency line still ends at the chip of "Blocker"

  Scenario: at phone width the page scrolls as one
    Given forty tasks in draft
    When the human resizes the window to 600 pixels wide
    Then the right column is below the graph
    And the page has a scroll of its own
