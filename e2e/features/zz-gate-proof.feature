Feature: proof that a red end-to-end job stops a merge

  Scenario: this scenario fails on purpose
    Given an empty project
    When the human creates a task "x"
    Then acs list shows "x" in done
