package board

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

// The errors of [DecodeState]. Each means that the caller must read the whole
// log.
var (
	// ErrSavedCut is the error for a file that is too short to hold a header
	// and a checksum.
	ErrSavedCut = errors.New("the saved state is cut")
	// ErrSavedChecksum is the error for a file whose last 32 bytes are not
	// the SHA-256 of the bytes before them.
	ErrSavedChecksum = errors.New("the saved state does not match its checksum")
	// ErrSavedVersion is the error for a file that another version of acs
	// wrote.
	ErrSavedVersion = errors.New("the saved state is of another version")
	// ErrSavedFormat is the error for a file whose checksum is right but
	// whose content is not a saved state.
	ErrSavedFormat = errors.New("the saved state has a format that is not known")
)

// savedMagic starts each saved state.
var savedMagic = []byte("ACSSTATE\n")

// SavedHeader is the part of a saved state that says which binary wrote it and
// which part of the log it covers.
type SavedHeader struct {
	// Version is the version of the binary that wrote the file.
	Version string
	// Cover is the part of the log that the state is the fold of.
	Cover eventlog.Cover
}

// EncodeState returns the saved form of s: a header, the state with no raw
// events and nothing from the profile, and the SHA-256 of both as the last 32
// bytes. s must be a state of the log that h.Cover covers.
//
// A saved state keeps the workflow name and the spawn statuses that the log
// recorded, not the ones that [Project.settle] gave. [DecodeState] and
// [Project.RestoreState] give the state a profile again.
func EncodeState(s *State, h SavedHeader) ([]byte, error) {
	body, err := mirrorState(s)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.Write(savedMagic)
	enc := gob.NewEncoder(&buf)
	if err := enc.Encode(h); err != nil {
		return nil, fmt.Errorf("encode the header of the saved state: %w", err)
	}
	if err := enc.Encode(body); err != nil {
		return nil, fmt.Errorf("encode the saved state: %w", err)
	}
	sum := sha256.Sum256(buf.Bytes())
	buf.Write(sum[:])
	return buf.Bytes(), nil
}

// DecodeState returns the state that data holds and the header, if data is a
// saved state that a binary of version wrote. The state has no raw events and
// no profile: run [Project.RestoreState] on it. The error wraps
// [ErrSavedCut], [ErrSavedChecksum], [ErrSavedVersion] or [ErrSavedFormat].
func DecodeState(data []byte, version string) (*State, SavedHeader, error) {
	if len(data) < len(savedMagic)+sha256.Size {
		return nil, SavedHeader{}, ErrSavedCut
	}
	split := len(data) - sha256.Size
	if sum := sha256.Sum256(data[:split]); !bytes.Equal(sum[:], data[split:]) {
		return nil, SavedHeader{}, ErrSavedChecksum
	}
	if !bytes.HasPrefix(data, savedMagic) {
		return nil, SavedHeader{}, ErrSavedFormat
	}
	dec := gob.NewDecoder(bytes.NewReader(data[len(savedMagic):split]))
	var h SavedHeader
	if err := dec.Decode(&h); err != nil {
		return nil, SavedHeader{}, fmt.Errorf("%w: %v", ErrSavedFormat, err)
	}
	if h.Version != version {
		return nil, SavedHeader{}, fmt.Errorf("%w: it is %q, this binary is %q", ErrSavedVersion, h.Version, version)
	}
	var body savedState
	if err := dec.Decode(&body); err != nil {
		return nil, SavedHeader{}, fmt.Errorf("%w: %v", ErrSavedFormat, err)
	}
	s, err := body.state()
	if err != nil {
		return nil, SavedHeader{}, fmt.Errorf("%w: %v", ErrSavedFormat, err)
	}
	return s, h, nil
}

// RestoreState returns the state of the log that s and tail make: s is the
// result of [DecodeState], and tail the events that follow what s covers. It
// applies the tail and then gives each task the current workflow and spawn
// statuses of the profile, as a full read does. The result holds only the raw
// events of tail.
func (p *Project) RestoreState(s *State, tail []eventlog.Event) (*State, error) {
	n, err := p.advance(s, tail)
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, id := range n.Order {
		if err := p.settle(n.Tasks[id]); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("the log does not agree with the profile: %w", errors.Join(errs...))
	}
	return n, nil
}

// savedState mirrors [State] with exported fields, for gob.
type savedState struct {
	Tasks []savedTask
	Hooks savedHooks
}

// savedTask mirrors [Task] but for its raw events. Workflow is the name that
// the log records.
type savedTask struct {
	SpawnSeqs []int

	ID, Title, Type, Workflow, Status string
	BlockedBy, After                  []string
	StackedOn, Body                   string
	HasPriority                       bool
	Priority                          int
	Created, Since                    time.Time
	SinceSeq                          int
	StayStatus                        string
	StayCount                         int
	LastNote, ReturnTo, WaitingOn     string

	HasDeferred bool
	Deferred    DeferredReturn

	PriorityTouched bool

	WaitingSince                                               time.Time
	WaitingAgent, WaitingMessage, WaitingWords, WaitingSession string

	Workdir, Branch, BranchFrom string
	Links, Labels               map[string]string
	Approvals                   []savedApproval
	Sessions                    []savedSession
	Assumptions                 []Assumption
	Hooks                       savedHooks
}

type savedApproval struct {
	Kind         string
	Given, Stale eventlog.Event
	Staled       bool
}

// savedSession mirrors [Session]. Its SpawnStatus is empty: RecordedSpawnStatus
// is the one that the log holds.
type savedSession struct {
	Session             Session
	RecordedSpawnStatus string
	ActionAt            time.Time
}

type savedHooks struct {
	Sessions []savedHookSession
	Tails    []savedTail
}

type savedHookSession struct {
	Agent, ID       string
	FirstSeen       time.Time
	HasStarted      bool
	Started         time.Time
	State           string
	StateSince      time.Time
	Message         string
	Waits           string
	Background      SessionBackground
	Origin          harness.TurnOrigin
	AfterStop       bool
	QueuedAfterStop bool
	PID             int
	PIDStarted      time.Time
	Process         SessionProcess
	Turned          bool
	InTurn          bool
}

type savedTail struct {
	Agent, ID    string
	OpenTurn     string
	WaitingSince time.Time
}

// mirrorState returns the saved form of s.
func mirrorState(s *State) (savedState, error) {
	if len(s.Order) != len(s.Tasks) {
		return savedState{}, fmt.Errorf("the state has %d tasks and an order of %d", len(s.Tasks), len(s.Order))
	}
	out := savedState{Tasks: make([]savedTask, 0, len(s.Order)), Hooks: mirrorHooks(&s.projectHooks)}
	for _, id := range s.Order {
		t := s.Tasks[id]
		if t == nil {
			return savedState{}, fmt.Errorf("the order names task %s, which the state does not hold", id)
		}
		out.Tasks = append(out.Tasks, mirrorTask(t))
	}
	return out, nil
}

func mirrorTask(t *Task) savedTask {
	m := savedTask{
		SpawnSeqs: t.spawnSeqs,
		ID:        t.ID, Title: t.Title, Type: t.Type, Workflow: t.recordedWorkflow, Status: t.Status,
		BlockedBy: t.BlockedBy, After: t.After, StackedOn: t.StackedOn, Body: t.Body,
		Created: t.Created, Since: t.Since, SinceSeq: t.SinceSeq,
		StayStatus: t.StayStatus, StayCount: t.StayCount,
		LastNote: t.LastNote, ReturnTo: t.ReturnTo, WaitingOn: t.WaitingOn,
		PriorityTouched: t.priorityTouched,
		WaitingSince:    t.WaitingSince, WaitingAgent: t.WaitingAgent, WaitingMessage: t.WaitingMessage,
		WaitingWords: t.WaitingWords, WaitingSession: t.WaitingSession,
		Workdir: t.Workdir, Branch: t.Branch, BranchFrom: t.BranchFrom,
		Links: t.Links, Labels: t.Labels,
		Hooks: mirrorHooks(&t.hooks),
	}
	if t.Priority != nil {
		m.HasPriority, m.Priority = true, *t.Priority
	}
	if t.Deferred != nil {
		m.HasDeferred, m.Deferred = true, *t.Deferred
	}
	for _, kind := range slices.Sorted(maps.Keys(t.Approvals)) {
		a := t.Approvals[kind]
		m.Approvals = append(m.Approvals, savedApproval{Kind: kind, Given: a.Given, Stale: a.Stale, Staled: a.Staled})
	}
	for _, s := range t.Sessions {
		recorded, at := s.recordedSpawnStatus, s.actionAt
		s.SpawnStatus = ""
		m.Sessions = append(m.Sessions, savedSession{Session: s, RecordedSpawnStatus: recorded, ActionAt: at})
	}
	for _, a := range t.Assumptions {
		m.Assumptions = append(m.Assumptions, *a)
	}
	return m
}

func mirrorHooks(f *hookFold) savedHooks {
	var out savedHooks
	for _, k := range f.order {
		hs := f.byKey[k]
		m := savedHookSession{
			Agent: hs.agent, ID: hs.id, FirstSeen: hs.firstSeen,
			State: hs.state, StateSince: hs.stateSince, Message: hs.message, Waits: hs.waits,
			Background: hs.background, Origin: hs.origin,
			AfterStop: hs.afterStop, QueuedAfterStop: hs.queuedAfterStop,
			PID: hs.pid, PIDStarted: hs.pidStarted, Process: hs.process,
			Turned: hs.turned, InTurn: hs.inTurn,
		}
		if hs.started != nil {
			m.HasStarted, m.Started = true, *hs.started
		}
		out.Sessions = append(out.Sessions, m)
	}
	keys := slices.SortedFunc(maps.Keys(f.tails), func(a, b hookKey) int {
		if c := cmpString(a.agent, b.agent); c != 0 {
			return c
		}
		return cmpString(a.id, b.id)
	})
	for _, k := range keys {
		tail := f.tails[k]
		out.Tails = append(out.Tails, savedTail{Agent: k.agent, ID: k.id, OpenTurn: tail.openTurn, WaitingSince: tail.waitingSince})
	}
	return out
}

func cmpString(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// state returns the [State] that m mirrors, with no profile applied.
func (m savedState) state() (*State, error) {
	s := &State{Tasks: make(map[string]*Task, len(m.Tasks)), Order: make([]string, 0, len(m.Tasks)), projectHooks: m.Hooks.fold()}
	for _, mt := range m.Tasks {
		if _, dup := s.Tasks[mt.ID]; dup {
			return nil, fmt.Errorf("task %s is twice in the state", mt.ID)
		}
		s.Tasks[mt.ID] = mt.task()
		s.Order = append(s.Order, mt.ID)
	}
	return s, nil
}

func (m savedTask) task() *Task {
	t := &Task{
		spawnSeqs: m.SpawnSeqs,
		ID:        m.ID, Title: m.Title, Type: m.Type, Workflow: m.Workflow, Status: m.Status,
		BlockedBy: m.BlockedBy, After: m.After, StackedOn: m.StackedOn, Body: m.Body,
		Created: m.Created, Since: m.Since, SinceSeq: m.SinceSeq,
		StayStatus: m.StayStatus, StayCount: m.StayCount,
		LastNote: m.LastNote, ReturnTo: m.ReturnTo, WaitingOn: m.WaitingOn,
		priorityTouched:  m.PriorityTouched,
		recordedWorkflow: m.Workflow,
		WaitingSince:     m.WaitingSince, WaitingAgent: m.WaitingAgent, WaitingMessage: m.WaitingMessage,
		WaitingWords: m.WaitingWords, WaitingSession: m.WaitingSession,
		Workdir: m.Workdir, Branch: m.Branch, BranchFrom: m.BranchFrom,
		Links: nonNil(m.Links), Labels: nonNil(m.Labels),
		Approvals: make(map[string]*taskApproval, len(m.Approvals)),
		hooks:     m.Hooks.fold(),
	}
	if m.HasPriority {
		p := m.Priority
		t.Priority = &p
	}
	if m.HasDeferred {
		d := m.Deferred
		t.Deferred = &d
	}
	for _, a := range m.Approvals {
		t.Approvals[a.Kind] = &taskApproval{Given: a.Given, Stale: a.Stale, Staled: a.Staled}
	}
	for _, ms := range m.Sessions {
		s := ms.Session
		s.SpawnStatus, s.recordedSpawnStatus, s.actionAt = ms.RecordedSpawnStatus, ms.RecordedSpawnStatus, ms.ActionAt
		t.Sessions = append(t.Sessions, s)
	}
	for _, a := range m.Assumptions {
		t.Assumptions = append(t.Assumptions, &a)
	}
	return t
}

func nonNil(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

func (m savedHooks) fold() hookFold {
	var f hookFold
	for _, ms := range m.Sessions {
		hs := &hookSession{
			agent: ms.Agent, id: ms.ID, firstSeen: ms.FirstSeen,
			state: ms.State, stateSince: ms.StateSince, message: ms.Message, waits: ms.Waits,
			background: ms.Background, origin: ms.Origin,
			afterStop: ms.AfterStop, queuedAfterStop: ms.QueuedAfterStop,
			pid: ms.PID, pidStarted: ms.PIDStarted, process: ms.Process,
			turned: ms.Turned, inTurn: ms.InTurn,
		}
		if ms.HasStarted {
			started := ms.Started
			hs.started = &started
		}
		if f.byKey == nil {
			f.byKey = map[hookKey]*hookSession{}
		}
		k := hookKey{ms.Agent, ms.ID}
		f.byKey[k] = hs
		f.order = append(f.order, k)
	}
	for _, mt := range m.Tails {
		if f.tails == nil {
			f.tails = map[hookKey]sessionTail{}
		}
		f.tails[hookKey{mt.Agent, mt.ID}] = sessionTail{openTurn: mt.OpenTurn, waitingSince: mt.WaitingSince}
	}
	return f
}
