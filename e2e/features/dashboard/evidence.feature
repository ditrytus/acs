@old-dashboard
Feature: The evidence of a failed dashboard scenario
  The trace of a failed scenario does not say whether the page and the server
  still answered. The suite keeps that, so that the failure can be explained.

  Scenario: the evidence says what the page, the server and the board held
    Given a fixture project with the e2e profile
    And a task "Kept" in new
    And the dashboard is open
    When the suite keeps the evidence of this scenario
    Then the evidence says that the server runs and the page follows its stream
    And the evidence holds the board's last event
    And the evidence lists the page's browser process
