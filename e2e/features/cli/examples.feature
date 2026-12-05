Feature: the example profile's scripts

  Scenario: a trigger reads the PR when gh prints a hint on its error stream
    Given a gh that answers with a merged PR and prints a hint on its error stream
    When the example trigger for a merged PR runs for a task with that PR
    Then the trigger says that the PR is merged

  Scenario: a check keeps the reason when gh fails
    Given a gh that fails with the reason "not found"
    When the example check for a merged PR runs for a task with a PR link
    Then the check refuses and its message holds "not found"

  Scenario: the merge move updates the branch and turns on auto-merge
    Given a task "First" in human-review with a PR that is behind its base
    And a gh that records what it is asked
    When the human merges "First" on the board
    Then gh was asked to update the branch of the PR, then to merge it when its checks pass

  Scenario: a PR with a conflict is not merged from the board
    Given a task "First" in human-review with a PR that has a conflict
    When the human merges "First" on the board
    Then the move is refused and says that the PR has a conflict

  Scenario: a red check after the merge move sends the task back
    Given a task "First" in human-review that the human asked to merge
    When the checks of its PR turn red
    Then "First" is in in-development, and the note names the failed check
    And gh was asked to turn auto-merge off

  Scenario: the board stops after three updates
    Given a task "First" in human-review that the human asked to merge
    When its base moves three times before the PR merges
    Then the board asks the human about "First" and updates its branch no more

  Scenario: a merged PR moves the task on
    Given a task "First" in human-review that the human asked to merge
    When the PR of "First" is merged and the board is polled for it
    Then "First" is in done

  Scenario: a task that the human sends back after the merge move is not merged
    Given a task "First" in human-review that the human asked to merge
    When the human sends "First" back to the developer
    Then gh was asked to turn auto-merge off

  Scenario: a PR that targets another branch is not merged from the board
    Given a task "First" in human-review with a PR that is stacked on another branch
    When the human merges "First" on the board
    Then the move is refused and says that the PR targets another branch

  Scenario: the human can ask to merge a second time
    Given a task "First" in human-review that the human asked to merge
    When the human merges "First" on the board
    Then the move is made, and gh was asked again to merge the PR when its checks pass

  Scenario: a task that comes back after its merge is not updated unasked
    Given a task "First" whose PR the board merged
    And "First" is in human-review again with a new PR that is behind its base
    When the board is polled
    Then gh was not asked to change the new PR
    And the human can merge "First" on the board

  Scenario: a refused auto-merge leaves a draft PR a draft
    Given a task "First" in human-review with a draft PR on a repository that allows no auto-merge
    When the human merges "First" on the board
    And the board is polled
    Then the move is refused, the PR is still a draft, and "First" is in human-review
