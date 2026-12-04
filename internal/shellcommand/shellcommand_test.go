package shellcommand

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCommandsWritesOneLineForEachCommand(t *testing.T) {
	t.Parallel()
	for text, want := range map[string][]string{
		`A=1 /bin/ls -l "a b" > out # pkill`:   {"ls -l a b"},
		`kill $(pgrep -f x | head -1)`:         {"pgrep -f x", "head -1", "kill $(pgrep -f x; head -1)"},
		`kill $(cat $(ps x))`:                  {"ps x", "cat $(ps x)", "kill $(cat $(ps x))"},
		`p=$(pgrep x); kill "$p"`:              {"pgrep x", "kill $(pgrep x)"},
		`sudo -u root ls`:                      {"sudo -u root ls", "ls"},
		`xargs -n 1 sudo kill`:                 {"xargs -n 1 sudo kill", "sudo kill", "kill", "xargs sudo kill", "xargs kill"},
		`x=$(P=$(pgrep a); echo); kill $P`:     {"pgrep a", "echo", "kill $P"},
		"git commit -m 'a\npkill x'":           {"git commit -m a pkill x"},
		`case $(pkill x) in *) : ;; esac`:      {"pkill x", ":"},
		`for f in *(.); do :; done; ( pkill x`: {"for f in *", ".", "do :", "done", "pkill x"},
	} {
		if got := Commands(text); !slices.Equal(got, want) {
			t.Errorf("Commands(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestCommandsReadsDeepTextQuickly(t *testing.T) {
	t.Parallel()
	const n = 30
	for name, text := range map[string]string{
		"substitutions":       strings.Repeat("$(echo ", n) + "$(pkill x)" + strings.Repeat(")", n),
		"assignments":         strings.Repeat("a=$(echo ", n) + "$(pkill x)" + strings.Repeat(")", n),
		"pipes":               strings.Repeat("cat | ", n) + "pkill x",
		"piped substitutions": strings.Repeat("$(a | ", n) + "pkill x" + strings.Repeat(")", n),
		"variables":           "a=$(pkill x)" + strings.Repeat("; a=$a$a", n),
		"xargs":               strings.Repeat("xargs ", n) + "pkill x",
	} {
		start := time.Now()
		lines := Commands(text)
		if took := time.Since(start); took > 500*time.Millisecond {
			t.Errorf("%s: took %s", name, took)
		}
		if !slices.Contains(lines, "pkill x") {
			t.Errorf("%s: no line pkill x", name)
		}
	}
}
