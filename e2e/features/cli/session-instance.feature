@slow
Feature: A status with instance new gets a fresh session on every entry
  In a status whose instance is new, a move or acs spawn closes the owner's
  live session on the task at once, and starts a new one.
  A status whose instance is reuse wakes the live session.

  Background:
    Given a fixture project with the e2e profile, backend cmux and a fake cmux

  Scenario: a move into an instance-new status replaces the live session
    Given a task "Redeploy" in rollout with a live deployer session
    When the task moves out of rollout and back in, with agent.spawn on the move back
    Then the first deployer session is closed, with a session.closed event on the task, and no message was typed into it
    And a deployer session with a new tab is started for the task

  Scenario: a move into an instance-reuse status wakes the live session
    Given a task "Keep" in in-development with a developer session that is alive
    When the task is handed over and a reviewer session starts
    And the coordinator wakes the developer by sending the task back
    Then the wake was typed into the "developer" tab and not into "reviewer"
    And no workspace was closed

  Scenario: instance new with a dead session starts fresh, not resumed
    Given a task "Gone" in rollout whose deployer session's process is gone
    When the task moves out of rollout and back in, with agent.spawn on the move back
    Then a deployer session with a new tab is started for the task
    And no launcher resumes a session

  Scenario: acs spawn by hand follows the status
    Given a task "By hand" in rollout with a live deployer session
    When the human runs acs spawn on the task for the deployer
    Then the first deployer session is closed, with a session.closed event on the task, and no message was typed into it
    And a deployer session with a new tab is started for the task

  Scenario: another role's session on the task is left alone
    Given a task "Two roles" in in-review with a live reviewer session and a live deployer session
    When the coordinator moves the task into rollout with agent.spawn
    Then the reviewer's tab was neither asked nor closed
    And a deployer session with a new tab is started for the task

  Scenario: a move that replaces a session types nothing into it
    Given a task "Swap" in in-development with a reader session that is alive
    When the developer hands "Swap" over
    Then the first reader session is closed, with a session.closed event on the task, and no message was typed into it
    And the replacement starts, and its first message says nothing about a predecessor's note

  Scenario: a move that closes the sessions of a task types nothing into them
    Given a task "Finish" in rollout with a deployer session that is alive
    When the coordinator finishes "Finish"
    Then the deployer session is closed, and no message was typed into it

  Scenario: a forced spawn replaces the session at once
    Given a task "Forced" in in-development with a developer session that is alive
    When the human runs acs spawn on it with --force-new
    Then the replacement starts, and the fake cmux received no send to the first session's tab

  Scenario: the flag for the wait is gone
    Given a task "Flag" in in-development with a developer session that is alive
    When the human runs acs spawn on it with --force-new and --handoff-timeout 30s
    Then the command is refused and names the flag as unknown

  Scenario: a session that was started again outside acs counts as alive
    Given a task "First" in in-development with a developer session that waits for a permission
    And the process of that session is gone
    When the same session starts again with no acs variable in its environment
    Then acs show says the developer session of "First" is alive
    And it does not say that the session waits for a permission

  Scenario: a session that was resumed before the session index existed comes back at its next start
    Given a task "First" in in-development with a developer session that waits for a permission
    And the process of that session is gone
    And the session index is empty
    When the human runs acs check
    And the same session starts again with no acs variable in its environment
    Then acs show says the developer session of "First" is alive

  Scenario: a project is removed whole when its scenario ends while a replacement session still starts
    Given a task "Long" in in-development with a developer session that is alive
    When the human runs acs spawn on it with --force-new and the scenario ends before the replacement has started
    Then the folder of the project is gone
    And no process of the project is left

  Scenario: a process that survives its project cannot reach the real cmux
    Given a project with a session backend, and a process of it that still runs
    When the folder of the project is removed
    And that process starts a session
    Then the real cmux received no command
    And the process failed in words

  Scenario: a command in a restored session finds its board, agent and task
    Given a task "Busy" in in-development with a developer session
    When the session is restored without its variables, in the task's worktree
    And the session writes a note on "Busy"
    Then the task's history has the note, written by the developer

  Scenario: a restored session says who it is
    Given a task "Busy" in in-development with a developer session
    When the session is restored without its variables, in the task's worktree
    And the session asks who it is
    Then the answer names the developer and "Busy", and says that they come from the session's record

  Scenario: a restored session runs the first command of its prompt and gets its task
    Given a task "Busy" in in-development with a developer session
    When the session is restored without its variables, in the task's worktree
    And the session runs the first command of its prompt
    Then the answer is the task "Busy"

  Scenario: a harness session that the board does not know is never the human
    Given a task "Busy" in in-development
    When a harness session with no record and no variables writes a note on "Busy"
    Then the command is refused
    And the task's history has no new note

  Scenario: a restored session gets no version notice
    Given a task "Busy" in in-development with a developer session
    And the session is restored without its variables, in the task's worktree
    And the binary is newer than the one the session started with
    When the session runs a command
    Then the command works
    And it prints no version notice

  Scenario: a hook with no board in its environment and no record of its session does nothing
    Given a session that no board has recorded
    When the session's hook runs with no board in its environment
    Then the hook ends without an error
    And no board gets an event

  Scenario: a check of a restored session's move knows the agent
    Given a task "Busy" in in-development with a developer session
    And the hand-over has a check that records the agent it sees
    And the session is restored without its variables, in the task's worktree
    When the session hands the task over
    Then the check saw the agent "developer"

  Scenario: the human's move gives a check no agent
    Given a task "Busy" in in-development
    And the hand-over has a check that records the agent it sees
    When the human moves the task to in-review
    Then the check saw no agent

  Scenario: a restored session with only its agent set by hand still finds its task
    Given a task "Busy" in in-development with a developer session
    And the session is restored with only the agent set
    When the session shows its task with no id
    Then the answer is the task "Busy"

  Scenario: the list shows the sessions of a task as before, with a saved state
    Given a board with a saved state
    And a task "First" in in-development with a developer session
    When the developer session stops its turn
    And the human lists the tasks as JSON
    Then "First" has one developer session whose turn ended
    And the list read no raw event
