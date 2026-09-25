package board

import (
	"context"
	"errors"
)

// errRealSpawnBackendInTest is what [guardBackend] gives for every
// operation.
var errRealSpawnBackendInTest = errors.New("a test reached the real spawn backend; set a fake backend or ACS_BACKEND=none")

// A guardBackend refuses every operation with [errRealSpawnBackendInTest].
// [DefaultBackend] returns it inside a test binary ([testing.Testing]) when
// [backendEnvVar] (ACS_BACKEND) is unset: a test that reaches it forgot to
// set a fake [Backend] ([Project.spawnBackend]) or ACS_BACKEND=none, and
// would otherwise open a real window instead of failing with a message that
// says so. The zero value is usable.
type guardBackend struct{}

// Name returns "guard".
func (guardBackend) Name() string { return "guard" }

// Find always fails with [errRealSpawnBackendInTest].
func (guardBackend) Find(context.Context, string) (string, bool, error) {
	return "", false, errRealSpawnBackendInTest
}

// Start always fails with [errRealSpawnBackendInTest].
func (guardBackend) Start(context.Context, SpawnPlan) (StartResult, error) {
	return StartResult{}, errRealSpawnBackendInTest
}

// Confirm always fails with [errRealSpawnBackendInTest].
func (guardBackend) Confirm(context.Context, string) (bool, error) {
	return false, errRealSpawnBackendInTest
}

// Close always fails with [errRealSpawnBackendInTest].
func (guardBackend) Close(context.Context, string, string) (string, error) {
	return "", errRealSpawnBackendInTest
}

// CallerRef always reports that it cannot tell: unlike the other methods,
// this is not itself a real backend call to guard against, since it never
// starts, finds or closes anything — a caller that reached only this one
// gets a harmless "no anchor" answer, and the guard still catches it the
// moment it calls Start.
func (guardBackend) CallerRef() (string, bool) {
	return "", false
}
