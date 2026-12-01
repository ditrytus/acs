Feature: Traces from the board
  Every task is one trace, derived from the event log and sent to an OTLP
  endpoint the moment each span closes. The suite sends to a fake receiver
  that records what it got.

  Background:
    Given a fixture project with the e2e profile and a fake OTLP receiver

  Scenario: a finished task is one trace with a span per status stay
    Given a task "Traced" that went draft, new, in-development, review and was accepted to done
    When the human runs acs otel once
    Then the receiver got a span named by the task's id with no parent
    And it carries the attributes acs.task.id, acs.task.type "feature", acs.task.workflow "delivery", acs.task.title "Traced" and acs.task.final_status "done"
    And the receiver got spans named draft, new, in-development and review, each a child of the root, in the same trace
    And each stay starts at the time of the move into it and ends at the time of the move out of it
    And the draft span carries acs.transition "release" and acs.actor "human"

  Scenario: the move into a final status is a stay at the time of the finish
    Given a task "Finished" that went draft, new, in-development, review and was accepted to done
    When the human runs acs otel once
    Then the receiver got a span named done for the task, a child of the root
    And it starts and ends at the time of the accept, where the root ends
    And it carries acs.status "done", acs.status.category "done", acs.actor "human" and acs.task.lead_time_ms equal to the root's length
    And it carries no acs.transition

  Scenario: a dropped task gets a dropped stay
    Given a task "Dropped" in new that the human dropped
    When the human runs acs otel once
    Then the receiver got a span named dropped for the task, a child of the root, with acs.status.category "done"

  Scenario: a stay is exported the moment it ends, before the task is done
    Given a task "Early" in draft
    When the human releases the task to new with the CLI
    And the human runs acs otel once
    Then the receiver got a span named draft for the task
    And the receiver got no span named new and no root span for the task

  Scenario: a session is a span inside the stay it ran in
    Given a task "Worked" in in-development with a developer session
    When the developer's session ends with the reason "logout"
    And the human runs acs otel once
    Then the receiver got a span named developer whose parent is the in-development span of the task
    And it carries acs.agent "developer" and acs.session.end "ended:logout"
    And the receiver got no span named in-development for the task

  Scenario: a turn is a span inside its session
    Given a task "Turning" in in-development with a developer session
    When the developer's session starts a turn and stops
    And the developer's session ends with the reason "logout"
    And the human runs acs otel once
    Then the receiver got a span named turn whose parent is the developer span of the task
    And the turn starts at the turn start and ends at the stop

  Scenario: an interrupt is a span inside the stay it returns to
    Given a task "Asking" in in-development with a developer session
    When the developer asks "Which colour?" on the task
    And the human answers "blue" on the task
    And the human releases the task to review with the CLI as the developer
    And the human runs acs otel once
    Then the receiver got a span named awaiting-decision whose parent is the in-development span of the task
    And it carries acs.question "Which colour?" and acs.answer "blue"
    And the in-development span spans from the start to the hand-over, with the interrupt inside it

  Scenario: every span of a task names its task
    Given a task "Tagged" in in-development with a developer session
    When the developer asks "Ready?" on the task
    And the human answers "yes" on the task
    And the developer's session starts a turn and stops
    And the developer's session ends with the reason "logout"
    And the human releases the task to review with the CLI as the developer
    And the human runs acs otel once
    Then the in-development, developer, turn and awaiting-decision spans of the task each carry acs.task.id the task's id, acs.task.type "feature" and acs.task.workflow "delivery"
    And the receiver got no root span for the task

  Scenario: a note and an assumption are events on the stay
    Given a task "Noted" in draft
    When the human notes "shaped today" on the task
    And the human releases the task to new with the CLI
    And the human runs acs otel once
    Then the draft span of the task has an event task.noted with acs.note "shaped today" and acs.actor "human"

  Scenario: a blocker is a link to the other task's trace
    Given a task "Blocker" in draft
    And a task "Blocked" in draft that is blocked by "Blocker"
    When the human releases "Blocked" to new with the CLI
    And the human runs acs otel once
    Then the draft span of "Blocked" has a link to the trace of "Blocker" with acs.link "blocks" and acs.link.task the id of "Blocker"

  Scenario: ids are a function of the log, so a replay re-sends the same spans
    Given a task "Stable" in draft
    And the human released the task to new with the CLI
    When the human runs acs otel once
    And the human runs acs otel once again
    Then the receiver got the draft span of the task exactly once
    When the human runs acs otel once with replay
    Then the receiver got the draft span of the task twice, with the same trace id and span id

  Scenario: a replay says what it does to a store that has the history
    Given a task "Replayed" that went draft, new, in-development, review and was accepted to done
    When the human runs acs otel once
    And the human runs acs otel once with replay
    Then the receiver got every span of the task again, with the same ids
    And the command said on stderr that it is sending the whole history now, and that a store which already holds it will count every span twice in its metrics

  Scenario: the exporter follows the log while it runs
    Given a task "Followed" in draft
    And acs otel is running
    When the human releases the task to new with the CLI
    Then within five seconds the receiver got a span named draft for the task

  Scenario: the exporter follows a workflow that the profile gains while it runs
    Given acs otel is running
    When the profile gains a workflow "extra" with a task type "extra"
    And the human creates a task "Late" of type extra
    And the human releases the task to new with the CLI
    Then within five seconds the receiver got a span named draft for the task
    And it carries acs.status.category "todo"
    And the exporter still runs

  Scenario: a task of a workflow that the profile lost is exported, with no category
    Given a task "Orphan" in draft whose workflow the profile no longer has
    When the human runs acs otel once
    Then the command ends with no error
    And it names the task and the workflow "extra" once

  Scenario: the resource names the project and the headers travel
    Given the environment sets OTEL_EXPORTER_OTLP_HEADERS to "x-token=secret"
    And a task "Res" in draft that the human released to new with the CLI
    When the human runs acs otel once
    Then every span the receiver got has the resource attributes service.name "e2e", service.version the acs version, acs.project "e2e" and acs.prefix
    And the receiver saw the request header x-token "secret"

  Scenario: acs.yaml names the endpoint when the environment does not
    Given the environment has no OTLP endpoint
    And acs.yaml sets otel endpoint to the receiver's address
    And a task "Fallback" in draft that the human released to new with the CLI
    When the human runs acs otel once
    Then the receiver got a span named draft for the task

  Scenario: the environment wins over acs.yaml
    Given acs.yaml sets otel endpoint to an address nothing listens on
    And the environment sets the OTLP endpoint to the receiver's address
    And a task "Wins" in draft that the human released to new with the CLI
    When the human runs acs otel once
    Then the receiver got a span named draft for the task

  Scenario: no endpoint anywhere is refused in one line
    Given the environment has no OTLP endpoint
    And acs.yaml sets no otel endpoint
    When the human runs acs otel once
    Then it exits 2 and says to set OTEL_EXPORTER_OTLP_ENDPOINT or otel.endpoint in acs.yaml

  Scenario: gRPC is refused in one line
    Given the environment sets OTEL_EXPORTER_OTLP_PROTOCOL to "grpc"
    When the human runs acs otel once
    Then it exits 2 and says that only http/protobuf is supported

  Scenario: acs up skips the exporter when nothing is configured
    Given the environment has no OTLP endpoint
    And acs.yaml sets no otel endpoint
    When the human runs acs up
    Then its output has a line for otel that says "skipped: not configured"

  Scenario: acs up starts the exporter when an endpoint is configured
    When the human runs acs up
    Then its output has a line for otel that says "started"
    When the human runs acs up again
    Then its output has a line for otel that says "alive"

  Scenario: with logs on, every event of a task is a log record in its trace
    Given logs are on for acs otel
    And a task "Logged" in draft
    When the human notes "hello" on the task
    And the human runs acs otel once
    Then the receiver got log records task.created and task.noted for the task
    And each carries the task's trace id
    And the task.noted record carries the span id of the task's open draft span

  Scenario: with logs off, no log record is sent
    Given a task "Quiet" in draft
    When the human runs acs otel once
    Then the receiver got no log record

  Scenario: a log record carries the event's fields as attributes
    Given logs are on for acs otel
    And a task "Fields" in draft
    When the human notes "hello" on the task
    And the human runs acs otel once
    Then the task.noted record has the severity "INFO", acs.event.type "task.noted", acs.actor "human", acs.task.id the task's id and acs.text "hello"

  Scenario: a log record is sent once, and again after a replay
    Given logs are on for acs otel
    And a task "Once" in draft
    When the human runs acs otel once
    And the human runs acs otel once again
    Then the receiver got the task.created record exactly once
    When the human runs acs otel once with replay
    Then the receiver got the task.created record twice

  Scenario: logs on through the flag
    Given a task "Flagged" in draft
    When the human runs acs otel once with logs
    Then the receiver got log records task.created for the task

  @slow
  Scenario: a task session's launcher carries the task's trace context
    Given the project runs on a fake cmux
    And a task "Joined" in in-development that the coordinator started
    When the human reads the launcher script of the developer's session
    Then it exports OTEL_RESOURCE_ATTRIBUTES with acs.project "e2e", acs.task.id the task's id and acs.agent "developer"
    And it exports TRACEPARENT in the form 00-<trace>-<span>-01
    When the human hands the task over to in-review with the CLI as the developer
    And the human runs acs otel once
    Then the receiver got the in-development span of the task with that trace id and that span id

  @slow
  Scenario: a project session's launcher carries the project, not a trace
    Given the project runs on a fake cmux
    When the human runs acs start
    And the human reads the launcher script of the coordinator's session
    Then it exports OTEL_RESOURCE_ATTRIBUTES with acs.project "e2e" and acs.agent "coordinator" and no acs.task.id
    And it exports no TRACEPARENT

  @slow
  Scenario: resource attributes already in the environment are kept
    Given the project runs on a fake cmux
    And the environment sets OTEL_RESOURCE_ATTRIBUTES to "team=me,acs.agent=wrong"
    And a task "Merged" in in-development that the coordinator started
    When the human reads the launcher script of the developer's session
    Then it exports OTEL_RESOURCE_ATTRIBUTES with team "me", acs.agent "developer" and the acs keys once each

  @slow
  Scenario: a resumed session gets the same variables
    Given the project runs on a fake cmux
    And a task "Back" in in-development with a developer session whose process is gone
    When the human reads the launcher script of the developer's session
    And the coordinator runs acs spawn on the task
    Then the new launcher script exports the same TRACEPARENT as the first
