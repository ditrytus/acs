package dashboard

import (
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// epochHeader names the epoch of the [changeLog] that answered a read of the
// task list.
const epochHeader = "X-Acs-Epoch"

// A sinceQuery is the question for the tasks that changed since an earlier
// answer: its sequence and, when the client kept it, its epoch.
type sinceQuery struct {
	since int
	epoch string
}

// querySince returns the [sinceQuery] of q, or nil when q asks for the whole
// list. A sequence that is not a number gives one that no server can serve.
func querySince(q url.Values) *sinceQuery {
	if !q.Has("since") {
		return nil
	}
	since, err := strconv.Atoi(q.Get("since"))
	if err != nil {
		since = -1
	}
	return &sinceQuery{since: since, epoch: q.Get("epoch")}
}

// A changeLog keeps, from each answer of the task list, the facts that change
// with no event ([board.TaskView.OutsideFacts]). A later read uses them to
// name the tasks that changed. An epoch starts with the first answer from a
// project. A restart of the server or a new load of the project starts the
// next epoch, which cannot compare with an earlier answer.
//
// The caller holds mu from before it reads the state of an answer until it
// has recorded each view of that answer, so that the log keeps what the last
// answer showed.
type changeLog struct {
	reader board.FactsReader

	mu      sync.Mutex
	project *board.Project
	epoch   string
	// first and latest are the lowest and highest sequences of the answers
	// of this epoch.
	first, latest int
	facts         map[string]string
	// marks is, for each task whose facts changed, the highest sequence that
	// an answer without the change can have.
	marks map[string]int
}

// serves reports whether the log can name what changed since q, for a state
// of p whose last event is seq.
func (c *changeLog) serves(p *board.Project, seq int, q *sinceQuery) bool {
	return q != nil && c.project == p && (q.epoch == "" || q.epoch == c.epoch) &&
		q.since >= c.first && q.since <= seq
}

// observe records the facts that an answer from state st of p shows, and
// returns the epoch of that answer. When the log can serve q, ok is true and
// changed holds, in board order, the tasks that changed since q.
func (c *changeLog) observe(p *board.Project, st *board.State, facts map[string]string, q *sinceQuery) (epoch string, changed []string, ok bool, err error) {
	seq, err := lastSequence(st)
	if err != nil {
		return "", nil, false, err
	}
	ok = c.serves(p, seq, q)
	if c.project != p {
		c.project, c.first, c.latest = p, seq, seq
		c.epoch = strconv.FormatInt(time.Now().UnixNano(), 36)
		c.facts, c.marks = map[string]string{}, map[string]int{}
	}
	c.record(facts)
	c.latest = max(c.latest, seq)
	if !ok {
		return c.epoch, nil, false, nil
	}
	for _, id := range st.Order {
		events, err := st.Tasks[id].Events()
		if err != nil {
			return "", nil, false, err
		}
		mark, marked := c.marks[id]
		if events[len(events)-1].Seq() > q.since || marked && mark >= q.since {
			changed = append(changed, id)
		}
	}
	return c.epoch, changed, true, nil
}

// record keeps facts as what the answers show now, and marks each task whose
// facts differ from the ones the log kept.
func (c *changeLog) record(facts map[string]string) {
	for id, f := range facts {
		if old, seen := c.facts[id]; seen && old != f {
			c.marks[id] = c.latest
		}
		c.facts[id] = f
	}
}

// lastSequence returns the sequence of the last event of st, 0 with none.
func lastSequence(st *board.State) (int, error) {
	events, err := st.Events()
	if err != nil || len(events) == 0 {
		return 0, err
	}
	return events[len(events)-1].Seq(), nil
}
