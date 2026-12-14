Feature: what the end-to-end suite runs

  Scenario: the suite drives one dashboard page
    Given the feature files and the steps of the suite
    When they are searched for the old page
    Then no scenario and no step opens it

  Scenario: a dashboard of a scenario starts when its first port is taken
    Given a fixture whose first choice of a port is taken by another process
    When the fixture starts its dashboard
    Then the dashboard runs and the fixture has its address

  Scenario: the binary carries one dashboard page
    Given a running dashboard
    When the browser asks for each file that the old page loaded
    Then none of them is served

  Scenario: a folder that cannot be removed fails the cleanup and names what is left
    Given two files of the project that cannot be removed
    When the cleanup of the project runs
    Then the cleanup fails and names both files

  Scenario: a folder that cannot be listed fails the cleanup and is named
    Given a folder of the project that cannot be listed
    When the cleanup of the project runs
    Then the cleanup fails and names that folder

  Scenario: a fixture that cannot keep the real cmux from its processes says so
    Given a path on which git is only in a folder with a cmux
    When a fixture takes its path from it
    Then the fixture fails and says that it cannot keep the real cmux away

  Scenario: the guide for agents says where the whole check runs
    Given the guide for agents of the repository and its workflow file
    When the guide is read
    Then it says that continuous integration runs the whole check
    And it does not require the whole check before a hand-over

  Scenario: the command reference says what decides a push of a checkpoint
    Given the manual of the repository
    When the section of the checkpoint command is read
    Then it says that the push flag alone decides whether the checkpoint is pushed

  Scenario: the command reference says how a second start is decided
    Given the manual of the repository
    When the section of the start command is read
    Then it says that a session whose process runs refuses a second start
    And it does not name the title of a workspace as what decides

  Scenario: every flag of a command is in that command's section of the manual
    Given the commands of the binary with their flags
    When the command reference of the manual is read
    Then the section of each command names each of its flags

  Scenario: a changelog entry does not stand in for the manual
    Given the manual of the repository without its changelog
    When its pages are read
    Then every command of the binary is named

  Scenario: the repository names a Go toolchain that passes the race run on macOS
    Given the module file of the repository
    When the module file is read
    Then it names a toolchain of go 1.26.5 or later

  Scenario: the guide for agents says which toolchain the race run needs
    Given the guide for agents of the repository
    When the guide is read
    Then the rule on the race run names the toolchain of the module file

  Scenario: the workflow runs everything that the full check runs
    Given the workflow file of the repository and its Makefile
    When the test targets of the full check are compared with the jobs of the workflow
    Then every test target is run by a job

  Scenario: the workflow runs the unit tests with the race detector
    Given the workflow file of the repository and its Makefile
    When the workflow is read
    Then a job runs the target of the Makefile that tests with the race detector

  Scenario: the race job runs only while the repository is public
    Given the workflow file of the repository
    When the workflow is read
    Then the job with the race detector has the same condition as the other jobs

  Scenario: the workflow asks for no secret
    Given the workflow file of the repository
    When its jobs are read
    Then no job reads a secret, and no job runs for a pull request with the rights of the target

  Scenario: the workflow runs every job on Linux
    Given the workflow file of the repository
    When its jobs are read
    Then every job runs on Linux
    And no job runs on macOS

  Scenario Outline: a run that no merge waits for does not cover its target
    Given the workflow file of the repository and its Makefile
    And the unit tests run only <way>
    When the test targets of the full check are compared with the jobs of the workflow
    Then the unit tests count as not run

    Examples:
      | way                                |
      | in a job that a merge does not need |
      | in a job that only some events run  |
      | on some events                     |
      | with their failure ignored         |
      | in a step that may fail            |

  Scenario: a test target that needs another target first is counted
    Given the full check also runs a test target that needs the build first
    When the test targets of the full check are listed
    Then the list names that test target

  Scenario Outline: a secret outside the jobs or as a whole is found
    Given the workflow file of the repository
    And the workflow reads <secret>
    Then the workflow counts as reading a secret

    Examples:
      | secret                          |
      | a secret for all of its jobs    |
      | all of the secrets in one value |

  @slow
  Scenario: the engine may import a library from a code host
    Given the Go files of the engine
    When the guard against naming a trigger source reads them
    Then an import of a library is accepted
    And a mention of that source in code or in a comment is refused

  @slow
  Scenario: two worktrees lint at the same time
    Given two worktrees of the repository
    And one of them has a lint error
    When both run the lint at the same time
    Then each ends with its own result, and neither is refused because of the other

  @slow
  Scenario: the suite takes its workers from where it runs
    Given the suite runs where continuous integration says so
    When the suite starts
    Then it uses as many workers as the machine has cores

  Scenario: a call to the fake cmux starts no node
    Given a project of the suite with the fake cmux
    When acs starts a session in the project
    Then the fake cmux recorded the calls
    And no call to cmux started a node process

  Scenario: two calls at once lose no change
    Given a project of the suite with the fake cmux
    When two sessions start at the same time
    Then the fake cmux holds both workspaces

  Scenario: the walk-through for a new project starts in a git repository
    Given the manual of the repository
    When the walk-through for a new project is read
    Then its first command makes the folder a git repository

  Scenario: the walk-through says what a second start does
    Given the manual of the repository
    When the walk-through for a new project is read
    Then it says that a second start of the coordinator is refused while its session runs

  Scenario: the manual has one walk-through for a new project
    Given the manual of the repository
    When its pages are read
    Then the command that makes a folder a project is shown with its output on one page only

  Scenario: the manual says when the stop guard lets a session end
    Given the manual of the repository
    When the section of the stop guard is read
    Then it says that a second stop with no progress ends the session

  Scenario: no page of the manual calls a session with no recorded process alive
    Given the manual of the repository
    When its pages are read
    Then no page says that a session that recorded no process counts as alive

  Scenario: the manual says what a torn last line of the log needs
    Given the manual of the repository
    When the page on durability is read
    Then it says that every read refuses the log until the repair command runs
    And it does not say that a read removes the partial line

  Scenario: the manual describes sessions as tabs of the task's workspace
    Given the manual of the repository
    When the page on troubleshooting is read
    Then its sections on a session's window describe a tab in the workspace of the task
