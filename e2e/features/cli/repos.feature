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
    And the worktree is gone and the branch is gone from the bare repository

  Scenario: a task on a normal repository still finishes as before
    Given a task "Plain" in new that was started
    When the task's branch is pushed and the task is moved through to its finishing move
    Then the task is in done and its worktree is gone
