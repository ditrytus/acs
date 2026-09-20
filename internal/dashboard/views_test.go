package dashboard

import "testing"

// TestTaskColumnDrawsAnInterruptedTaskWhereItReturns checks where the
// picture draws a task's chip (taskListItem.Column): its own status,
// unless it waits in an interrupt, when it is the status it returns to
// instead — the rule ACS-73 gives for "a frozen status with an interrupt
// kind is not a box: its tasks are drawn in the status they return to".
func TestTaskColumnDrawsAnInterruptedTaskWhereItReturns(t *testing.T) {
	cases := []struct {
		name, status, returnTo, want string
	}{
		{"not interrupted", "review", "", "review"},
		{"waits in a decision interrupt", "awaiting-decision", "review", "review"},
		{"waits in a task interrupt", "awaiting-task", "in-progress", "in-progress"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := taskColumn(c.status, c.returnTo); got != c.want {
				t.Errorf("taskColumn(%q, %q) = %q, want %q", c.status, c.returnTo, got, c.want)
			}
		})
	}
}
