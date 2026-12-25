// Command fake-cmux is the stand-in for cmux in the tests. It keeps
// workspaces, surfaces and groups in the JSON file that CMUX_FAKE_STATE names,
// and answers the listings from that file. It adds the arguments of each call,
// as one JSON array on one line, to the file that CMUX_FAKE_LOG names.
//
// Calls that run at the same time wait for each other on a lock file next to
// the state file.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// A surface is one tab of a workspace. A pointer field that the state file does
// not have stays nil, and a nil field is left out of the state that the fake
// writes and out of its listing of surfaces.
type surface struct {
	Ref      string  `json:"ref"`
	Title    *string `json:"title,omitempty"`
	Command  *string `json:"command,omitempty"`
	Selected *bool   `json:"selected,omitempty"`
	Screen   *string `json:"screen,omitempty"`
}

type workspace struct {
	Ref         string     `json:"ref"`
	Title       *string    `json:"title,omitempty"`
	Description *string    `json:"description,omitempty"`
	Cwd         *string    `json:"cwd,omitempty"`
	Index       *int       `json:"index,omitempty"`
	Surfaces    []*surface `json:"surfaces"`
	// Ghosts are closed surfaces that the next listing still shows.
	Ghosts []*surface `json:"ghosts,omitempty"`
}

type group struct {
	Ref     string   `json:"ref"`
	Name    *string  `json:"name,omitempty"`
	Members []string `json:"members"`
}

// A failNext makes the next call of Command fail once with Message, and closes
// the workspace that the call names, as when a workspace closes after a
// listing. A failed send closes nothing: the tab is there for the next send.
type failNext struct {
	Command string `json:"command"`
	Message string `json:"message"`
}

// A fault makes each call of one command fail with Message. With Done, cmux
// does the command first, as when only the answer is lost.
type fault struct {
	Message string `json:"message"`
	Done    bool   `json:"done,omitempty"`
}

type state struct {
	Next       int             `json:"next"`
	Workspaces []*workspace    `json:"workspaces"`
	Groups     []*group        `json:"groups"`
	Surfaces   json.RawMessage `json:"surfaces,omitempty"`
	FailNext   *failNext       `json:"failNext,omitempty"`
	// Faults are the commands that fail, by name.
	Faults map[string]fault `json:"faults,omitempty"`
	// RelistClosed makes the next listing of a workspace show a closed surface
	// once more, as cmux does for a surface that a call just closed.
	RelistClosed bool `json:"relistClosed,omitempty"`
}

// A call is the arguments of one invocation: the command, the values of the
// flags, and the other words.
type call struct {
	command    string
	rest       []string
	flags      map[string]string
	positional []string
}

func parse(argv []string) call {
	c := call{command: "undefined", flags: map[string]string{}}
	if len(argv) == 0 {
		return c
	}
	c.command, c.rest = argv[0], argv[1:]
	for i := 0; i < len(c.rest); i++ {
		name, isFlag := strings.CutPrefix(c.rest[i], "--")
		if !isFlag {
			c.positional = append(c.positional, c.rest[i])
			continue
		}
		value := ""
		if i++; i < len(c.rest) {
			value = c.rest[i]
		}
		c.flags[name] = value
	}
	return c
}

// flag returns the value of the flag name, or nil if the call does not have it.
func (c call) flag(name string) *string {
	if value, ok := c.flags[name]; ok {
		return &value
	}
	return nil
}

func (c call) flagOr(name, fallback string) *string {
	if value := c.flag(name); value != nil {
		return value
	}
	return &fallback
}

func failure(kind, message string) error {
	return fmt.Errorf("%s: %s", kind, message)
}

func notFound(what string) error {
	return failure("not_found", what+" not found")
}

func (s *state) workspace(ref string) (*workspace, error) {
	for _, w := range s.Workspaces {
		if w.Ref == ref {
			return w, nil
		}
	}
	return nil, notFound("Workspace")
}

func (s *state) group(ref string) (*group, error) {
	for _, g := range s.Groups {
		if g.Ref == ref {
			return g, nil
		}
	}
	return nil, notFound("Group")
}

func (w *workspace) surface(ref string) (*surface, error) {
	for _, s := range w.Surfaces {
		if s.Ref == ref {
			return s, nil
		}
	}
	return nil, notFound("Surface")
}

// target returns the surface that the call names, or else the selected one.
func (w *workspace) target(c call) (*surface, error) {
	if ref := c.flags["surface"]; ref != "" {
		return w.surface(ref)
	}
	for _, s := range w.Surfaces {
		if s.Selected != nil && *s.Selected {
			return s, nil
		}
	}
	if len(w.Surfaces) == 0 {
		return nil, notFound("Surface")
	}
	return w.Surfaces[0], nil
}

func (s *state) newRef(kind string) string {
	s.Next++
	return kind + ":" + strconv.Itoa(s.Next-1)
}

func (s *state) reindex() {
	for i, w := range s.Workspaces {
		w.Index = &i
	}
}

func (s *state) remove(ref string) {
	s.Workspaces = slices.DeleteFunc(s.Workspaces, func(w *workspace) bool { return w.Ref == ref })
}

func (s *state) newSurface(title, command *string) *surface {
	selected, screen := false, ""
	return &surface{Ref: s.newRef("surface"), Title: title, Command: command, Selected: &selected, Screen: &screen}
}

// toJSON returns v as JSON, indented by indent, with no newline at the end.
func toJSON(v any, indent string) (string, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", indent)
	if err := encoder.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(out.String(), "\n"), nil
}

type listedWorkspace struct {
	Ref         string  `json:"ref"`
	CustomTitle *string `json:"custom_title,omitempty"`
	Description *string `json:"description"`
	Index       *int    `json:"index,omitempty"`
}

type listedGroup struct {
	Ref     string   `json:"ref"`
	Name    *string  `json:"name,omitempty"`
	Members []string `json:"member_workspace_refs"`
}

type listedSurface struct {
	Index    int     `json:"index"`
	Ref      string  `json:"ref"`
	Selected *bool   `json:"selected,omitempty"`
	Title    *string `json:"title,omitempty"`
	Type     string  `json:"type"`
}

func (s *state) listWorkspaces() (string, error) {
	listed := []listedWorkspace{}
	for _, w := range s.Workspaces {
		description := w.Description
		if description != nil && *description == "" {
			description = nil
		}
		listed = append(listed, listedWorkspace{w.Ref, w.Title, description, w.Index})
	}
	return toJSON(struct {
		Window     string            `json:"window_ref"`
		Workspaces []listedWorkspace `json:"workspaces"`
	}{"window:1", listed}, "")
}

func (s *state) workspaceGroup(c call) (string, error) {
	sub := ""
	if len(c.rest) > 0 {
		sub = c.rest[0]
	}
	switch sub {
	case "list":
		listed := []listedGroup{}
		for _, g := range s.Groups {
			listed = append(listed, listedGroup{g.Ref, g.Name, g.Members})
		}
		return toJSON(struct {
			Groups []listedGroup `json:"groups"`
		}{listed}, "")
	case "create":
		g := &group{Ref: s.newRef("workspace_group"), Name: c.flag("name"), Members: []string{}}
		if from := c.flags["from"]; from != "" {
			g.Members = append(g.Members, from)
		}
		s.Groups = append(s.Groups, g)
		return "OK " + g.Ref, nil
	case "add":
		g, err := s.group(c.flags["group"])
		if err != nil {
			return "", err
		}
		g.Members = append(g.Members, c.flags["workspace"])
		return "OK " + g.Ref, nil
	}
	if len(c.positional) > 0 {
		sub = c.positional[0]
	}
	return "", failure("invalid_params", "unknown workspace-group "+sub)
}

func (s *state) newWorkspace(c call) (string, error) {
	index := len(s.Workspaces)
	w := &workspace{
		Ref:         s.newRef("workspace"),
		Title:       c.flagOr("name", ""),
		Description: c.flagOr("description", ""),
		Cwd:         c.flagOr("cwd", ""),
		Index:       &index,
	}
	first := s.newSurface(c.flagOr("name", "Terminal"), c.flagOr("command", ""))
	*first.Selected = true
	w.Surfaces = []*surface{first}
	s.Workspaces = append(s.Workspaces, w)
	if ref := c.flags["group"]; ref != "" {
		g, err := s.group(ref)
		if err != nil {
			return "", err
		}
		g.Members = append(g.Members, w.Ref)
	}
	return "OK " + w.Ref, nil
}

// do does the command of the call on the state and returns what cmux prints.
func (s *state) do(c call) (string, error) {
	switch c.command {
	case "list-workspaces":
		return s.listWorkspaces()
	case "workspace-group":
		return s.workspaceGroup(c)
	case "new-workspace":
		return s.newWorkspace(c)
	case "focus-window":
		return "OK", nil
	case "new-surface", "list-pane-surfaces", "rename-tab", "workspace-action", "close-surface",
		"close-workspace", "reorder-workspace", "select-workspace", "focus-panel", "read-screen", "send", "send-key":
		w, err := s.workspace(c.flags["workspace"])
		if err != nil {
			return "", err
		}
		return s.doIn(w, c)
	}
	return "", failure("invalid_params", "fake cmux does not know "+c.command)
}

// doIn does a command of the call that acts on the workspace w.
func (s *state) doIn(w *workspace, c call) (string, error) {
	switch c.command {
	case "new-surface":
		title := "Terminal"
		added := s.newSurface(&title, c.flagOr("command", ""))
		w.Surfaces = append(w.Surfaces, added)
		return fmt.Sprintf("OK %s pane:1 %s", added.Ref, w.Ref), nil
	case "list-pane-surfaces":
		listed := []listedSurface{}
		for i, x := range slices.Concat(w.Surfaces, w.Ghosts) {
			listed = append(listed, listedSurface{i, x.Ref, x.Selected, x.Title, "terminal"})
		}
		w.Ghosts = nil
		return toJSON(struct {
			Pane      string          `json:"pane_ref"`
			Window    string          `json:"window_ref"`
			Workspace string          `json:"workspace_ref"`
			Surfaces  []listedSurface `json:"surfaces"`
		}{"pane:1", "window:1", w.Ref, listed}, "")
	case "rename-tab":
		x, err := w.surface(c.flags["surface"])
		if err != nil {
			return "", err
		}
		x.Title = c.flag("title")
		if x.Title == nil && len(c.positional) > 0 {
			x.Title = &c.positional[0]
		}
	case "workspace-action":
		switch action := c.flags["action"]; action {
		case "set-description":
			w.Description = c.flag("description")
		case "rename":
			w.Title = c.flag("title")
		default:
			return "", failure("invalid_params", "unsupported action "+action)
		}
	case "close-surface":
		closed, err := w.surface(c.flags["surface"])
		if err != nil {
			return "", err
		}
		if len(w.Surfaces) == 1 {
			return "", failure("invalid_state", "Cannot close the last surface")
		}
		w.Surfaces = slices.DeleteFunc(w.Surfaces, func(x *surface) bool { return x == closed })
		if s.RelistClosed {
			w.Ghosts = append(w.Ghosts, closed)
		}
	case "close-workspace":
		s.remove(w.Ref)
		for _, g := range s.Groups {
			g.Members = slices.DeleteFunc(g.Members, func(m string) bool { return m == w.Ref })
		}
		s.reindex()
		return "OK " + w.Ref, nil
	case "reorder-workspace":
		s.remove(w.Ref)
		// An index that is not a number is 0, and a negative one counts from
		// the end.
		at, err := strconv.Atoi(c.flags["index"])
		if err != nil {
			at = 0
		}
		if at < 0 {
			at += len(s.Workspaces)
		}
		s.Workspaces = slices.Insert(s.Workspaces, max(0, min(at, len(s.Workspaces))), w)
		s.reindex()
	case "select-workspace":
		return toJSON(struct {
			Window    string `json:"window_ref"`
			Workspace string `json:"workspace_ref"`
		}{"window:1", w.Ref}, "")
	case "focus-panel":
		focused, err := w.surface(c.flags["panel"])
		if err != nil {
			return "", err
		}
		for _, x := range w.Surfaces {
			selected := x == focused
			x.Selected = &selected
		}
	case "read-screen":
		x, err := w.target(c)
		if err != nil || x.Screen == nil {
			return "", err
		}
		return *x.Screen, nil
	case "send":
		// The text stays in the input box: the fake harness never submits it.
		x, err := w.target(c)
		if err != nil {
			return "", err
		}
		screen := "❯ " + strings.Join(c.positional, " ")
		x.Screen = &screen
	case "send-key":
		if _, err := w.target(c); err != nil {
			return "", err
		}
	}
	return "OK", nil
}

// lock takes the lock of the state file path and returns the call that
// releases it.
func lock(path string) (func(), error) {
	file, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		file.Close()
		return nil, err
	}
	return func() { file.Close() }, nil
}

// load returns the state in the file path and the bytes that the file held. A
// file that is not there, or is empty, is an empty cmux.
func load(path string) (*state, string, error) {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, "", err
	}
	if len(data) == 0 {
		return &state{Next: 1, Workspaces: []*workspace{}, Groups: []*group{}, Surfaces: json.RawMessage("{}")}, "", nil
	}
	s := &state{}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, "", fmt.Errorf("read %s: %w", path, err)
	}
	return s, string(data), nil
}

// save puts the state in place of the file path with a rename, so a reader
// that takes no lock never reads a part of a state. It writes nothing when the
// state is what the file held.
func save(path string, s *state, held string) error {
	next, err := toJSON(s, " ")
	if err != nil || next == held {
		return err
	}
	draft := path + "." + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(draft, []byte(next), 0o666); err != nil {
		return err
	}
	return os.Rename(draft, path)
}

func record(path string, argv []string) error {
	line, err := toJSON(argv, "")
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(line + "\n")
	return err
}

// run does one call and returns what it prints.
func run(argv []string) (string, error) {
	if log := os.Getenv("CMUX_FAKE_LOG"); log != "" {
		if err := record(log, argv); err != nil {
			return "", err
		}
	}
	path := os.Getenv("CMUX_FAKE_STATE")
	if path == "" {
		return "", fmt.Errorf("CMUX_FAKE_STATE is not set")
	}
	unlock, err := lock(path)
	if err != nil {
		return "", err
	}
	defer unlock()
	s, held, err := load(path)
	if err != nil {
		return "", err
	}
	c := parse(argv)
	if next := s.FailNext; next != nil && next.Command == c.command {
		s.FailNext = nil
		if c.command != "send" {
			s.remove(c.flags["workspace"])
			s.reindex()
		}
		if err := save(path, s, held); err != nil {
			return "", err
		}
		return "", failure("not_found", next.Message)
	}
	if f, ok := s.Faults[c.command]; ok {
		if f.Done {
			if _, err := s.do(c); err != nil {
				return "", err
			}
			if err := save(path, s, held); err != nil {
				return "", err
			}
		}
		return "", errors.New(f.Message)
	}
	out, err := s.do(c)
	if err != nil {
		return "", err
	}
	return out, save(path, s, held)
}

func main() {
	out, err := run(append([]string{}, os.Args[1:]...))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(out)
}
