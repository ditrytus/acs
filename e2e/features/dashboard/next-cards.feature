Feature: what waits for the human, in the detail of the new dashboard

  Scenario: a task with nothing that waits has no card
    Given a task "Quiet" in development
    When the human opens the detail of "Quiet" on the new dashboard
    Then the detail has no card

  Scenario: an answer goes to its question
    Given a task "Asked" in development with an open question "Which port?"
    And the detail of "Asked" is open on the new dashboard
    When the human writes "8080" in the box of the question and presses "Answer"
    Then the task's history has the answer "8080" to that question
    And the detail has no card for the question

  Scenario: an empty answer is not sent
    Given a task "Asked" in development with an open question "Which port?"
    And the detail of "Asked" is open on the new dashboard
    When the human presses "Answer" with an empty box
    Then the card says that an answer needs a text
    And the task's history has no answer

  Scenario: an assumption is acknowledged with an empty box
    Given a task "Assumed" in development with an open assumption "Port 8080"
    And the detail of "Assumed" is open on the new dashboard
    When the human presses "Acknowledge" on the card of the assumption
    Then the task's history says that the human acknowledged the assumption
    And the detail has no card for the assumption

  Scenario: an objection is a rejection with the text as its note
    Given a task "Assumed" in development with an open assumption "Port 8080"
    And the detail of "Assumed" is open on the new dashboard
    When the human writes "Use 9090" in the box of the assumption and presses "Object with this text"
    Then the task's history says that the human rejected the assumption with the note "Use 9090"

  Scenario: two assumptions have two boxes
    Given a task "Assumed" in development with open assumptions "Port 8080" and "No TLS"
    And the detail of "Assumed" is open on the new dashboard
    When the human writes "Use TLS" in the box of "No TLS" and presses its "Object with this text"
    Then the task's history says that the human rejected "No TLS" with the note "Use TLS"
    And the detail still has the card of "Port 8080"

  Scenario: a status that the human owns has a card with its moves
    Given a task "Offered" in proposed
    And the detail of "Offered" is open on the new dashboard
    When the human writes "Go" in the box of the status card and presses the move to new
    Then the task "Offered" is in new, with the note "Go"

  Scenario: a move that needs a note is not sent without one
    Given a task "Built" in review
    And the detail of "Built" is open on the new dashboard
    When the human presses the move "send-back" on the status card with an empty box
    Then the card says that this move needs a note
    And the task "Built" is still in review

  Scenario: the move button stays disabled while the page has not heard of the move
    Given a task "Other" in development
    And a task "Offered" in proposed
    And the detail of "Offered" is open on the new dashboard
    Then the move button of "Offered" stays disabled after a move, also when the human looks at "Other" before the answer

  Scenario: a session that waits in its window has a card that asks for the window
    Given a task "Busy" in development with a developer session that waits for a permission
    And the detail of "Busy" is open on the new dashboard
    When the human presses the window button on the card of the permission
    Then the window of that session is asked for

  Scenario: a box keeps its text when the task changes
    Given a task "Asked" in development with an open question "Which port?"
    And the detail of "Asked" is open on the new dashboard
    And the human has written "80" in the box of the question
    When an agent writes a note on "Asked"
    Then the box of the question has "80"
    And the box is the same element as before, and still has the focus

  Scenario: a box keeps its focus when another card leaves
    Given a task "Assumed" in development with open assumptions "Port 8080" and "No TLS"
    And the detail of "Assumed" is open on the new dashboard
    And the human has written "Use" in the box of "No TLS"
    When the developer withdraws the assumption "Port 8080"
    Then the detail has no card of "Port 8080"
    And the box is the same element as before, and still has the focus

  Scenario: a minute writes nothing of a card
    Given a task "Asked" in development with an open question "Which port?"
    And the new dashboard is open with a clock that a step can move
    And the human opens the detail of "Asked"
    And the detail has the card of the question
    When a minute passes under the open detail
    Then nothing of the detail but its ages was redrawn

  Scenario: a box keeps its text after a reload
    Given a task "Asked" in development with an open question "Which port?"
    And the detail of "Asked" is open on the new dashboard
    And the human has written "80" in the box of the question
    When the human reloads the page
    Then the box of the question has "80"

  Scenario: in a box the keys are text, and the key for send presses the main button
    Given a task "Asked" in development with an open question "Which port?"
    And the detail of "Asked" is open on the new dashboard
    When the human types "jkn[ 8080" in the box of the question and presses the key for send
    Then the task's history has the answer "jkn[ 8080" to that question
    And the page has opened no box, and the left column is shown

  Scenario: the key for send objects when the box of an assumption has text
    Given a task "Assumed" in development with an open assumption "Port 8080"
    And the detail of "Assumed" is open on the new dashboard
    When the human types "Use 9090" in the box of the assumption and presses the key for send
    Then the task's history says that the human rejected the assumption with the note "Use 9090"
    And the detail has no card for the assumption

  Scenario: the key for send acknowledges when the box of an assumption is empty
    Given a task "Assumed" in development with an open assumption "Port 8080"
    And the detail of "Assumed" is open on the new dashboard
    When the human presses the key for send in the box of the assumption
    Then the task's history says that the human acknowledged the assumption

  Scenario: the key for send acknowledges when the box of an assumption holds only spaces
    Given a task "Assumed" in development with an open assumption "Port 8080"
    And the detail of "Assumed" is open on the new dashboard
    When the human types "   " in the box of the assumption and presses the key for send
    Then the task's history says that the human acknowledged the assumption

  Scenario: a refused send keeps the text
    Given a task "Asked" in development with an open question "Which port?"
    And the detail of "Asked" is open on the new dashboard
    And the human has written "8080" in the box of the question
    When an agent's answer closes the question, and the human presses "Answer"
    Then the page says that the question is already closed
    And the text "8080" is not lost

  Scenario: a detail that opens again shows no card for an assumption acknowledged meanwhile
    Given a task "Asked" in development with open assumptions "Port 1" and "Port 2"
    And the new dashboard is open
    And the human has opened and closed the detail of "Asked"
    When the assumption "Port 1" of "Asked" is acknowledged
    And the human opens the detail of "Asked" while the answer about what waits is held back
    Then the detail has no card of "Port 1"

  Scenario: a detail that opens again shows no card for a question answered meanwhile
    Given a task "Asked" in development with an open question "Which port?"
    And the new dashboard is open
    And the human has opened and closed the detail of "Asked"
    When the question of "Asked" is answered from the command line
    And the human opens the detail of "Asked" while the answer about what waits is held back
    Then the detail has no card for the question

  Scenario: a detail that opens again with nothing changed shows its cards at once
    Given a task "Asked" in development with an open assumption "Port 1"
    And the new dashboard is open
    And the human has opened and closed the detail of "Asked"
    When the human opens the detail of "Asked" while the answer about what waits is held back
    Then the detail still has the card of "Port 1"

  Scenario: the card of a type of its own sends the answer with its outcome
    Given a task "Asked" in development with an open remark "Which port?" that takes an answer
    And the detail of "Asked" is open on the new dashboard
    When the human writes "Use 9090" on the card of the remark and presses "Seen"
    Then the task's history says that the human closed the remark with "seen" and the answer "Use 9090"
