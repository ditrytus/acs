Feature: Boxes by properties
  In the dependency view the human nests the chips in titled boxes, one
  level per property of a task, in the order they chose.

  Background:
    Given a fixture project with the e2e profile
    And a task "A" with the labels label1=value1 and label2=value1
    And a task "B" with the labels label1=value1 and label2=value2
    And a task "C" with the labels label1=value1 and label2=value2
    And a task "D" with the label label1=value2
    And the dashboard is open in the dependency view

  Scenario: no grouping draws no boxes
    Then no box is drawn
    And the chips of "A", "B", "C" and "D" are shown

  Scenario: one label makes one level of boxes
    When the human groups by label1
    Then a box titled "value1" holds the chips of "A", "B" and "C"
    And a box titled "value2" holds the chip of "D"
    And no box is inside another

  Scenario: two labels nest in the order chosen
    When the human groups by label1, then label2
    Then a box titled "value1" holds a box titled "value1" with the chip of "A"
    And that box also holds a box titled "value2" with the chips of "B" and "C"
    And a box titled "value2" at the top level holds the chip of "D" directly

  Scenario: the other order nests the other way, and a task without the first label sits outside
    When the human groups by label2, then label1
    Then a box titled "value1" holds a box titled "value1" with the chip of "A"
    And a box titled "value2" holds a box titled "value1" with the chips of "B" and "C"
    And the chip of "D" is outside every box

  Scenario: the order shows on the control and the second click removes a name
    When the human groups by label1, then label2
    Then the group control shows label1 as 1 and label2 as 2
    When the human clicks label1 on the group control
    Then the group control shows label2 as 1
    And a box titled "value1" holds the chip of "A" and no other box
    And the chip of "D" is outside every box

  Scenario: the grouping is kept across a reload and carried in the address
    When the human groups by label1, then label2
    Then the address carries group set to label:label1,label:label2
    When the human reloads the dashboard
    Then a box titled "value1" holds a box titled "value1" with the chip of "A"
    When the human opens the dashboard with group set to label2
    Then a box titled "value2" holds the chips of "B" and "C" directly

  Scenario: the filter is applied before the boxes are built
    When the human groups by label1
    And the human filters the labels to label2=value2
    Then a box titled "value1" holds the chips of "B" and "C" and no other
    And no box titled "value2" is drawn
    And no chip is shown for "A"

  Scenario: a blocker in one box sits left of what it blocks in another
    Given a task "Blocked" with the label label1=value2 that is blocked by "A"
    When the human groups by label1
    Then the chip of "A" is entirely left of the chip of "Blocked"
    And an arrow leaves the right edge of "A" and lands on the left edge of "Blocked"
    And every arrow is made of horizontal and vertical segments only

  Scenario: a task that finishes after one in another box ends further right
    Given a task "Later" with the label label1=value2 that finishes after "A"
    When the human groups by label1
    Then the right edge of "Later" is right of the right edge of "A"
    And an arrow leaves the right edge of "A" and lands on the right edge of "Later"

  Scenario: a new task joins its box without a reload
    When the human groups by label1
    And the human creates a task "E" with the label label1=value2 with the CLI
    Then within two seconds the box titled "value2" holds the chips of "D" and "E"

  Scenario: the control is not shown in the workflow view
    When the human switches the view to workflows
    Then the header has no group control

  Scenario: a box pads its content equally on the left, the right and the bottom
    When the human groups by label1
    Then the box titled "value1" has the same gap, within one pixel, between its left edge and its leftmost chip, its right edge and its rightmost chip, and its bottom edge and its lowest chip
    And the box's title sits above its chips, aligned with their left edge
    And the gap between the title and the first chip is no larger than the side gaps

  Scenario: a nested box follows the same rule
    When the human groups by label1, then label2
    Then the inner box titled "value2" has the same gap, within one pixel, on its left, its right and its bottom
    And the outer box titled "value1" has the same gap, within one pixel, on its left, its right and its bottom around its inner boxes

  Scenario: a long title does not widen the gap and does not overflow its box
    Given a task "Wide" with the label label1=a-value-that-is-much-longer-than-any-chip-in-the-box
    When the human groups by label1
    Then the box titled "a-value-that-is-much-longer-than-any-chip-in-the-box" is at least as wide as its title
    And its left gap equals its right gap within one pixel

  Scenario: the group control offers the properties and not id
    Then the group control offers status, category, type, workflow, needs-you, priority, label1, label2
    And the group control does not offer id

  Scenario: grouping by status boxes the tasks by their status
    Given a task "Fresh" in new
    When the human groups by status
    Then a box titled "draft" holds the chips of "A", "B", "C" and "D"
    And a box titled "new" holds the chip of "Fresh"

  Scenario: a label and then a status nest
    Given a task "Fresh" in new with the label label1=value1
    When the human groups by label1, then status
    Then a box titled "value1" holds a box titled "draft" with the chips of "A", "B" and "C"
    And that box also holds a box titled "new" with the chip of "Fresh"
    And a box titled "value2" holds a box titled "draft" with the chip of "D"

  Scenario: needs-you and priority boxes carry readable titles
    Given a task "Fresh" in new with priority 3
    When the human groups by needs-you
    Then a box titled "needs you" holds the chips of "A", "B", "C" and "D"
    And a box titled "does not need you" holds the chip of "Fresh"
    When the human clicks needs-you on the group control
    And the human groups by priority
    Then a box titled "P3" holds the chip of "Fresh"
    And a box titled "no priority" holds the chips of "A", "B", "C" and "D"

  Scenario: the category box of a done task is titled finished
    Given a task "Finished" in done that blocks "A"
    When the human groups by category
    Then a box titled "finished" holds the chip of "Finished"
    And a box titled "todo" holds the chips of "A", "B", "C" and "D"

  Scenario: a task moves between boxes without a reload
    Given a task "Mover" in draft
    When the human groups by status
    And the human releases "Mover" to new with the CLI
    Then within two seconds a box titled "new" holds the chip of "Mover"
    And the box titled "draft" does not hold the chip of "Mover"

  Scenario: the address spells properties and reads a bare name as a label
    When the human groups by label1, then status
    Then the address carries group set to label:label1,status
    When the human opens the dashboard with group set to label1
    Then a box titled "value1" holds the chips of "A", "B" and "C"
    And the address carries group set to label:label1

  Scenario: arrow and edge checks hold while the page redraws
    Given a task "Blocked" with the label label1=value2 that is blocked by "A"
    And the dashboard redraws without a pause
    When the human groups by label1
    Then the chip of "A" is entirely left of the chip of "Blocked"
    And an arrow leaves the right edge of "A" and lands on the left edge of "Blocked"
    And every arrow is made of horizontal and vertical segments only

  Scenario: the filtered box check holds while the graph moves
    When the human groups by label1
    And the human filters the labels to label2=value2
    And the graph moves down without a pause
    Then a box titled "value1" holds the chips of "B" and "C" and no other
