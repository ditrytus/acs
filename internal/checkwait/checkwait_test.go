package checkwait

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRead(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]time.Duration{
		"42":     42 * time.Second,
		"42.5\n": 42500 * time.Millisecond,
		"":       0,
		"soon":   0,
		"NaN":    0,
		"inf":    0,
		"-inf":   0,
		"1e400":  0,
		"-1":     0,
		"7201":   Max + time.Second,
		"1e10":   Max + time.Second,
	} {
		path := filepath.Join(t.TempDir(), "wait")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := Read(path); got != want {
			t.Errorf("Read(%q) = %v, want %v", text, got, want)
		}
	}
	if got := Read(filepath.Join(t.TempDir(), "none")); got != 0 {
		t.Errorf("Read of no file = %v, want 0", got)
	}
}

func TestReadGivesWhatWriteWrote(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "wait")
	if err := Write(path, 90*time.Second); err != nil {
		t.Fatal(err)
	}
	if got := Read(path); got != 90*time.Second {
		t.Errorf("Read = %v, want 1m30s", got)
	}
}
