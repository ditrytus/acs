package board

import (
	"encoding/json"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/ditrytus/acs/internal/profile"
)

// outsideFacts are the facts of a [TaskView] that can change with no event of
// its task: what other tasks, the session files, the prompt files, the
// processes and the clock decide.
type outsideFacts struct {
	Blocks          []string
	WaitsFor        []string
	StackedBy       []string
	AwaitedBy       []string
	StackedOnBranch string
	StackedOnStatus string
	Stale           *TaskStale
	Sessions        []SessionView
}

func (f outsideFacts) text() string {
	data, err := json.Marshal(f)
	if err != nil {
		return err.Error()
	}
	return string(data)
}

// OutsideFacts returns, as one text to compare, the facts of v that can
// change while its task gets no event. For one project profile, compare two
// views of a task. If the last event and this text are equal, the views are
// equal, except for the Transitions of an actor.
func (v TaskView) OutsideFacts() string {
	return outsideFacts{
		Blocks: v.Blocks, WaitsFor: v.WaitsFor, StackedBy: v.StackedBy, AwaitedBy: v.AwaitedBy,
		StackedOnBranch: v.StackedOnBranch, StackedOnStatus: v.StackedOnStatus,
		Stale: v.Stale, Sessions: v.Sessions,
	}.text()
}

// A FactsReader gives [TaskView.OutsideFacts] of each task of a state for much
// less work than the views cost: it keeps what the events of a task say about
// its sessions until the task gets a new event. The zero value is ready to
// use, and it is safe for concurrent use.
//
// Read composes each prompt again at most once in [promptRecheck], so a
// change to a prose file reaches it that much later.
type FactsReader struct {
	// Mark, when set, adds to the sessions of a task what the caller adds to
	// the sessions of a view, so that the facts hold it too.
	Mark func([]SessionView)

	mu       sync.Mutex
	sessions map[string]cachedSessions

	project    *Project
	prompts    promptCache
	composedAt time.Time
}

// promptRecheck is how long a [FactsReader] keeps a composed prompt. A
// composition reads the prose files, and costs more than the rest of a read.
const promptRecheck = 10 * time.Second

type cachedSessions struct {
	count, last int
	views       []SessionView
}

// Read returns [TaskView.OutsideFacts] of each task of s, by task ID.
func (r *FactsReader) Read(p *Project, s *State) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := p.Log.Now()
	if r.project != p {
		r.project, r.sessions, r.composedAt = p, map[string]cachedSessions{}, time.Time{}
	}
	if now.Sub(r.composedAt) >= promptRecheck {
		r.prompts.clear()
		r.composedAt = now
	}
	blocks, stackedBy, awaitedBy := map[string][]string{}, map[string][]string{}, map[string][]string{}
	for _, id := range s.Order {
		t := s.Tasks[id]
		addOnce(blocks, t.BlockedBy, id)
		addOnce(awaitedBy, t.After, id)
		stackedBy[t.StackedOn] = append(stackedBy[t.StackedOn], id)
	}
	records := p.sessionRecordNames()
	out := make(map[string]string, len(s.Order))
	for _, id := range s.Order {
		t := s.Tasks[id]
		sessions, err := r.sessionViews(p, t, records)
		if err != nil {
			return nil, err
		}
		f := outsideFacts{
			Blocks: blocks[id], WaitsFor: p.openBlockers(s, t), StackedBy: stackedBy[id], AwaitedBy: awaitedBy[id],
			Sessions: sessions,
		}
		if base, ok := s.Tasks[t.StackedOn]; ok {
			f.StackedOnBranch, f.StackedOnStatus = base.Branch, base.Status
		}
		sv, stale, err := p.staleView(t, now)
		if err != nil {
			return nil, err
		}
		if stale {
			f.Stale = &TaskStale{Since: sv.Since, Session: sv.Session}
		}
		out[id] = f.text()
	}
	return out, nil
}

// addOnce appends id to the list of each of keys that does not end with it.
func addOnce(lists map[string][]string, keys []string, id string) {
	for _, key := range keys {
		if !slices.Contains(lists[key], id) {
			lists[key] = append(lists[key], id)
		}
	}
}

// sessionViews is [Project.SessionViews] of t with CanFocus set, from the
// cache when t has no new event. It opens a session file only for a session
// whose ID is in records, since most sessions of a long board have none.
func (r *FactsReader) sessionViews(p *Project, t *Task, records map[string]bool) ([]SessionView, error) {
	events, err := t.Events()
	if err != nil {
		return nil, err
	}
	if len(events) == 0 {
		return nil, nil
	}
	c, last := r.sessions[t.ID], events[len(events)-1].Seq()
	if c.count != len(events) || c.last != last {
		c = cachedSessions{count: len(events), last: last, views: sessionViewsOf(events)}
		r.sessions[t.ID] = c
	}
	views := slices.Clone(c.views)
	for i := range views {
		if records[views[i].SessionID] {
			p.applyHeartbeats(views[i : i+1])
		}
	}
	p.fillPromptStatesWith(views, t, r.composed)
	for i := range views {
		views[i].CanFocus = p.CanFocus(views[i].Backend)
	}
	if r.Mark != nil {
		r.Mark(views)
	}
	return views, nil
}

// composed is [Project.composed] of the reader's project, kept for
// [promptRecheck].
func (r *FactsReader) composed(role string, refs []profile.StatusRef, t *Task) (composedPrompt, error) {
	key := promptCacheKey(role, refs)
	if c, ok := r.prompts.get(key, taskFacts{r.project, t}); ok {
		return c, nil
	}
	c, err := r.project.composed(role, refs, t)
	if err == nil {
		r.prompts.put(key, c)
	}
	return c, err
}

// sessionRecordNames returns the sessions that have a [SessionRecord] file.
func (p *Project) sessionRecordNames() map[string]bool {
	entries, _ := os.ReadDir(SessionRecordsDir(p.Root))
	names := make(map[string]bool, len(entries))
	for _, e := range entries {
		if session, ok := SessionIDFromRecordName(e.Name()); ok {
			names[session] = true
		}
	}
	return names
}
