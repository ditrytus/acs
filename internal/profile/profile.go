// Package profile loads and validates ACS workflow profiles.
//
// A profile is a YAML file that gives a procedure for the work: the agent types, the
// shared resource types, the task types, and a workflow for each task type.
// A workflow is a set of statuses and the transitions between them.
// The engine knows no status names. It reads all of them from the profile.
package profile

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/ditrytus/acs/internal/harness"
)

// Actor types that the engine knows. Every other actor is an agent type
// from [Profile.Agents].
const (
	ActorHuman       = "human"
	ActorCoordinator = "coordinator"
	ActorSystem      = "system"
)

// Status categories. The board uses the category to put the tasks of a
// workflow in groups without knowledge of its status names.
const (
	CategoryTodo   = "todo"
	CategoryActive = "active"
	CategoryFrozen = "frozen"
	CategoryDone   = "done"
)

// Categories lists the status categories in board order.
var Categories = []string{CategoryActive, CategoryTodo, CategoryFrozen, CategoryDone}

// Interrupt kinds that a [Status] can name. A workflow can use each kind for
// at most one status.
const (
	InterruptDecision = "decision"
	InterruptResource = "resource"
	InterruptTask     = "task"
)

// Interrupts lists the known interrupt kinds.
var Interrupts = []string{InterruptDecision, InterruptResource, InterruptTask}

// Excerpt kinds that a [Status] can name in its `excerpt:` field: which text
// the board shows for a task in that status, in "Needs you".
const (
	ExcerptBody = "body"
	ExcerptNote = "note"
)

// Excerpts lists the known excerpt kinds.
var Excerpts = []string{ExcerptBody, ExcerptNote}

// Scope values that an [Agent] can declare. ScopeTask is the default: the
// agent type works on one task at a time. ScopeProject marks an agent type,
// such as the coordinator or the architect, that serves the whole project
// instead: [Profile.TaskScopeAgentNames] leaves it out, and acs spawn never
// starts it for a task.
const (
	ScopeTask    = "task"
	ScopeProject = "project"
)

// Scopes lists the known agent scopes.
var Scopes = []string{ScopeTask, ScopeProject}

// Cwd values that an [Agent] can declare. CwdTask is the default: a session
// starts in the task's own worktree. CwdRoot is for an agent type, such as a
// deployer, whose session must reach the project root instead — where the
// board, the profile and the briefs are — even for a task that has a
// worktree of its own.
const (
	CwdTask = "task"
	CwdRoot = "root"
)

// CwdModes lists the known agent cwd values.
var CwdModes = []string{CwdTask, CwdRoot}

// KnownActions lists the action names the engine parses. Some of them run
// now; the others parse but refuse with "not implemented yet" until their
// own task builds them.
var KnownActions = []string{
	"branch.create",
	"worktree.create",
	"pr.create",
	"pr.merge",
	"worktree.remove",
	"agents.close",
	"agent.spawn",
}

// A Profile is one parsed and validated workflow profile.
type Profile struct {
	Name        string               `yaml:"profile"`
	Description string               `yaml:"description"`
	Tracker     *Tracker             `yaml:"tracker"`
	Harness     string               `yaml:"harness"`
	Agents      map[string]Agent     `yaml:"agents"`
	Resources   map[string]Resource  `yaml:"resources"`
	TaskTypes   map[string]string    `yaml:"task_types"`
	Triggers    map[string]Trigger   `yaml:"triggers"`
	Workflows   map[string]*Workflow `yaml:"workflows"`

	// Path is the file that the profile came from.
	Path string `yaml:"-"`
}

// A Tracker names a remote issue tracker.
// The engine parses it but does not use it at this time.
type Tracker struct {
	Kind    string `yaml:"kind"`
	Project string `yaml:"project"`
	TaskIDs string `yaml:"task_ids"`
	Sync    string `yaml:"sync"`
}

// An Agent is one agent type. Limit caps how many tasks may count against
// the type at once, across every workflow; nil means no limit. Scope is
// [ScopeTask] or [ScopeProject]; the empty value means [ScopeTask]. Cwd is
// [CwdTask] or [CwdRoot]; the empty value means [CwdTask]. See
// [Agent.CwdMode].
type Agent struct {
	Model   string `yaml:"model"`
	Prompt  string `yaml:"prompt"`
	Harness string `yaml:"harness"`
	Limit   *int   `yaml:"limit"`
	Scope   string `yaml:"scope"`
	Cwd     string `yaml:"cwd"`
}

// IsProjectScope reports whether a serves the whole project rather than one
// task at a time: its Scope is [ScopeProject].
func (a Agent) IsProjectScope() bool {
	return a.Scope == ScopeProject
}

// CwdMode returns a's cwd value, or [CwdTask] if a names none.
func (a Agent) CwdMode() string {
	if a.Cwd == "" {
		return CwdTask
	}
	return a.Cwd
}

// A Resource is one shared resource type.
type Resource struct {
	Policy string `yaml:"policy"`
	Prompt string `yaml:"prompt"`
}

// A Trigger is one outside event that a transition can fire `on:`. The
// engine gives the trigger's name no meaning of its own: it runs the
// trigger's probe and treats an exit of 0 as the event having happened.
type Trigger struct {
	// Probe is the path of the probe script, resolved relative to the
	// directory of the profile file.
	Probe string `yaml:"probe"`
}

// A Workflow is the lifecycle of one task type.
type Workflow struct {
	Initial     string            `yaml:"initial"`
	Statuses    map[string]Status `yaml:"statuses"`
	Transitions []Transition      `yaml:"transitions"`

	// Order is the status names in the sequence that the file declares them.
	Order []string `yaml:"-"`
}

// A Status is one status of a [Workflow].
type Status struct {
	Category  string   `yaml:"category"`
	Owner     string   `yaml:"owner"`
	Instance  string   `yaml:"instance"`
	Holds     []string `yaml:"holds"`
	Interrupt string   `yaml:"interrupt"`
	Final     bool     `yaml:"final"`
	Activity  string   `yaml:"activity"`
	Needs     string   `yaml:"needs"`
	Excerpt   string   `yaml:"excerpt"`
}

// A Transition is one permitted move between two statuses.
type Transition struct {
	From     string      `yaml:"from"`
	To       string      `yaml:"to"`
	Restrict Actors      `yaml:"restrict"`
	Validate []Validator `yaml:"validate"`
	Actions  []string    `yaml:"actions"`
	Carries  string      `yaml:"carries"`
	On       string      `yaml:"on"`
}

// A Validator is one condition that must be correct before a transition.
// Exactly one field is set.
type Validator struct {
	Approval string `yaml:"approval"`
	Blockers string `yaml:"blockers"`
	Check    string `yaml:"check"`
}

// Kind returns the name of the field that is set, for example "blockers".
func (v Validator) Kind() string {
	switch {
	case v.Approval != "":
		return "approval"
	case v.Blockers != "":
		return "blockers"
	case v.Check != "":
		return "check"
	}
	return ""
}

func (v Validator) setCount() int {
	n := 0
	for _, s := range []string{v.Approval, v.Blockers, v.Check} {
		if s != "" {
			n++
		}
	}
	return n
}

// Actors is a list of actor names.
// In YAML it can be one scalar or a sequence.
type Actors []string

// UnmarshalYAML accepts a scalar or a sequence of scalars.
func (a *Actors) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		*a = Actors{n.Value}
		return nil
	case yaml.SequenceNode:
		var s []string
		if err := n.Decode(&s); err != nil {
			return err
		}
		*a = s
		return nil
	}
	return fmt.Errorf("line %d: restrict must be an actor name or a list of actor names", n.Line)
}

// Load reads, parses and validates the profile at path.
func Load(path string) (*Profile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p, err := parse(data, path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

// Parse parses and validates a profile with no file of its own: a probe
// path, or any other reference that [Profile.resolve] would resolve
// relative to the profile file, resolves relative to the current directory
// instead.
// An unknown field is an error, so that a typo cannot go through without
// an error.
func Parse(data []byte) (*Profile, error) {
	return parse(data, "")
}

// parse decodes data into a profile, sets its Path to path before it
// validates, so that a validation rule that resolves a path (a trigger's
// probe) resolves it against the profile's own directory, and validates it.
func parse(data []byte, path string) (*Profile, error) {
	var p Profile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return nil, err
	}
	p.Path = path
	if err := p.readStatusOrder(data); err != nil {
		return nil, err
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

// readStatusOrder records the declared order of statuses, which a Go map
// does not keep.
func (p *Profile) readStatusOrder(data []byte) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}
	root := mappingValue(&doc, "")
	workflows := mappingValue(root, "workflows")
	if workflows == nil {
		return nil
	}
	for i := 0; i+1 < len(workflows.Content); i += 2 {
		w := p.Workflows[workflows.Content[i].Value]
		statuses := mappingValue(workflows.Content[i+1], "statuses")
		if w == nil || statuses == nil {
			continue
		}
		for j := 0; j+1 < len(statuses.Content); j += 2 {
			w.Order = append(w.Order, statuses.Content[j].Value)
		}
	}
	return nil
}

// mappingValue returns the value node of key in the mapping n.
// An empty key unwraps a document node.
func mappingValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil {
		return nil
	}
	if key == "" {
		if n.Kind == yaml.DocumentNode && len(n.Content) == 1 {
			return n.Content[0]
		}
		return n
	}
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// Validate returns all the errors in the profile as one error.
func (p *Profile) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if p.Name == "" {
		add("profile: the name is empty")
	}
	if p.Harness != "" && !slices.Contains(harness.Names(), p.Harness) {
		add("harness: %q is not known (known: %s)", p.Harness, strings.Join(harness.Names(), ", "))
	}
	for name, a := range p.Agents {
		if name == ActorHuman || name == ActorSystem {
			add("agents: %q is a reserved actor name", name)
		}
		if a.Harness != "" && !slices.Contains(harness.Names(), a.Harness) {
			add("agents.%s: harness %q is not known (known: %s)", name, a.Harness, strings.Join(harness.Names(), ", "))
		}
		if a.Limit != nil && *a.Limit < 1 {
			add("agents.%s: limit must be 1 or more", name)
		}
		if a.Scope != "" && !slices.Contains(Scopes, a.Scope) {
			add("agents.%s: scope %q is not known (known: %s)", name, a.Scope, strings.Join(Scopes, ", "))
		}
		if a.Cwd != "" && !slices.Contains(CwdModes, a.Cwd) {
			add("agents.%s: cwd %q is not known (known: %s)", name, a.Cwd, strings.Join(CwdModes, ", "))
		}
	}
	for name, r := range p.Resources {
		if r.Policy != "exclusive" {
			add("resources.%s: policy %q is not known (known: exclusive)", name, r.Policy)
		}
	}
	for name, tr := range p.Triggers {
		if tr.Probe == "" {
			add("triggers.%s: probe is empty", name)
		}
	}
	if len(p.Workflows) == 0 {
		add("workflows: the profile has no workflow")
	}
	if len(p.TaskTypes) == 0 {
		add("task_types: the profile has no task type")
	}
	for t, w := range p.TaskTypes {
		if _, ok := p.Workflows[w]; !ok {
			add("task_types.%s: workflow %q does not exist", t, w)
		}
	}
	for name, w := range p.Workflows {
		if w == nil {
			add("workflows.%s: the workflow is empty", name)
			continue
		}
		errs = append(errs, p.validateWorkflow(name, w)...)
	}
	return errors.Join(errs...)
}

func (p *Profile) validateWorkflow(name string, w *Workflow) []error {
	var errs []error
	add := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("workflows.%s: "+format, append([]any{name}, args...)...))
	}

	if len(w.Statuses) == 0 {
		add("the workflow has no status")
		return errs
	}
	if w.Initial == "" && len(w.Order) > 0 {
		w.Initial = w.Order[0]
	}
	if s, ok := w.Statuses[w.Initial]; !ok {
		add("initial status %q does not exist", w.Initial)
	} else if s.Interrupt != "" || s.Final {
		add("initial status %q cannot be an interrupt or a final status", w.Initial)
	}

	interrupts := map[string]string{}
	for sn, s := range w.Statuses {
		if !slices.Contains(Categories, s.Category) {
			add("statuses.%s: category %q is not known (known: %s)", sn, s.Category, strings.Join(Categories, ", "))
		}
		if s.Final != (s.Category == CategoryDone) {
			add("statuses.%s: a status is final if and only if its category is done", sn)
		}
		if s.Owner == "" && !s.Final && s.Interrupt == "" {
			add("statuses.%s: the status has no owner", sn)
		}
		if s.Owner != "" && !p.IsActor(s.Owner) {
			add("statuses.%s: owner %q is not an agent type or a known actor", sn, s.Owner)
		}
		if s.Instance != "" && s.Instance != "reuse" && s.Instance != "new" {
			add("statuses.%s: instance %q is not known (known: reuse, new)", sn, s.Instance)
		}
		if s.Excerpt != "" && !slices.Contains(Excerpts, s.Excerpt) {
			add("statuses.%s: excerpt %q is not known (known: %s)", sn, s.Excerpt, strings.Join(Excerpts, ", "))
		}
		for _, r := range s.Holds {
			if _, ok := p.Resources[r]; !ok {
				add("statuses.%s: resource %q does not exist", sn, r)
			}
		}
		switch {
		case s.Interrupt == "":
		case slices.Contains(Interrupts, s.Interrupt):
			if s.Category != CategoryFrozen {
				add("statuses.%s: an interrupt status must have category frozen", sn)
			}
			if other, dup := interrupts[s.Interrupt]; dup {
				add("statuses.%s: interrupt %q is already used by status %q", sn, s.Interrupt, other)
			}
			interrupts[s.Interrupt] = sn
		default:
			add("statuses.%s: interrupt %q is not known (known: %s)", sn, s.Interrupt, strings.Join(Interrupts, ", "))
		}
	}

	seen := map[[2]string]int{}
	for i, t := range w.Transitions {
		where := fmt.Sprintf("transitions[%d] %s -> %s", i, t.From, t.To)
		if first, dup := seen[[2]string{t.From, t.To}]; dup {
			add("%s: transitions[%d] has the same statuses; put all its actors in one restrict list", where, first)
		}
		seen[[2]string{t.From, t.To}] = i
		if _, ok := w.Statuses[t.From]; !ok {
			add("%s: status %q does not exist", where, t.From)
		}
		if _, ok := w.Statuses[t.To]; !ok {
			add("%s: status %q does not exist", where, t.To)
		}
		if len(t.Restrict) == 0 && t.On == "" {
			add("%s: the transition has no restrict and no on", where)
		}
		if t.On != "" {
			if trig, ok := p.Triggers[t.On]; !ok {
				add("%s: on %q is not a declared trigger (known: %s)", where, t.On, strings.Join(p.TriggerNames(), ", "))
			} else if path := p.resolve(trig.Probe); trig.Probe != "" {
				if _, err := os.Stat(path); err != nil {
					add("%s: trigger %q probe %q does not exist", where, t.On, path)
				}
			}
		}
		for _, a := range t.Restrict {
			if !p.IsActor(a) {
				add("%s: restrict %q is not an agent type or a known actor", where, a)
			}
		}
		for _, v := range t.Validate {
			switch {
			case v.setCount() != 1:
				add("%s: each validator must set exactly one of approval, blockers, check", where)
			case v.Approval != "" && v.Approval != ActorHuman:
				add("%s: approval %q is not known (known: human)", where, v.Approval)
			case v.Blockers != "" && v.Blockers != "done":
				add("%s: blockers %q is not known (known: done)", where, v.Blockers)
			}
		}
		for i, act := range t.Actions {
			if !slices.Contains(KnownActions, act) {
				add("%s: action %q is not known (known: %s)", where, act, strings.Join(KnownActions, ", "))
			}
			if act == "agent.spawn" && i != len(t.Actions)-1 {
				add("%s: action agent.spawn must be the last action of the list", where)
			}
		}
	}
	return errs
}

// IsActor reports whether name is an agent type or an actor type that the
// engine knows.
func (p *Profile) IsActor(name string) bool {
	switch name {
	case ActorHuman, ActorCoordinator, ActorSystem:
		return true
	}
	_, ok := p.Agents[name]
	return ok
}

// Workflow returns the workflow for the task type t.
func (p *Profile) Workflow(t string) (*Workflow, error) {
	name, ok := p.TaskTypes[t]
	if !ok {
		return nil, fmt.Errorf("task type %q does not exist (known: %s)", t, strings.Join(p.TaskTypeNames(), ", "))
	}
	return p.Workflows[name], nil
}

// TaskTypeNames returns the task type names in sorted order.
func (p *Profile) TaskTypeNames() []string {
	names := make([]string, 0, len(p.TaskTypes))
	for t := range p.TaskTypes {
		names = append(names, t)
	}
	slices.Sort(names)
	return names
}

// WorkflowName returns the name of w in the profile.
func (p *Profile) WorkflowName(w *Workflow) string {
	for name, candidate := range p.Workflows {
		if candidate == w {
			return name
		}
	}
	return ""
}

// From returns the transitions that start at the status from.
func (w *Workflow) From(from string) []Transition {
	var out []Transition
	for _, t := range w.Transitions {
		if t.From == from {
			out = append(out, t)
		}
	}
	return out
}

// Interrupt returns the name of the status with the given interrupt kind.
// The second result is `false` if the workflow has no such status.
// [Profile.Validate] guarantees that at most one status uses a kind.
func (w *Workflow) Interrupt(kind string) (string, bool) {
	for name, s := range w.Statuses {
		if s.Interrupt == kind {
			return name, true
		}
	}
	return "", false
}

// Find returns the transition from one status to a different status.
// The second result is `false` if the workflow has no such transition.
func (w *Workflow) Find(from, to string) (Transition, bool) {
	for _, t := range w.Transitions {
		if t.From == from && t.To == to {
			return t, true
		}
	}
	return Transition{}, false
}

// HarnessName returns the harness name that the profile uses by default: its
// own harness field, or [harness.DefaultName] if it names none.
func (p *Profile) HarnessName() string {
	if p.Harness != "" {
		return p.Harness
	}
	return harness.DefaultName()
}

// AgentHarnessName returns the harness name that the agent type name uses:
// its own harness field, or [Profile.HarnessName] if it names none.
func (p *Profile) AgentHarnessName(name string) string {
	if a, ok := p.Agents[name]; ok && a.Harness != "" {
		return a.Harness
	}
	return p.HarnessName()
}

// AgentPromptPath returns the path of the prose file of the agent type name,
// resolved relative to the directory of the profile file. The default path
// is agents/name.md; [Agent.Prompt] overrides it.
func (p *Profile) AgentPromptPath(name string) (string, error) {
	if name == "" {
		return "", errors.New("the status has no owner")
	}
	a, ok := p.Agents[name]
	if !ok {
		return "", fmt.Errorf("%q is not an agent type (known: %s)", name, strings.Join(p.AgentNames(), ", "))
	}
	ref := a.Prompt
	if ref == "" {
		ref = filepath.Join("agents", name+".md")
	}
	return p.resolve(ref), nil
}

// ActivityPath returns the path of the activity prose file of the status
// named name, resolved relative to the directory of the profile file, and
// whether the path came from [Status.Activity] rather than the default,
// activities/name/SKILL.md.
func (p *Profile) ActivityPath(name string, s Status) (path string, explicit bool) {
	if s.Activity != "" {
		return p.resolve(s.Activity), true
	}
	return p.resolve(filepath.Join("activities", name, "SKILL.md")), false
}

// resolve returns ref as a path relative to the directory of the profile
// file. An absolute ref is returned unchanged.
func (p *Profile) resolve(ref string) string {
	if filepath.IsAbs(ref) {
		return ref
	}
	return filepath.Join(filepath.Dir(p.Path), ref)
}

// AgentNames returns the agent type names in sorted order.
func (p *Profile) AgentNames() []string {
	names := make([]string, 0, len(p.Agents))
	for a := range p.Agents {
		names = append(names, a)
	}
	slices.Sort(names)
	return names
}

// TaskScopeAgentNames returns, in sorted order, the names of the agent
// types whose scope is [ScopeTask]: the ones acs spawn and the agent.spawn
// action ever start a session for.
func (p *Profile) TaskScopeAgentNames() []string {
	names := make([]string, 0, len(p.Agents))
	for name, a := range p.Agents {
		if !a.IsProjectScope() {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// TriggerNames returns the declared trigger names in sorted order.
func (p *Profile) TriggerNames() []string {
	names := make([]string, 0, len(p.Triggers))
	for n := range p.Triggers {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// TriggerProbePath returns the resolved path of the probe of the trigger
// named name, relative to the directory of the profile file.
// [Profile.Validate] guarantees that this succeeds, and that the file
// exists, for every trigger that a transition's `on:` names.
func (p *Profile) TriggerProbePath(name string) (string, error) {
	tr, ok := p.Triggers[name]
	if !ok {
		return "", fmt.Errorf("%q is not a declared trigger (known: %s)", name, strings.Join(p.TriggerNames(), ", "))
	}
	return p.resolve(tr.Probe), nil
}

// CheckCommand resolves a check validator's command for execution. If the
// first word of command names a file, resolved relative to the directory of
// the profile file the same way [Profile.TriggerProbePath] resolves a
// probe, CheckCommand returns command with that word replaced by the
// resolved path. Otherwise it returns command unchanged, for a plain shell
// command such as "make check".
func (p *Profile) CheckCommand(command string) string {
	first, rest := cutFirstWord(command)
	if first == "" {
		return command
	}
	path := p.resolve(first)
	if _, err := os.Stat(path); err != nil {
		return command
	}
	return path + rest
}

// cutFirstWord splits s at its first run of white space, returning the word
// before it and the remainder starting at that white space. rest is empty
// if s has no white space.
func cutFirstWord(s string) (first, rest string) {
	i := strings.IndexFunc(s, unicode.IsSpace)
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}

// Resolve returns the path of the profile that ref names.
// A ref that contains a slash or ends in ".yaml" is a path, relative to dir.
// Any other ref is a name in the directory ~/.config/acs/profiles.
func Resolve(dir, ref string) (string, error) {
	if ref == "" {
		return "", errors.New("the project names no profile")
	}
	if strings.HasPrefix(ref, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ref[2:]), nil
	}
	if strings.Contains(ref, "/") || strings.HasSuffix(ref, ".yaml") {
		if filepath.IsAbs(ref) {
			return ref, nil
		}
		return filepath.Join(dir, ref), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "acs", "profiles", ref, "profile.yaml"), nil
}
