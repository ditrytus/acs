Feature: Tasks on other repositories
  A task works in the repository its repo label names, and its worktree is
  made and removed there, whatever kind of repository that is.

  Background:
    Given a fixture project with the e2e profile

  Scenario: a task on a bare repository starts and finishes
    Given a bare repository "mirror" with a main branch and a remote, mapped in acs.yaml with its own worktrees folder
    And a task "Bare" on the repository "mirror" in new
    When the coordinator starts the task
    Then the task's worktree exists under the worktrees folder on its own branch
    When the task's branch is pushed and the task is moved through to its finishing move
    Then the task is in done
    And the worktree is gone and the branch is gone from the repository

  Scenario: a task on a normal repository still finishes as before
    Given a task "Plain" in new that was started
    When the task's branch is pushed and the task is moved through to its finishing move
    Then the task is in done and its worktree is gone

  Scenario: a task on an existing remote branch gets a worktree without branch.create
    Given a repository "mirror" with a remote that has a branch "feature/theirs" ahead of main
    And a task "Review" on the repository "mirror" in new with the link branch "feature/theirs"
    When the coordinator starts the task through a start transition whose only action is worktree.create
    Then the task's worktree exists under the worktrees folder on the local branch "feature/theirs" tracking origin
    And acs show prints that workdir and that branch
    When the task is moved through to its finishing move
    Then the worktree is gone, the local branch is gone, and the remote branch "feature/theirs" still exists

  Scenario: a branch link that names no remote branch refuses the start
    Given a repository "mirror" with a remote that has a branch "feature/theirs" ahead of main
    And a task "Lost" on the repository "mirror" in new with the link branch "feature/nowhere"
    When the coordinator starts the task through a start transition whose only action is worktree.create
    Then the move is refused and the action's error names "feature/nowhere"
    And the task is still in new

  Scenario: a stacked task whose base is done starts from main
    Given a bare repository "mirror" with a main branch and a remote, mapped in acs.yaml with its own worktrees folder
    And a task "Base" on "mirror" that was started and pushed
    And a task "Stacked" on "mirror" in new, stacked on "Base"
    And "Base" is moved through to its finishing move
    And the branch of "Base" is gone from the bare repository
    When the coordinator starts "Stacked"
    Then the start passes
    And the task's branch starts from main
    And acs show says that branch.create started from main because the branch of "Base" is gone

  Scenario: a stacked task starts from the nearest base branch that exists
    Given a bare repository "mirror" with a main branch and a remote, mapped in acs.yaml with its own worktrees folder
    And tasks "A" on "mirror" with a branch on the bare repository, "B" stacked on "A" with a branch, and "C" in new stacked on "B"
    And the branch of "B" is gone from the bare repository
    When the coordinator starts "C"
    Then the start passes
    And the task's branch starts from the branch of "A"
    And acs show names "A" as the start and "B" as skipped

  Scenario: a check sees the branch of the base, not the branch the stacked task started from
    Given a bare repository "mirror" with a main branch and a remote, mapped in acs.yaml with its own worktrees folder
    And tasks "A" on "mirror" with a branch on the bare repository, "B" stacked on "A" with a branch, and "C" in new stacked on "B"
    And the branch of "B" is gone from the bare repository
    And a check on the hand-over move that prints ACS_STACKED_ON_BRANCH
    When the coordinator starts "C"
    Then acs show prints the branch of "C" and, after it, that it started from the branch of "A"
    When the developer hands "C" over
    Then the check printed the branch of "B"

  Scenario: a branch whose pushed tip the remote has since rewritten is removed
    Given a started task "Layer" with two commits pushed to origin
    And origin rewrites the task's branch to one unrelated commit and the local repository fetches it
    When the task is moved through to its finishing move
    Then the task is in done and its worktree is gone
    And the worktree is gone and the branch is gone from the repository
    And the finishing move's action says the tip was on origin's branch of the task before

  Scenario: a branch whose tip reached origin's default branch is removed after the remote branch is gone
    Given a started task "Merged" with one commit pushed to origin
    And origin merges the task's branch into main with a merge commit and deletes the branch, and the local repository fetches with prune
    When the task is moved through to its finishing move
    Then the task is in done and its worktree is gone
    And the worktree is gone and the branch is gone from the repository

  Scenario: a tip origin never saw is still refused
    Given a started task "Unpushed" with one commit pushed and a second commit not pushed
    When the human moves the task to done
    Then the move is refused and the action's error names "1 commit(s) that are not on origin"
    And the worktree and the branch still exist

  Scenario: a start in the same repository keeps the pruned ref of a task that is not done
    Given a started task "Layer" with two commits pushed to origin
    And the task "Layer" is in in-review
    And origin rewrites the task's branch to one unrelated commit and the local repository fetches it
    And origin deletes the branch of "Layer"
    And a second task "Next" starts in the same repository
    Then the remote-tracking branch of "Layer" still exists, and the start's event says it was kept for "Layer"
    When the human moves "Layer" to done
    Then its worktree is gone and its branch is gone from the repository

  Scenario: a start prunes the ref of a task that is done
    Given a started task "Old" with one commit pushed to origin
    And "Old" is moved through to its finishing move
    And origin deletes the branch of "Old"
    When a task "Next" starts in the same repository
    Then the remote-tracking branch of "Old" is gone

  Scenario: a merged branch's note says where its commits went
    Given a started task "Merged" with one commit pushed to origin
    And origin merges the task's branch into main with a merge commit and deletes the branch, and the local repository fetches with prune
    When the task is moved through to its finishing move
    Then the action's event says the tip is on origin's default branch and the branch's ref is gone
