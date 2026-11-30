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
