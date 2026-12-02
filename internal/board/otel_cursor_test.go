package board

import "testing"

func TestOtelCursorRoundTrips(t *testing.T) {
	t.Parallel()
	p := upProject(t)

	if got, err := p.ReadOtelCursor(); err != nil || got != 0 {
		t.Fatalf("a new project: cursor = %d, %v; want 0", got, err)
	}
	if err := p.WriteOtelCursor(42); err != nil {
		t.Fatal(err)
	}
	if got, err := p.ReadOtelCursor(); err != nil || got != 42 {
		t.Fatalf("after a write: cursor = %d, %v; want 42", got, err)
	}
	if err := p.ClearOtelCursor(); err != nil {
		t.Fatal(err)
	}
	if got, _ := p.ReadOtelCursor(); got != 0 {
		t.Errorf("after a clear: cursor = %d, want 0", got)
	}
	if err := p.ClearOtelCursor(); err != nil {
		t.Errorf("clearing a cursor that is gone: %v", err)
	}
}
