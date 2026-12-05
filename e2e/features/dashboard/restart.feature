Feature: the dashboard restarts itself when its binary changes

  Scenario: a replaced binary restarts the dashboard
    Given the dashboard runs from its own copy of the binary, and is open
    When that copy of the binary is replaced by another build
    Then the dashboard runs as a new process from the new build
    And the page shows the board again without a reload by the human

  @slow
  Scenario: a dashboard told not to restart stays on its build
    Given the dashboard runs from its own copy of the binary, told not to restart
    When that copy of the binary is replaced by another build
    Then the dashboard still runs from the old build

  @slow
  Scenario: the dashboard waits for a move before it restarts
    Given a dashboard whose page started a move with a slow check
    When a new binary is installed
    Then the dashboard still runs the old version while the check runs
    And when the check ends, the move is recorded and the dashboard restarts

  @slow
  Scenario: a move that never ends does not hold the restart for ever
    Given a dashboard whose page started a move with a check that does not end
    When a new binary is installed and the limit of the check passes
    Then the check is stopped, the move is refused with a message about the restart, and the dashboard restarts

  Scenario: a restart with nothing in flight does not wait
    Given a dashboard with no move in flight
    When a new binary is installed
    Then the dashboard restarts on the new binary

  @slow
  Scenario: the page names a move that starts while the restart waits
    Given a dashboard whose page started a move with a slow check
    And a new binary is installed
    And the page says that the restart waits for the move
    When a second move with a slow check starts
    Then the page says that the restart waits for the moves of both tasks

  @slow
  Scenario: the header keeps its form while the restart waits for several moves
    Given a dashboard that waits to restart for eight moves
    Then the state dot of the header is round
    And the header's words are inside the header

  @slow
  Scenario: the folded roles stay whole beside the project while the restart waits
    Given a project with nine roles
    And a dashboard that waits to restart for eight moves
    When the window of the dashboard is 620 pixels wide
    Then the item "+5 roles" of the roles shows whole
