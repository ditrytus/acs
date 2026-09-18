package board

import (
	"path/filepath"
	"testing"
)

func TestExpandHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cases := map[string]string{
		"~/x":   filepath.Join(home, "x"),
		"~":     home,
		"a/~/b": "a/~/b",
	}
	for in, want := range cases {
		got, err := expandHome(in)
		if err != nil || got != want {
			t.Errorf("expandHome(%q) = %q, %v; want %q, nil", in, got, err, want)
		}
	}
}

func TestExpandHomeRefusesAnotherUsersHome(t *testing.T) {
	if _, err := expandHome("~user/x"); err == nil {
		t.Error("expandHome(\"~user/x\") must be refused")
	}
}
