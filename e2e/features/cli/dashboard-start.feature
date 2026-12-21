Feature: the start of the dashboard

  Scenario: a board that cannot be read is named as the reason
    Given a project whose log has a line that cannot be read
    When the human starts the dashboard on a free port
    Then the start fails and names the line of the log
    And the message does not say that a port is taken

  Scenario: a taken port is named as the reason
    Given a project and a port that another process holds
    When the human starts the dashboard on that port
    Then the start fails and says that the port is taken and how to pick another
