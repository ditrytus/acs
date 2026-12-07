Feature: what the pre-push hook runs

  Scenario: the pre-push hook formats, vets and lints, and runs no test
    Given the pre-push hook of the repository
    Then it runs the format, the vet and the lint
    And it runs no test

  Scenario: an entry file with no Adopt line passes a push, and the unit tests refuse it
    Given a clone of the repository with an entry file that has no Adopt line
    When the pre-push hook runs
    Then the hook succeeds
    And the unit tests of the changelog fail and name that file

  Scenario: the rules of the repository send the race detector to CI
    Given the rules of the repository for agents
    Then they say that the race detector runs in CI and not on the developer's machine
    And they allow a race run of one failing package or test

  Scenario: the page on CI names race as a required job
    Given the page on CI of the manual
    Then it lists the jobs fast, e2e and race as required for a merge

  Scenario: a unit test package that runs too long fails by its own limit
    Given the make targets of the unit tests
    Then they give each package a time limit of two minutes

  Scenario Outline: acs refuses a command that ends processes by pattern
    Given a session of "First"
    When the session is about to run the shell command <command>
    Then acs refuses the command and tells the session to end only what it started
    And the history of "First" says that a command was refused

    Examples:
      | command                          |
      | pkill -f "^sleep 3600" -P 1      |
      | killall node                     |
      | kill $(pgrep -f dashboard)       |
      | pgrep -f fixture \| xargs kill   |
      | kill -9 -1                       |

  Scenario Outline: acs lets a command through that names a kill only in text
    Given a session of "First"
    When the session is about to run the shell command <command>
    Then acs does not refuse the command

    Examples:
      | command                                   |
      | kill 12345                                |
      | kill -TERM "$PID"                         |
      | grep pkill notes.md                       |
      | git commit -m "never use pkill"           |
      | cat > notes.md <<'EOF'\npkill node\nEOF   |

  Scenario: a project removes an entry of the list
    Given a project whose profile removes the forbidden command "pkill"
    And a session of "First"
    When the session is about to run the shell command pkill -f fixture
    Then acs does not refuse the command

  Scenario: a pattern that does not compile fails the check of the project
    Given a project whose profile adds a forbidden command with a pattern that does not compile
    When the human runs acs check
    Then it refuses
    And the refusal names the forbidden command

  Scenario: the clone of the repository that a scenario uses is cheap
    Given the repository
    When a scenario makes its clone of the repository
    Then the clone is a repository with the tracked files and the hooks
    And making it copies no object of the history

  Scenario: no step of the hook scenarios asks for more time than the suite gives
    Given the steps of the hook scenarios
    Then none of them raises its own time limit
