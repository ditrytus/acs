package board

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ditrytus/acs/internal/profile"
)

// SortTaskViewsForList sorts views the way acs list's table format shows
// them: grouped by status category in board order (active, todo, frozen,
// done), and within one category by priority, then by ID. It sorts in
// place, after `--where` has already filtered views.
func SortTaskViewsForList(views []TaskView) {
	rank := func(v TaskView) int { return slices.Index(profile.Categories, v.Category) }
	slices.SortStableFunc(views, func(x, y TaskView) int {
		if c := rank(x) - rank(y); c != 0 {
			return c
		}
		if c := comparePriorityValues(x.Priority, y.Priority); c != 0 {
			return c
		}
		return compareIDs(x.ID, y.ID)
	})
}

// PriorityLabel returns the text that acs list, acs show and the board
// print for a task's priority: the number, or "none" if p is nil.
func PriorityLabel(p *int) string {
	if p == nil {
		return "none"
	}
	return strconv.Itoa(*p)
}

// comparePriority orders two tasks by priority, a number where 1 is first:
// a task with no priority sorts last. Tasks with the same priority, or with
// none, sort by ID.
func comparePriority(x, y *Task) int {
	if c := comparePriorityValues(x.Priority, y.Priority); c != 0 {
		return c
	}
	return compareIDs(x.ID, y.ID)
}

// comparePriorityValues orders two priorities, a number where 1 is first: a
// nil priority sorts last.
func comparePriorityValues(x, y *int) int {
	switch {
	case x == nil && y == nil:
		return 0
	case x == nil:
		return 1
	case y == nil:
		return -1
	default:
		return *x - *y
	}
}

// compareIDs orders two task IDs by their number, so that T-9 sorts before
// T-10. An ID that does not end in a number compares as plain text.
func compareIDs(a, b string) int {
	aPrefix, aNum, aOK := splitTrailingNumber(a)
	bPrefix, bNum, bOK := splitTrailingNumber(b)
	if aOK && bOK && aPrefix == bPrefix {
		return aNum - bNum
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// splitTrailingNumber splits id at its last hyphen, and reports the number
// after it. ok is false if id has no hyphen, or does not end in a number.
func splitTrailingNumber(id string) (prefix string, num int, ok bool) {
	i := strings.LastIndexByte(id, '-')
	if i < 0 {
		return "", 0, false
	}
	n, err := strconv.Atoi(id[i+1:])
	if err != nil {
		return "", 0, false
	}
	return id[:i], n, true
}
