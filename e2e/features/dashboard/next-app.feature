Feature: the new dashboard as an installed app

  Scenario: the app's badge has the count of what needs the human
    Given a task "Asked" in development with an open question "Which port?"
    And a task "Quiet" in development
    When the human opens the new dashboard
    Then the page sets the app's badge to 1

  Scenario: the badge follows the board
    Given a task "Asked" in development with an open question "Which port?"
    And the new dashboard is open
    When the human answers the question of "Asked"
    Then the page clears the app's badge

  Scenario: the badge does not follow the filters
    Given a task "Asked" in development with an open question "Which port?"
    And the new dashboard is open
    When the human unticks "awaiting-decision" in the Status block
    Then the list shows 0 rows
    And the app's badge is still 1

  Scenario: the badge keeps its count while the board does not answer
    Given a task "Asked" in development with an open question "Which port?"
    And the new dashboard is open
    When the dashboard stops
    Then the new page says that its connection is lost
    And the app's badge is still 1

  Scenario: a browser with no badge call gets no error
    Given a task "Asked" in development with an open question "Which port?"
    And a browser with no badge
    When the human opens the new dashboard
    Then the title of the page starts with "(1)"
    And the page has had no error

  Scenario: the title carries the count
    Given a task "Asked" in development with an open question "Which port?"
    When the human opens the new dashboard
    Then the title of the page starts with "(1)"
    And the title of the page then names the project

  Scenario: the page can be installed
    When the human opens the new dashboard
    Then the page's manifest has a name, a start address, a window of its own and icons

  Scenario: the icon of the tab is the project's emoji
    Given a project "orchard" with the emoji "🍎"
    When the human opens the new dashboard
    Then the icon of the page is a picture that holds "🍎"

  Scenario: the installed app gets the project's emoji
    Given a project "orchard" with the emoji "🍎"
    When the browser reads the manifest of the new dashboard
    Then every icon of the manifest is the picture that holds "🍎"

  Scenario: a project with no emoji keeps the plain icon
    Given a project "orchard" with no emoji
    When the human opens the new dashboard
    Then the icon of the page and of the manifest is the plain icon

  Scenario: a burst of events does not start a read for each event
    Given the new dashboard is open
    When 20 notes are written on the board at once
    Then the page asks for the list of tasks at most 3 times
    And the page asks for the project at most 3 times

  Scenario: the page shows the last event of a burst
    Given the new dashboard is open with a task "First" in new
    When "First" gets 20 notes at once, and then moves to parked
    Then the list shows "First" in parked

  Scenario: two reads of the same kind never overlap
    Given the new dashboard is open and the answer to the list of tasks is held back
    When a note is written on the board
    Then the page does not ask for the list of tasks again until the held answer arrives

  Scenario: a read with no answer does not stop the page for good
    Given the new dashboard is open and one answer to the list of tasks never arrives
    When the limit of a read passes and a note is written on the board
    Then the page asks for the list of tasks again

  Scenario: a read with no answer counts as no answer from the board
    Given the new dashboard is open and one answer to the list of tasks never arrives
    When the limit of a read passes
    Then the new page says that its connection is lost

  Scenario: a burst of events does not start a read of the open task for each event
    Given a task "Asked" in development with an open question "Which port?"
    And the new dashboard is open
    And the human opens the detail of "Asked"
    When "Asked" gets 20 notes at once while the answers about it are held back
    Then the page asks for the task "Asked" at most 3 times
    And the page asks for what waits for the human at most 3 times

  Scenario: a task that the human opens is read with no new read of the list
    Given a task "Asked" in development with an open question "Which port?"
    And the new dashboard is open
    When the human opens the detail of "Asked"
    Then the page asks for the task "Asked" once
    And the page does not ask for the list of tasks

  Scenario: a task that the human opens during a round does not wait for the next list
    Given the new dashboard is open with the tasks "First" and "Second"
    And the human has opened "First", and the answer about it is held back
    And a note is written on the board
    When the human opens "Second" while the list of tasks is held back
    And the answer about "First" arrives
    Then the page asks for the task "Second" once

  Scenario: the root address shows the dashboard
    Given a project with a task "First"
    When the human opens the root address of the dashboard
    Then the browser is on the new page, and the list shows "First"

  Scenario: an old link to a task opens the task
    Given a project with a task "First"
    When the human opens a link to "First" in the form that the old page used
    Then the detail of "First" is open on the new page

  Scenario: the old page is not served
    Given a running dashboard
    When the browser asks for a file of the old page
    Then the answer is not that file

  Scenario: the top bar names the project
    Given a project "orchard" with the emoji "🍎"
    When the human opens the new dashboard
    Then the top bar shows "🍎" and "orchard" before the roles
    And the title of the window holds "orchard"

  Scenario: a project with no emoji shows its name alone
    Given a project "orchard" with no emoji
    When the human opens the new dashboard
    Then the top bar shows "orchard" and no emoji

  Scenario: a long name leaves room for the roles
    Given a project with a name of 60 letters and nine roles
    When the human opens the new dashboard
    And the window of the dashboard is 850 pixels wide
    Then the top bar has one line, and the name is cut

  Scenario: a short name stays whole in a narrow window
    Given a project "grove" with the emoji "🌳" and nine roles
    When the human opens the new dashboard
    And the window of the dashboard is 600 pixels wide
    Then the top bar shows the name "grove" whole

  Scenario: the folded item stays whole beside the project in a very narrow window
    Given a project "grove" with the emoji "🌳" and nine roles
    And the new dashboard is open in a window 330 pixels wide
    Then the item "+5 roles" of the roles shows whole

  Scenario: the top bar follows the project's configuration
    Given a project "orchard" with the emoji "🍎"
    And the new dashboard is open
    When the project's configuration changes to "grove" with the emoji "🌳"
    Then the top bar shows "🌳" and "grove" before the roles
    And the title of the window holds "grove"

  Scenario Outline: a narrow window shows no part of the emoji or of a letter
    Given a project "orchard" with the emoji "🍎"
    And the new dashboard is open in a window <width> pixels wide
    Then the emoji of the project shows whole or not at all
    And the name of the project shows with a whole ellipsis, whole, or not at all

    Examples:
      | width |
      | 352   |
      | 374   |

  Scenario: the page loads with every module's names resolved
    Given a project with a task "First"
    When the human opens the new dashboard
    Then the list shows "First"
    And the page reported no error of a name that is not defined
