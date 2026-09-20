package dashboard

import "testing"

func TestDefaultPortIsStable(t *testing.T) {
	for _, name := range []string{"acs", "demo", "a-long-project-name"} {
		first := DefaultPort(name)
		second := DefaultPort(name)
		if first != second {
			t.Errorf("DefaultPort(%q) = %d, then %d: not stable", name, first, second)
		}
	}
}

// TestDefaultPortDependsOnTheName checks that DefaultPort is actually
// derived from its argument, not a constant: among a handful of distinct
// project names, at least two must land on different ports.
func TestDefaultPortDependsOnTheName(t *testing.T) {
	names := []string{"acs", "demo", "a-long-project-name", "x", "personal", "work"}
	seen := map[int]bool{}
	for _, name := range names {
		seen[DefaultPort(name)] = true
	}
	if len(seen) < 2 {
		t.Errorf("DefaultPort gave the same port (%v) for every one of %v; it must depend on the name", seen, names)
	}
}

func TestDefaultPortIsInRange(t *testing.T) {
	for _, name := range []string{"acs", "demo", "a-long-project-name", "x", ""} {
		port := DefaultPort(name)
		if port < PortRangeStart || port >= PortRangeStart+PortRangeSize {
			t.Errorf("DefaultPort(%q) = %d, want [%d, %d)", name, port, PortRangeStart, PortRangeStart+PortRangeSize)
		}
	}
}
