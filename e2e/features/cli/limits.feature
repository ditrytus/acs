Feature: a limit over a set of statuses

  Background:
    Given a project whose profile limits the statuses in-development and in-review together to 1 task

  Scenario: a start into a full set is refused
    Given a task "First" in in-development
    And a task "Second" in new
    When the coordinator starts "Second"
    Then the move is refused and names the limit and "First"
    And "Second" is still in new

  Scenario: a move inside a full set passes
    Given a task "First" in in-review
    When the reviewer sends "First" back
    Then "First" is in in-development

  Scenario: a task that leaves the set makes room
    Given a task "First" in in-review
    And a task "Second" in new
    When "First" moves to human-review
    And the coordinator starts "Second"
    Then "Second" is in in-development

  Scenario: a human's move passes a full set
    Given a task "First" in in-development
    And a task "Second" in new
    When the human starts "Second"
    Then "Second" is in in-development

  Scenario: a waiting task frees its slot
    Given a task "First" that asked a question from in-development
    And a task "Second" in new
    When the coordinator starts "Second"
    Then "Second" is in in-development

  Scenario: an answered task resumes past a full limit
    Given a task "First" that asked a question from in-development
    And a task "Second" in in-development
    When the coordinator answers the question of "First"
    Then "First" does not wait
    And the limit holds 2 of 1 tasks

  Scenario: a triggered move into a full set waits for a later poll
    Given a task "First" in human-review whose trigger for a conflict fires
    And a task "Second" in in-development
    When the board is polled
    Then "First" is still in human-review, and the poll reports no error
    When "Second" moves to human-review
    And the board is polled
    Then "First" is in in-development

  Scenario: a triggered move that waits says which limit holds it
    Given a task "First" in human-review whose trigger for a conflict fires
    And a task "Second" in in-development
    When the board is polled
    Then acs show of "First" says under the conflict transition that the limit in-flight is full

  Scenario: the origin of a limit that a child profile changes is shown on that limit
    Given a library profile with the limits "in-flight" and "reviews"
    And a project profile that sets only the max of "in-flight"
    When the human prints the merged profile with origins
    Then "in-flight" is marked as from the project profile
    And "reviews" is marked as from the library profile

  Scenario: acs limits shows how full a limit is
    Given a project whose profile limits the statuses in-development and in-review together to 2 tasks
    And a task "First" in in-development
    And a task "Second" in new
    When the human asks for the limits
    Then the limit holds 1 of 2 tasks and names "First"

  Scenario: a task that waits on a question is not counted
    Given a project whose profile limits the statuses in-development and in-review together to 2 tasks
    And a task "First" that asked a question from in-development
    When the human asks for the limits
    Then the limit holds 0 of 2 tasks

  Scenario: the coordinator's rules except a full limit from what it shows the human
    Given a profile with a limit
    When the human prints the prompt of the coordinator
    Then the prompt says to show the human the error of a refused move
    And the prompt excepts a move that a full limit refuses
