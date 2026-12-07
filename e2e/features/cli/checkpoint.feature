Feature: the push of a checkpoint does not hold up the command
  A command that changes a task makes a checkpoint of the log, and the push of
  that checkpoint runs after the command returns. acs check reports a push that
  failed, and a remote that is behind.

  Background:
    Given a fixture project with the e2e profile

  Scenario: a command does not wait for the push of its checkpoint
    Given a board whose remote answers a push slowly
    And a task "First" in new
    When the human edits the title of "First"
    Then the command returns before the push ends
    And the remote has the checkpoint of that edit after the push ends

  Scenario: the check reports a push that failed
    Given a board whose remote refuses a push
    And a task "First" in new
    When the human edits the title of "First"
    And the push of that checkpoint has ended
    And the human runs acs check
    Then it refuses
    And the output says that the last push of a checkpoint failed

  Scenario: the check reports a remote that is behind
    Given a board whose remote has an older checkpoint than the project
    When the human runs acs check
    Then it refuses
    And the output says that the remote is behind and names the command that pushes

  Scenario: the check passes when the remote has the last checkpoint
    Given a board whose remote has the last checkpoint
    When the human runs acs check
    Then it passes

  Scenario: acs checkpoint returns only when its push has ended
    Given a board whose remote answers a push slowly
    And a task "First" in new
    When the human starts acs checkpoint
    Then it has not returned
    When the remote answers
    Then the command ended after the push and says that the ref is pushed
    And the remote has the last checkpoint

  Scenario: two pushes at once leave the remote at the newer checkpoint
    Given a board whose remote answers a push slowly
    And a task "First" in new
    When the human edits the title of "First" twice
    Then the remote has the checkpoint of that edit after the push ends
