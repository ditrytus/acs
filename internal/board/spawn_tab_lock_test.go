package board

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// An overlapBackend counts the starts that run at the same time.
type overlapBackend struct {
	NoneBackend
	running, most atomic.Int32
}

func (b *overlapBackend) Start(context.Context, SpawnPlan) (StartResult, error) {
	b.most.Store(max(b.most.Load(), b.running.Add(1)))
	time.Sleep(50 * time.Millisecond)
	b.running.Add(-1)
	return StartResult{Ref: "none:1"}, nil
}

func TestLaunchStartsOneTabOfAWorkspaceAtATime(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	b := &overlapBackend{}
	var wg sync.WaitGroup
	for _, agent := range []string{"coordinator", "architect"} {
		wg.Go(func() {
			if _, err := p.launch(context.Background(), human, b, "", SpawnPlan{Agent: agent}, SpawnResult{}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := b.most.Load(); got != 1 {
		t.Errorf("starts at the same time = %d, want 1", got)
	}
}
