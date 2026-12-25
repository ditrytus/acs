package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestAPrintedErrorNamesItsCommandOnce runs commands that fail and checks
// that stderr names the command one time, in the prefix that main prints.
func TestAPrintedErrorNamesItsCommandOnce(t *testing.T) {
	claude := map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "s-prefix"}
	developer := map[string]string{"ACS_AGENT": "developer"}
	for _, tc := range []struct {
		name string
		env  map[string]string
		args []string
		want string
	}{
		{"dashboard, agent", developer, []string{"dashboard"}, "acs dashboard: the dashboard is for the human; ACS_AGENT is set to"},
		{"dashboard, harness shell", claude, []string{"dashboard"}, "acs dashboard: the dashboard is for the human; this shell belongs to"},
		{"up, agent", developer, []string{"up"}, "acs up: for a human only; an agent's own shell must not start sessions"},
		{"start, agent", developer, []string{"start", "coordinator"}, "acs start: for a human only; an agent's own shell must not start a project session"},
		{"hooks, unknown sub-command", nil, []string{"hooks", "nope"}, `acs hooks: "nope" is not a known sub-command`},
		{"profile, unknown sub-command", nil, []string{"profile", "nope"}, `acs profile: "nope" is not a known sub-command`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, root, _ := outputFixture(t)
			asReleaseBuild(t)
			t.Setenv("ACS_BOARD", root)
			for name, value := range tc.env {
				t.Setenv(name, value)
			}
			_, _, stderr := run1(t, root, tc.args...)
			if !strings.HasPrefix(stderr, tc.want) {
				t.Errorf("stderr = %q, want it to start with %q", stderr, tc.want)
			}
		})
	}
}

// TestNoErrorStartsWithACommandName reads the sources for an error whose text
// starts with "acs" and a command's name: main prints that prefix itself, so
// the printed line would carry the name twice. The errors of `acs hook` are
// exempt: they go to the hook log, which has no such prefix.
func TestNoErrorStartsWithACommandName(t *testing.T) {
	names := map[string]bool{}
	for _, c := range commands {
		names[c.name] = c.name != "hook"
	}
	files := token.NewFileSet()
	for _, dir := range []string{"..", filepath.Join("..", "..", "internal")} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(files, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 || !makesError(call.Fun) {
					return true
				}
				lit, ok := call.Args[0].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				text, err := strconv.Unquote(lit.Value)
				if words := strings.Fields(text); err == nil && len(words) > 1 && words[0] == "acs" && names[strings.TrimSuffix(words[1], ":")] {
					t.Errorf("%s: the error %q starts with its command's name", files.Position(lit.Pos()), text)
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// makesError says whether fun is errors.New or fmt.Errorf.
func makesError(fun ast.Expr) bool {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && (pkg.Name == "errors" && sel.Sel.Name == "New" || pkg.Name == "fmt" && sel.Sel.Name == "Errorf")
}
