Feature: the header of the new dashboard shows the project's roles

  Scenario: the header shows the project's roles
    Given a project with a coordinator session and an architect session
    When the human opens the new dashboard
    Then the header has the role coordinator and the role architect, each with a mark

  Scenario: a role that works shows that it works
    Given a project with a coordinator session whose last tool use is a few seconds old
    And the new dashboard is open
    Then the role coordinator has the mark of a session that works

  Scenario: a role in a turn with no sign claims nothing
    Given a project with a coordinator session in a turn, whose last sign of life is ten minutes old
    And the new dashboard is open
    Then the role coordinator has the mark of a session with no sign

  Scenario: a role that waits in its window needs the human
    Given a project with a coordinator session that waits for a permission
    And the new dashboard is open
    Then the role coordinator has the mark of a session that waits in its window

  Scenario: a role with no session shows the mark for none
    Given a project with a coordinator session and a role librarian with no session
    And the new dashboard is open
    Then the role librarian has the mark of no session

  Scenario: a long list of roles folds
    Given a project with nine roles
    When the human opens the new dashboard
    Then the header shows four roles and "+5 roles"

  Scenario: the folded item carries the most urgent mark
    Given a project with nine roles, where the last one waits for a permission
    And the new dashboard is open
    Then the item "+5 roles" of the roles has the mark of a session that waits in its window

  Scenario: the folded item opens a list of the hidden roles
    Given a project with nine roles, where the last one waits for a permission
    And the new dashboard is open
    When the human presses the item "+5 roles" of the roles
    Then the list of hidden roles shows 5 roles
    And the role watcher has the mark of a session that waits in its window

  Scenario: a click on a role asks for its window
    Given a project with a coordinator session that can be put in front
    And the new dashboard is open
    When the human presses the role coordinator
    Then the board is asked to put the coordinator's window in front

  Scenario: a role's session that changes shows without a reload
    Given a project with a coordinator session whose last tool use is a few seconds old
    And the new dashboard is open
    When the coordinator session waits for a permission
    Then the role coordinator has the mark of a session that waits in its window

  Scenario: the roles do not change the height of the header
    Given a project with nine roles
    And the new dashboard is open in a narrow window
    Then the header is as high as with no role, and shows the state of the board

  Scenario: a very narrow window keeps the folded item whole
    Given a project with nine roles
    And the new dashboard is open in a very narrow window
    Then the item "+5 roles" of the roles shows whole

  Scenario: the roles claim nothing while the board does not answer
    Given a project with a coordinator session, and the new dashboard is open
    When the dashboard stops answering
    Then the role coordinator has the mark "not known"

  Scenario: a role that was resumed shows that it works
    Given a project whose coordinator session was started and then resumed by acs
    And the coordinator works on a turn
    When the human opens the new dashboard
    Then the header shows the coordinator as working, not as starting

  Scenario: a role that was resumed shows its sign of life
    Given a project whose coordinator session was started and then resumed by acs
    And the coordinator's session reported activity a minute ago
    When the human opens the new dashboard
    Then the coordinator's sign of life is a minute old
