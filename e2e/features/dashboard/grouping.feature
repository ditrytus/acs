Feature: Boxes by labels
  In the dependency view the human nests the chips in titled boxes, one
  level per label name, in the order they chose.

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
    Then a box titled "value1" holds a box titled "value1" with the chip of "A" and the chip of "B"
    And that box also holds a box titled "value2" with the chip of "C"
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
    Then the address carries group set to label1,label2
    When the human reloads the dashboard
    Then a box titled "value1" holds a box titled "value1" with the chip of "A" and the chip of "B"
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
