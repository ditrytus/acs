package board

import "github.com/ditrytus/acs/internal/eventlog"

// A read of the log parses the data of each event one time, into the type that
// is here. An event type with no line here is parsed again by each reader.
func init() {
	eventlog.RegisterData[ProjectCreated](TypeProjectCreated)
	eventlog.RegisterData[ProjectAdopted](TypeProjectAdopted)
	eventlog.RegisterData[StateDiffered](TypeProjectStateDiffered)
	eventlog.RegisterData[TaskCreated](TypeTaskCreated)
	eventlog.RegisterData[TaskMoved](TypeTaskMoved)
	eventlog.RegisterData[TaskNoted](TypeTaskNoted)
	eventlog.RegisterData[TaskAsked](TypeTaskAsked)
	eventlog.RegisterData[TaskAnswered](TypeTaskAnswered)
	eventlog.RegisterData[TaskReturnDeferred](TypeTaskReturnDeferred)
	eventlog.RegisterData[TaskEdited](TypeTaskEdited)
	eventlog.RegisterData[ItemOpened](TypeItemOpened)
	eventlog.RegisterData[ItemClosed](TypeItemClosed)
	eventlog.RegisterData[ItemDelivered](TypeItemDelivered)
	eventlog.RegisterData[TaskAssumed](TypeTaskAssumed)
	eventlog.RegisterData[TaskAssumptionAcked](TypeTaskAssumptionAcked)
	eventlog.RegisterData[TaskAssumptionRejected](TypeTaskAssumptionRejected)
	eventlog.RegisterData[TaskAssumptionWithdrawn](TypeTaskAssumptionWithdrawn)
	eventlog.RegisterData[ApprovalGiven](TypeApprovalGiven)
	eventlog.RegisterData[CheckRan](TypeCheckRan)
	eventlog.RegisterData[ActionRan](TypeActionRan)
	eventlog.RegisterData[TaskLinked](TypeTaskLinked)
	eventlog.RegisterData[TaskLabeled](TypeTaskLabeled)
	eventlog.RegisterData[SessionStarted](TypeSessionStarted)
	eventlog.RegisterData[SessionTurnStarted](TypeSessionTurnStarted)
	eventlog.RegisterData[SessionPromptQueued](TypeSessionPromptQueued)
	eventlog.RegisterData[SessionStopped](TypeSessionStopped)
	eventlog.RegisterData[SessionEnded](TypeSessionEnded)
	eventlog.RegisterData[SessionWaiting](TypeSessionWaiting)
	eventlog.RegisterData[SessionSpawned](TypeSessionSpawned)
	eventlog.RegisterData[SessionClosed](TypeSessionClosed)
	eventlog.RegisterData[SessionUnwatched](TypeSessionUnwatched)
	eventlog.RegisterData[SessionPromptAcked](TypeSessionPromptAcked)
	eventlog.RegisterData[SessionCommandRefused](TypeSessionCommandRefused)
}
