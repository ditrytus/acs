Feature: acs init writes nothing when it refuses

  Scenario: an init that is refused writes nothing
    Given an empty directory
    When a harness session with no agent runs init with a library profile there
    Then the command is refused
    And the directory is still empty

  Scenario: the human's init with a library profile makes a project
    Given an empty directory
    When the human runs init with a library profile there
    Then the directory has a project, its profile and the coordinator's prose
