Feature: A repository's own check
  The repo-check validator runs the check that the task's repository
  declares, so a project with several repositories hands over each one
  with its own command.

  Background:
    Given a fixture project with the e2e profile whose hand-over validates with repo-check

  Scenario: a repository's entry names its check
    Given acs.yaml maps the repository "docs" with the check "sh ok.sh"
    And a task "Docs" on the repository "docs" in in-development
    When the developer hands the task over
    Then the task is in review
    And the file ok.sh in the task's worktree was run

  Scenario: the project's own repository uses the top-level check
    Given acs.yaml sets the top-level check "sh ok.sh"
    And a task "Own" in in-development
    When the developer hands the task over
    Then the task is in review

  Scenario: with no check declared, make check runs as before
    Given a task "Plain" in in-development
    When the developer hands the task over
    Then the refusal names "make check"

  Scenario: a failing repository check refuses with its output
    Given acs.yaml maps the repository "docs" with the check "sh fail.sh"
    And a task "Bad" on the repository "docs" in in-development
    When the developer hands the task over
    Then the task is still in in-development
    And the refusal contains "the check says no"

  Scenario: acs show names the resolved command
    Given acs.yaml maps the repository "docs" with the check "sh ok.sh"
    And a task "Shown" on the repository "docs" in in-development
    Then acs show says "repo-check: sh ok.sh runs at the time of the move"

  Scenario: the dotfiles check looks only at changed files
    Given a repository with a committed broken.json and a branch that changes only good.json
    When checks/dotfiles.sh runs on the branch
    Then it exits 0 and says "checked 1 files"
    When the branch also changes a file bad.sh with a syntax error
    Then checks/dotfiles.sh exits 1 and names bad.sh

  Scenario: the dotfiles check compares with main when origin does not have the base branch
    Given a repository with a committed broken.json and a branch that changes only good.json
    When checks/dotfiles.sh runs on the branch of a task whose base branch origin does not have
    Then it exits 0 and says "checked 1 files"

  Scenario: the dotfiles check reads a file name with a space
    Given a repository with a committed broken.json and a branch that changes only good.json
    When the branch also changes a file "sp ace.sh" with a syntax error
    Then checks/dotfiles.sh exits 1 and names "sp ace.sh"

  Scenario: a shortcut that is no move of the status fails the check
    Given a profile whose status new lists the shortcut "accept"
    When the human checks the project
    Then the check fails and names the status new and the shortcut "accept"
