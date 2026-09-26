package board

import (
	"context"
	"fmt"
	"sync/atomic"
)

// NoneBackendName is the value [backendEnvVar] (ACS_BACKEND) chooses
// [NoneBackend] with, and the string [NoneBackend.Name] returns.
const NoneBackendName = "none"

// noneRefCounter numbers the references [NoneBackend.Start] hands out, so
// that more than one trial spawn in the same process still gets a distinct
// one. It does not need to survive past the process: [NoneBackend] never
// really starts anything for a later process to find by it.
var noneRefCounter atomic.Int64

// A NoneBackend starts nothing: ACS_BACKEND=none selects it, so that a
// developer's trial of a profile with agent.spawn, or a test that forgot to
// set a fake [Backend], never opens a real window, whatever the machine's
// own choice between cmux and a plain terminal would otherwise have been.
// Find always reports no match, and Close always reports [CloseGone]:
// there is never a real session to locate or to close. Start still returns
// a fresh reference, so that [Project.Spawn] and agent.spawn still write
// their usual session.spawned event — a trial of the spawn logic itself
// (the lock, the log fold, the recorded event) stays meaningful even though
// nothing real starts. The zero value is usable.
type NoneBackend struct{}

// NewNoneBackend returns a [NoneBackend].
func NewNoneBackend() NoneBackend { return NoneBackend{} }

// Name returns [NoneBackendName].
func (NoneBackend) Name() string { return NoneBackendName }

// Find always reports no match: [NoneBackend] never starts a session for a
// later Find to locate.
func (NoneBackend) Find(context.Context, string) (string, bool, error) {
	return "", false, nil
}

// Start starts nothing, and returns a fresh reference, "none:<n>".
func (NoneBackend) Start(context.Context, SpawnPlan) (StartResult, error) {
	return StartResult{Ref: fmt.Sprintf("none:%d", noneRefCounter.Add(1))}, nil
}

// CallerRef always reports that it cannot tell: [NoneBackend] never really
// runs inside any place of its own.
func (NoneBackend) CallerRef() (string, bool) {
	return "", false
}

// Confirm always reports true: [NoneBackend.Start] never really starts
// anything for a caller to fail to confirm.
func (NoneBackend) Confirm(context.Context, string) (bool, error) {
	return true, nil
}

// Close always reports [CloseGone]: there is never a real session behind
// ref to close. The title is unused, for the same reason.
func (NoneBackend) Close(context.Context, string, string) (string, error) {
	return CloseGone, nil
}
