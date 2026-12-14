Feature: the filters of the new dashboard

  Scenario: every value starts ticked, with its count
    Given tasks "First" and "Second" in new, and a task "Third" in development
    When the human opens the new dashboard
    Then the Status block lists "new" with the count 2 and "in-development" with the count 1
    And every value of the Status block is ticked
    And the list shows 3 rows

  Scenario: unticking a value hides its tasks
    Given tasks "First" in new and "Third" in development
    And the new dashboard is open
    When the human unticks "new" in the Status block
    Then the list shows "Third" and not "First"
    And the row of "Third" is the same element as before

  Scenario: only keeps one value
    Given tasks in new, in development and in review
    And the new dashboard is open
    When the human chooses "only" on "in-review" in the Status block
    Then the list shows only the task in review

  Scenario: all ticks the block again
    Given tasks in new and in development
    And the new dashboard is open with "new" unticked in the Status block
    When the human chooses "all" in the Status block
    Then the list shows both tasks

  Scenario: a value that appears later shows when values were only unticked
    Given a task "First" in new and a task "Third" in development
    And the new dashboard is open with "new" unticked in the Status block
    When the human moves "Third" to in-review
    Then the list shows "Third"
    And the Status block lists "in-review", ticked

  Scenario: the filters are there after a reload
    Given tasks "First" in new and "Third" in development
    And the new dashboard is open with "new" unticked in the Status block
    When the human reloads the page
    Then "new" is unticked in the Status block
    And the list shows "Third" and not "First"

  Scenario: the column hides and comes back
    Given a task "First" in new
    And the new dashboard is open
    When the human presses the key for the left column
    Then the left column is hidden and the list is wider
    When the human presses the key for the left column
    Then the left column is shown

  Scenario: the human drags the edge of the left column to make it wider
    Given the new dashboard is open
    When the human drags the edge of the left column to make it wider
    Then the left column is wider and the list is narrower

  Scenario: the width of the left column is the human's, and a reload keeps it
    Given the new dashboard is open
    And the human drags the edge of the left column to make it wider
    When the human reloads the page
    Then the left column has the width the human set

  Scenario: the left column does not get narrower than its least width
    Given the new dashboard is open
    When the human drags the edge of the left column as far to the left as it goes
    Then the left column is as wide as its least width

  Scenario: a folded left column comes back at the human's width
    Given the new dashboard is open
    And the human drags the edge of the left column to make it wider
    When the human presses the key for the left column
    And the human presses the key for the left column
    Then the left column is shown with the width the human set

  Scenario: dragging the edge of the left column lights only that edge
    Given a task "First" in new
    And the new dashboard is open in a window 1000 pixels wide with the detail of "First" open
    When the human presses on the edge of the left column and moves it
    Then the edge of the left column is highlighted
    And the edge of the detail is not highlighted

  Scenario: a double click on the edge gives the default width back
    Given the new dashboard is open
    And the human drags the edge of the left column to make it wider
    When the human double-clicks the edge of the left column
    Then the left column has its default width

  Scenario: a row that comes back is the same row, and no other row is redrawn
    Given a task "First" in new
    And a task "Second" in draft
    And the new dashboard is open
    When the human unticks "new" in the Status block
    And the human chooses "all" in the Status block
    Then the list shows 2 rows
    And the rows that were there are the same elements as before
    And nothing was redrawn outside the row of "First"

  Scenario: the page works when the browser refuses its storage
    Given a task "First" in new
    And a browser that refuses its storage
    When the human opens the new dashboard
    And the human unticks "new" in the Status block
    Then the list shows 0 rows

  Scenario: a folded block stays open after the human opens it
    Given a task "First" in new
    And the new dashboard is open
    When the human opens the Type block
    And the human reloads the page
    Then the Type block lists "feature", ticked

  Scenario: only is reached with the keyboard
    Given tasks in new and in development
    And the new dashboard is open
    When the human tabs from the tick of "new" in the Status block and presses Enter
    Then the list shows only the task in new

  Scenario: no key acts on a selected row that the filters remove
    Given a task "First" in new
    And a task "Second" in draft
    And the new dashboard is open
    When the human selects the row of "First"
    And the human unticks "new" in the Status block
    And the human presses the key for a note
    Then no box is open

  Scenario: a status that no task has is offered
    Given a project with a task "First" in new and no parked task
    When the human opens the new dashboard
    Then the Status block lists parked with the count 0

  Scenario: a filter for a status that no task has yet fills later
    Given the new dashboard is open with a task "First" in new
    When the human keeps only the status parked
    Then the list is empty
    When "First" moves to parked
    Then the list shows "First"

  Scenario: every status of the profile is offered
    Given a project whose profile has two workflows
    When the human opens the new dashboard
    Then the Status block lists every status of both workflows

  Scenario: a label of an open task has a block
    Given a task "First" in new with the label team set to "red"
    When the human opens the new dashboard
    Then the column has a block "team" with the values "red" and none

  Scenario: a label that only done tasks carry has no block
    Given a task "Old" in done with the label team set to "red"
    And a task "First" in new with no label
    When the human opens the new dashboard
    Then the column has no block "team"

  Scenario: a label's values come from done and dropped tasks too
    Given a task "First" in new with the label team set to "red"
    And a task "Old" in dropped with the label team set to "blue"
    When the human opens the new dashboard
    Then the block "team" lists "red" and "blue"

  Scenario: the emoji of a task is no filter
    Given a task "First" in new with an emoji label
    When the human opens the new dashboard
    Then the column has no block for the emoji

  Scenario: a view that filters by initiative reads as before
    Given a saved view that keeps the initiative "alpha" only
    When the human opens the view on the new dashboard
    Then the list shows the tasks of the initiative "alpha" only

  Scenario: a long block has a search box and a short one has none
    Given a project whose Status block lists more than eight options
    When the human opens the filter column
    Then the Status block has a search box
    And a block with eight options or fewer has none

  Scenario: a text in a block's box narrows its options and not the tasks
    Given the filter column with the Status block open
    When the human types "review" in the box of the Status block
    Then the block shows only the options whose name holds "review", with that part marked
    And the list shows the same tasks as before

  Scenario: an option kept by "only" stays when the text hides it
    Given the Status block filtered to only "new"
    When the human types "review" in the box of the Status block
    Then "new" shows under "also ticked"

  Scenario: a ticked option hides with the rest when values were only unticked
    Given the filter column with "draft" unticked in the Status block
    When the human types "review" in the box of the Status block
    Then the block shows only the options whose name holds "review", with that part marked
    And nothing shows under "also ticked"

  Scenario: a text that finds no option says so
    Given the filter column with the Status block open
    When the human types "zzz" in the box of the Status block
    Then the block says that no option has "zzz"

  Scenario: a long text that finds no option ends in an ellipsis
    Given the filter column with the Status block open
    When the human types "waiting for a review" in the box of the Status block
    Then the line that says no option has it ends in an ellipsis

  Scenario: the text of a box is not kept
    Given a text in the box of the Status block
    When the human reloads the page
    Then the box of the Status block is empty

  Scenario: another view empties the box
    Given a text in the box of the Status block
    When the human opens the view "Needs you"
    Then the box of the Status block is empty

  Scenario: Reset empties the box
    Given a text in the box of the Status block of a changed view
    When the human resets the view
    Then the box of the Status block is empty

  Scenario: a fold empties the box
    Given a text in the box of the Status block
    When the human folds and opens the Status block
    Then the box of the Status block is empty

  Scenario: Escape clears the text, then leaves the box to the keys of the page
    Given a text in the box of the Status block
    When the human presses Escape
    Then the box of the Status block is empty and has the focus
    When the human presses Escape
    And the human presses the key for the left column
    Then the left column is hidden and the list is wider

  Scenario: the cross of a box clears its text
    Given a text in the box of the Status block
    When the human clears the box of the Status block with its cross
    Then the box of the Status block is empty and has the focus

  Scenario: Escape in a box leaves an open note box alone
    Given a text in the box of the Status block, beside an open note box
    When the human presses Escape
    Then the box of the Status block is empty and has the focus
    And the note box is still open

  Scenario: an Escape that ends an input composition keeps the text
    Given a text in the box of the Status block
    When an Escape ends an input composition in the box of the Status block
    Then the box of the Status block holds "review"

  Scenario: a key typed in a box is not a key of the page
    Given the box of the Status block has the focus
    When the human types "2"
    Then the box holds "2" and the view does not change

  Scenario: the box over the blocks finds a block by its name
    Given the filter column of a project
    When the human types "owne" in the box over the blocks
    Then the column shows the Owner block whole, with "Owne" marked in its name
    And no other block shows
    And the list shows the same tasks as before

  Scenario: the box over the blocks finds a block by an option
    Given the filter column with the Status block folded
    When the human types "parked" in the box over the blocks
    Then the Status block shows open with only the option "parked"
    And a line says how many more options the Status block has
    And the list shows the same tasks as before

  Scenario: the line of how many more shows the whole block
    Given the filter column with the Status block folded
    When the human types "parked" in the box over the blocks
    And the human asks for the rest of the Status block
    Then the Status block shows every option, with "parked" marked

  Scenario: a block found by an option has no box of its own
    Given the filter column of a project
    When the human types "parked" in the box over the blocks
    And the human clicks the header of the Status block
    Then the Status block has no search box
    And the Status block shows open with only the option "parked"
    When the human clears the box over the blocks
    Then the Status block is open with every option

  Scenario: a key reaches the box over the blocks from a hidden column
    Given the new page with the filter column hidden
    When the human presses the key of the box over the blocks
    Then the column shows and its box has the focus

  Scenario: a key reaches the box over the blocks from the list
    Given the filter column of a project
    When the human presses the key of the box over the blocks
    Then the column shows and its box has the focus

  Scenario: a text that finds nothing says so
    Given the filter column of a project
    When the human types "qqq" in the box over the blocks
    Then the column says that no block and no option has "qqq"

  Scenario: a folded block is folded again after the search
    Given the filter column with the Status block folded
    When the human types "parked" in the box over the blocks and then clears it
    Then the Status block is folded

  Scenario: Escape clears the box over the blocks, then leaves it
    Given a text in the box over the blocks
    When the human presses Escape
    Then the box over the blocks is empty and has the focus
    When the human presses Escape
    And the human presses the key for the left column
    Then the left column is hidden and the list is wider

  Scenario: another view empties the box over the blocks
    Given a text in the box over the blocks
    When the human opens the view "Needs you"
    Then the box over the blocks is empty

  Scenario: the down arrow walks from the box over the blocks into the first block
    Given the box over the blocks has the focus
    When the human presses the down arrow twice
    Then the focus is on the name of the first block, then on its box or its first option

  Scenario: the up arrow walks back
    Given the focus is on the first option of the Status block
    When the human presses the up arrow
    Then the focus is on the box of the Status block

  Scenario: the walk skips what a text hides
    Given the text "review" in the box of the Status block
    When the human walks the options of the Status block with the down arrow
    Then the focus lands only on options whose name holds "review"

  Scenario: the walk skips the blocks that the box over the blocks hides
    Given the filter column of a project
    When the human types "parked" in the box over the blocks
    And the human walks down to the end of the column
    Then the walk went over the Status block, its option "parked" and its line of the rest

  Scenario: a folded block gives the walk only its name
    Given the filter column with the Status block folded
    And the focus is on the name of the Status block
    When the human presses the down arrow
    Then the focus is on the name of the next block

  Scenario: the keys of a name and of an option still work after the walk
    Given the focus is on the first option of the Status block
    When the human presses Space
    Then the first option of the Status block is unticked and has the focus
    When the human presses the up arrow twice
    And the human presses Enter
    Then the Status block is folded

  Scenario: the line of how many more leaves the focus in the block
    Given the filter column of a project
    When the human types "parked" in the box over the blocks
    And the human walks down to the end of the column
    And the human presses Enter
    Then the focus goes to the name of the Status block

  Scenario: the column scrolls to the focused line
    Given the filter column in a low window
    When the human walks down to the end of the column
    Then every line that the walk reached was in view

  Scenario: Escape on a name or an option gives the keys back to the list
    Given a selected row, and the focus on the first option of the Status block
    When the human presses Escape
    Then no element of the column has the focus
    And the row is still selected

  Scenario: the arrows of the list still work
    Given the new page with the focus on the list of tasks
    When the human presses the down arrow
    Then the arrow is left to the browser, and the same row stays selected

  Scenario: unticking an option that a text hides keeps the focus in the column
    Given the Status block filtered to only "new"
    And the text "review" in the box of the Status block of that column
    And the focus is on "new" under "also ticked"
    When the human presses Space
    Then nothing shows under "also ticked"
    And the focus goes to the name of the block after the Status block

  Scenario: the button "all" of a block leaves the focus on its name
    Given the Status block filtered to only "new"
    And the focus is on the button "all" of the Status block
    When the human presses Enter
    Then the focus goes to the name of the Status block

  Scenario: Escape on a line also closes an open list of hidden roles
    Given a project with nine roles
    And the filter column of a project
    When the human presses the item "+5 roles" of the roles
    And the human presses the key of the box over the blocks
    And the human presses the down arrow
    And the human presses Escape
    Then the list of hidden roles shows 0 roles
    And no element of the column has the focus

  Scenario: "only" is offered on the value under the pointer and on no other
    Given tasks "First" in new and "Third" in development
    And the new dashboard is open
    Then no value of the Status block offers "only"
    When the human puts the pointer on "new" in the Status block
    Then "new" in the Status block offers "only"
    And "in-development" in the Status block does not offer "only"

  Scenario: "only" chosen while a text hides the other values unticks all of them
    Given the filter column with the Status block open
    When the human types "new" in the box of the Status block
    And the human chooses "only" on "new" in the Status block
    And the human clears the box of the Status block with its cross
    Then only "new" is ticked in the Status block

  Scenario: the stage "done" holds the done tasks of the profile
    Given a task "Finished" in done
    And a task "Parked" in parked
    And the new dashboard is open
    When the human chooses "only" on "done" in the Stage block
    Then the list shows "Finished" and not "Parked"

  Scenario: the list shows the done tasks until the human unticks "done"
    Given a task "Open" in new
    And a task "Finished" in done
    And the new dashboard is open
    Then the list shows the rows of "Open" and "Finished"
    When the human unticks "done" in the Stage block
    Then the list shows "Open" and not "Finished"
    When the human chooses "all" in the Stage block
    Then the list shows the rows of "Open" and "Finished"

  Scenario: type and workflow filter alike
    Given a task "Bug" of type bug
    And a task "Ops" of type ops
    And the new dashboard is open
    When the human opens the Type block
    And the human chooses "only" on "bug" in the Type block
    Then the list shows "Bug" and not "Ops"
    When the human chooses "all" in the Type block
    And the human opens the Workflow block
    And the human chooses "only" on "operations" in the Workflow block
    Then the list shows "Ops" and not "Bug"

  Scenario: the Needs you block follows the board
    Given a task "Shape me" in draft
    And a task "Fresh" in new
    And the new dashboard is open
    Then the Needs you block lists "review" with the count 1 and "nothing" with the count 1
    When the human moves "Shape me" to new
    Then the Needs you block lists "review" with the count 0 and "nothing" with the count 2

  Scenario: the Needs you block counts the tasks that the other filters keep
    Given a task "Shape me" in draft
    And a task "Parked" in parked
    And the new dashboard is open
    Then the Needs you block lists "review" with the count 2 and "nothing" with the count 0
    When the human unticks "parked" in the Status block
    Then the Needs you block lists "review" with the count 1 and "nothing" with the count 0
    And the list shows "Shape me" and not "Parked"

  Scenario: properties combine as an AND
    Given a task "Draft bug" of type bug in draft
    And a task "Draft feature" of type feature in draft
    And a task "New bug" of type bug in new
    And a task "New feature" of type feature in new
    And the new dashboard is open
    When the human opens the Type block
    And the human keeps only the type "bug" and only the status "new"
    Then the list shows only "New bug"

  Scenario: a block with every value unticked keeps no task
    Given tasks "First" in new and "Third" in development
    And the new dashboard is open
    When the human unticks every value of the Status block
    Then the list shows 0 rows

  Scenario: the column lists its blocks in a fixed order around the labels
    Given a task "First" in new with an initiative and the label team
    When the human opens the new dashboard
    Then the blocks of the column are "Needs you, Stage, Status, Owner, Sessions, Waits for, Initiative, team, Type, Workflow, Priority"

  Scenario: the Priority block lists each priority with its count
    Given a task "First" with priority 1 and a task "Late" with priority 5
    And a task "Loose" with no priority
    When the human opens the new dashboard
    Then the Priority block lists "1" with the count 1, "5" with the count 1 and "—" with the count 1
    And every value of the Priority block is ticked

  Scenario: unticking a priority hides its tasks
    Given a task "First" with priority 1 and a task "Late" with priority 5
    And the new dashboard is open
    When the human unticks "5" in the Priority block
    Then the list shows "First" and not "Late"

  Scenario: the priority filter is there after a reload
    Given a task "First" with priority 1 and a task "Late" with priority 5
    And the new dashboard is open with "5" unticked in the Priority block
    When the human reloads the page
    Then "5" is unticked in the Priority block
    And the list shows "First" and not "Late"

  Scenario: "only" and "all" of the Priority block work in a narrow window
    Given a task "First" with priority 1 and a task "Late" with priority 5
    And the new dashboard is open in a window 430 pixels wide
    When the human chooses "only" on "1" in the Priority block
    Then the list shows "First" and not "Late"
    When the human chooses "all" in the Priority block
    Then the list shows 2 rows
    And every value of the Priority block is ticked

  Scenario: a view stores the priority filter
    Given a task "First" with priority 1 and a task "Late" with priority 5
    And the new dashboard is open with "5" unticked in the Priority block
    When the human saves the state as a new view "Mine"
    And the human opens the view "All tasks"
    Then the list shows 2 rows
    When the human opens the view "Mine"
    Then "5" is unticked in the Priority block
    And the list shows "First" and not "Late"
