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
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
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

// Questions values that an [Agent] can declare. QuestionsBoard is the
// default and today's behaviour: a session loses the harness's own
// in-window question tool at launch, and can ask a human only through `acs
// ask`, which the board shows. QuestionsWindow keeps the tool instead, for
// an agent type a human means to talk to directly in its own window, such
// as a design partner or an investigator; `acs ask` still works for it
// too, for a question the human is not there to answer.
const (
	QuestionsBoard  = "board"
	QuestionsWindow = "window"
)

// QuestionsModes lists the known agent questions values.
var QuestionsModes = []string{QuestionsBoard, QuestionsWindow}

// KnownActions lists the built-in action names the engine parses. Some of
// them run now; the others parse but refuse with "not implemented yet"
// until their own task builds them. A profile's own `actions:` (see
// [Action]) declares more, script-backed ones; a name here cannot be
// shadowed by one of those.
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
	Project     Project              `yaml:"project"`
	Harness     string               `yaml:"harness"`
	Agents      map[string]Agent     `yaml:"agents"`
	Resources   map[string]Resource  `yaml:"resources"`
	TaskTypes   map[string]string    `yaml:"task_types"`
	Triggers    map[string]Trigger   `yaml:"triggers"`
	Actions     map[string]Action    `yaml:"actions"`
	Workflows   map[string]*Workflow `yaml:"workflows"`

	// ForbiddenCommands names the shell commands that an agent's session
	// must not run, by entry name; see [Profile.Forbidding].
	ForbiddenCommands map[string]ForbiddenCommand `yaml:"forbidden_commands"`

	// Limits declares the named limits, by name; see [Limit].
	Limits map[string]Limit `yaml:"limits"`

	// Items declares the types of items, by name; see [ItemType].
	Items map[string]*ItemType `yaml:"items"`
	// Legacy names the type of items that takes the old events of each kind
	// that the log can hold; the only kind is [LegacyAssumption].
	Legacy map[string]string `yaml:"legacy"`

	// Settings declares the values that a project must supply in its
	// acs.yaml: a setting name, and a one-line description of it. See
	// [SettingNamePattern].
	Settings map[string]string `yaml:"settings"`

	// Extends names this profile's one parent, resolved through the
	// search path (see [resolveExtends]) before the document merges with
	// it. It is read from the raw document during that merge, not from
	// this field, which [Load] and [Parse] leave at the leaf's own,
	// unresolved value; it exists so that strict decoding of the merged
	// document, which still carries it, does not refuse it as unknown.
	Extends string `yaml:"extends"`

	// Path is the file that the profile came from.
	Path string `yaml:"-"`

	// chain lists the paths of this profile's extends chain, root-most
	// ancestor first, Path itself last. Its first entry is always
	// [rootChainPath], the built-in root that every profile extends
	// whether or not it names its own Extends (see [builtinRootLevel]).
	chain []string

	// levels holds the same chain, but each level's own raw document
	// too, not just its path: [Profile.AgentProse] and [Profile.Note]
	// walk it to find each level's own contribution, which the merged
	// document and origin no longer distinguish once two levels both
	// touch the same agent type.
	levels []chainLevel
	// rootRoutes is [rootRoutes] of levels.
	rootRoutes map[string]bool

	// origin maps a document entry that [recordOrigin] tracks — a
	// top-level scalar, "agents.NAME", "resources.NAME", "task_types.NAME",
	// "triggers.NAME", "actions.NAME", "limits.NAME", "workflows.WORKFLOW.statuses.STATUS"
	// or "workflows.WORKFLOW.transitions.TRANSITION" — to the path, among
	// chain, of the level whose own content last set it. It is used both
	// to resolve a path inside the profile (a probe, a prompt, an
	// activity, a check command) against the right level's directory, and
	// to answer `acs profile show --origin`.
	origin map[string]string

	// merged is the document this profile decoded from: its own content
	// merged over its extends chain. [Profile.MergedYAML] marshals it for
	// `acs profile show`.
	merged *yaml.Node

	// allowMissingScripts stops [Profile.Validate] from refusing a script
	// that does not exist: see [LoadAllowingMissingScripts].
	allowMissingScripts bool
}

// A Tracker names a remote issue tracker.
// The engine parses it but does not use it at this time.
type Tracker struct {
	Kind    string `yaml:"kind"`
	Project string `yaml:"project"`
	TaskIDs string `yaml:"task_ids"`
	Sync    string `yaml:"sync"`
}

// A Project block holds facts about the project as a whole, rather than
// about any one workflow. Adopt is the first: who may run `acs adopt`. See
// [Profile.AdoptRestrict].
type Project struct {
	Adopt Adopt `yaml:"adopt"`
}

// An Adopt is a [Project]'s own `adopt:` block. Restrict has the same
// semantics as a [Transition]'s own Restrict: an agent type or
// [ActorHuman], admitting a human even when the list does not name one.
// The empty list means [ActorHuman] alone; [Profile.AdoptRestrict] gives
// the effective list either way.
type Adopt struct {
	Restrict Actors `yaml:"restrict"`
}

// A Limit caps how many tasks may be in a set of statuses at once. Statuses
// lists the set by workflow name; the statuses of every workflow share the
// one count.
type Limit struct {
	Max      WholeNumber         `yaml:"max"`
	Statuses map[string][]string `yaml:"statuses"`
}

// A WholeNumber is a number of a profile that cannot have a fraction. The
// decoder cuts the fraction off a plain int. A WholeNumber reads each value
// that is not a whole number as 0, which [Profile.Validate] refuses.
type WholeNumber int

// UnmarshalYAML implements [yaml.Unmarshaler]. The decoder resolves an alias
// and a merge key before it calls this method.
func (n *WholeNumber) UnmarshalYAML(value *yaml.Node) error {
	if value.Tag != "!!int" {
		*n = 0
		return nil
	}
	return value.Decode((*int)(n))
}

// Has reports whether the set of l holds the status of the workflow.
func (l Limit) Has(workflow, status string) bool {
	return slices.Contains(l.Statuses[workflow], status)
}

// An Agent is one agent type. Limit caps how many tasks may count against
// the type at once, across every workflow; nil means no limit. Scope is
// [ScopeTask] or [ScopeProject]; the empty value means [ScopeTask]. Cwd is
// [CwdTask] or [CwdRoot]; the empty value means [CwdTask]. See
// [Agent.CwdMode]. Watch marks a type whose session must keep a live `acs
// wait` armed at the end of every turn; the default is false. PromptMode is
// [PromptModeReplace] or empty; empty means a level's own prose appends to
// its composed prompt, the same as every other level's. See
// [Profile.AgentProse]. CompactAt is a whole number from 1 to 100, or nil
// for a type whose sessions compact on their harness's own schedule; a
// session's harness lowers its own auto-compact threshold to this percent
// of its context, if it has a way to at all — see
// [harness.Harness.CompactAtEnv]. Questions is [QuestionsBoard] or
// [QuestionsWindow]; the empty value means [QuestionsBoard]. See
// [Agent.KeepsWindowQuestions]. StaleAfter is how long a task in a status
// that this type owns may stay silent, with its session idle or gone, before
// `acs wait` reports it stale; nil means [DefaultStaleAfter]. See
// [Agent.StaleAfterOrDefault].
type Agent struct {
	Model      string `yaml:"model"`
	Prompt     string `yaml:"prompt"`
	PromptMode string `yaml:"prompt_mode"`
	Harness    string `yaml:"harness"`
	Limit      *int   `yaml:"limit"`
	Scope      string `yaml:"scope"`
	Cwd        string `yaml:"cwd"`
	Watch      bool   `yaml:"watch"`
	CompactAt  *int   `yaml:"compact_at"`
	Questions  string `yaml:"questions"`

	StaleAfter *time.Duration `yaml:"stale_after"`

	// dir is the directory of the profile file, among an extends chain,
	// that last set this agent type: [Profile.AgentPromptPath] resolves
	// Prompt against it.
	dir string
}

// DefaultStaleAfter is the [Agent.StaleAfter] of a type that sets none.
const DefaultStaleAfter = 20 * time.Minute

// StaleAfterOrDefault returns a's StaleAfter, or [DefaultStaleAfter] if it
// sets none.
func (a Agent) StaleAfterOrDefault() time.Duration {
	if a.StaleAfter == nil {
		return DefaultStaleAfter
	}
	return *a.StaleAfter
}

// PromptModeReplace is the one known value of [Agent.PromptMode]: this
// level's own prose replaces everything a composed prompt accumulated for
// this agent type so far, instead of appending to it. See
// [Profile.AgentProse].
const PromptModeReplace = "replace"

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

// KeepsWindowQuestions reports whether a's session keeps the harness's own
// in-window question tool instead of losing it at launch: a's Questions is
// [QuestionsWindow].
func (a Agent) KeepsWindowQuestions() bool {
	return a.Questions == QuestionsWindow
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
	// directory of the profile file that last set this trigger.
	Probe string `yaml:"probe"`

	// dir is that directory: the one [Profile.TriggerProbePath] resolves
	// Probe against, among an extends chain.
	dir string
}

// An Action is one script action a profile declares under `actions:`: a
// transition names it in its own `actions:` list next to a built-in name
// (see [KnownActions]). The engine gives the name no meaning of its own: it
// runs the script and treats an exit of 0 as success, any other exit as a
// refusal of the move, the same as a failed built-in action.
type Action struct {
	// Run is the path of the script, resolved relative to the directory
	// of the profile file that last set this action.
	Run string `yaml:"run"`

	// dir is that directory: the one [Profile.ActionScriptPath] resolves
	// Run against, among an extends chain.
	dir string
}

// A Workflow is the lifecycle of one task type.
type Workflow struct {
	Initial     string            `yaml:"initial"`
	Statuses    map[string]Status `yaml:"statuses"`
	Transitions Transitions       `yaml:"transitions"`

	// Was lists the former names of the workflow. A task that the log
	// recorded under a former name is read as this workflow.
	Was []string `yaml:"was,omitempty"`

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

	// Shortcuts names the transitions out of this status that a row of the
	// dashboard offers, in order. Nil means that the status lists nothing; an
	// empty list offers no move.
	Shortcuts []string `yaml:"shortcuts"`

	// dir is the directory of the profile file, among an extends chain,
	// that last set this status: [Profile.ActivityPath] resolves Activity
	// against it.
	dir string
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
	// IgnoresHolds lets the move pass when an open item holds it.
	IgnoresHolds bool `yaml:"ignores_holds"`

	// Order settles which of the triggered transitions from one status
	// wins, when more than one of their probes is true at once: the
	// lowest order wins, then the name. Nil means the transition declared
	// no order:; [Transition.EffectiveOrder] gives its value either way.
	// It has no effect on a transition with no On.
	Order *int `yaml:"order"`

	// Name is the transition's key in [Workflow.Transitions], or a name
	// generated from From, To and On for a transition that the deprecated
	// transitions: list declared. It is never read from YAML directly.
	Name string `yaml:"-"`

	// Return is set by the engine, never read from YAML, on the transition
	// that it builds for a task that comes back from an interrupt: the
	// return is not a new entry into the status, so [Instance] new does not
	// replace a live session.
	Return bool `yaml:"-"`

	// dir is the directory of the profile file, among an extends chain,
	// that last set this transition: [Transition.Dir] exposes it, for a
	// path inside a validator, such as a check command's script.
	dir string
}

// Dir returns the directory that a path inside t — a check validator's
// script, for example — resolves against: the directory of the profile
// file, among an extends chain, that last set t.
func (t Transition) Dir() string { return t.dir }

// defaultTransitionOrder is a triggered transition's priority when it
// declares no order: field.
const defaultTransitionOrder = 100

// EffectiveOrder returns t.Order, or [defaultTransitionOrder] if t declares
// none.
func (t Transition) EffectiveOrder() int {
	if t.Order == nil {
		return defaultTransitionOrder
	}
	return *t.Order
}

// A Validator is one condition that must be correct before a transition.
// Exactly one field is set.
type Validator struct {
	Approval string `yaml:"approval"`
	Blockers string `yaml:"blockers"`
	Check    string `yaml:"check"`
	// RepoCheck is "true": run the check that the task's repository
	// declares in acs.yaml, else make check.
	RepoCheck string `yaml:"repo-check"`
	// StackedOn is "branched" or "done"; "done" is an alias of After.
	StackedOn string `yaml:"stacked_on"`
	// After is "done": every task in the after list and the base task is
	// in a done status.
	After string `yaml:"after"`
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
	case v.RepoCheck != "":
		return "repo-check"
	case v.StackedOn != "":
		return "stacked_on"
	case v.After != "":
		return "after"
	}
	return ""
}

func (v Validator) setCount() int {
	n := 0
	for _, s := range []string{v.Approval, v.Blockers, v.Check, v.RepoCheck, v.StackedOn, v.After} {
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

// transitionNamePattern accepts a transition name: lower case, digits and
// hyphens.
var transitionNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Transitions holds a workflow's transitions, keyed by name.
//
// In YAML, transitions: accepts a map from a name to a [Transition] (the
// current form), or a list of transitions with no names (the deprecated
// form, read for one release after names arrived). A list transition gets
// a generated name, "<from>-to-<to>" or, if it has an On,
// "<from>-to-<to>-on-<on>", disambiguated with a "-2", "-3", ... suffix if
// two would collide, and its list position (1 first) as its Order.
type Transitions struct {
	ByName map[string]Transition

	// Order is the transition names in the order the file declares them:
	// the sequence for a list, or the map's key order for a map.
	Order []string

	// Legacy is true if the file declared transitions: as the deprecated
	// list, rather than the current map keyed by name.
	Legacy bool
}

// UnmarshalYAML accepts a map from a transition name to a [Transition], or
// the deprecated list form; see [Transitions].
func (t *Transitions) UnmarshalYAML(n *yaml.Node) error {
	t.ByName = map[string]Transition{}
	switch n.Kind {
	case yaml.MappingNode:
		var m map[string]Transition
		if err := strictDecode(n, &m); err != nil {
			return err
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			t.Order = append(t.Order, n.Content[i].Value)
		}
		for name, tr := range m {
			tr.Name = name
			t.ByName[name] = tr
		}
		return nil
	case yaml.SequenceNode:
		var list []Transition
		if err := strictDecode(n, &list); err != nil {
			return err
		}
		t.Legacy = true
		taken := func(name string) bool { _, dup := t.ByName[name]; return dup }
		for i, tr := range list {
			order := i + 1
			tr.Order = &order
			tr.Name = uniqueTransitionName(taken, generatedTransitionName(tr))
			t.ByName[tr.Name] = tr
			t.Order = append(t.Order, tr.Name)
		}
		return nil
	}
	return fmt.Errorf("line %d: transitions must be a map of names to transitions, or a list", n.Line)
}

// generatedTransitionName returns the name a transition from the
// deprecated list form gets: see [Transitions].
func generatedTransitionName(t Transition) string {
	name := t.From + "-to-" + t.To
	if t.On != "" {
		name += "-on-" + t.On
	}
	return name
}

// uniqueTransitionName returns base, or base with a "-2", "-3", ...
// suffix if taken reports that base, and then each suffixed form in turn,
// is already in use.
func uniqueTransitionName(taken func(string) bool, base string) string {
	name := base
	for i := 2; taken(name); i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

// strictDecode decodes n into out with the same unknown-field checking that
// [yaml.Decoder.KnownFields] gives the profile's own top-level decode.
// [yaml.Node.Decode] does not carry that setting into a value nested behind
// a [yaml.Unmarshaler] such as [Transitions]: it always decodes leniently.
// strictDecode asks for it again by re-encoding n and decoding it with a
// decoder of its own.
func strictDecode(n *yaml.Node, out any) error {
	data, err := yaml.Marshal(n)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	return dec.Decode(out)
}

// Load reads, parses and validates the profile at path.
func Load(path string) (*Profile, error) {
	return loadFile(path, false)
}

// LoadAllowingMissingScripts is [Load] for a caller that reports each missing
// script itself, with [Profile.MissingScripts]: a trigger's probe or an
// action's script that does not exist is not an error here.
func LoadAllowingMissingScripts(path string) (*Profile, error) {
	return loadFile(path, true)
}

func loadFile(path string, allowMissingScripts bool) (*Profile, error) {
	return loadWith(path, allowMissingScripts, nil)
}

// An Unwritten is a profile file that is not on disk yet: the path that it is
// to have and its content.
type Unwritten struct {
	Path string
	Data []byte
}

// LoadWith is [Load] as it is after file is written. The profile at path can
// be file, or reach it through extends:. It writes nothing.
func LoadWith(path string, file Unwritten) (*Profile, error) {
	return loadWith(path, false, &file)
}

func loadWith(path string, allowMissingScripts bool, file *Unwritten) (*Profile, error) {
	data, err := file.read(path)
	if err != nil {
		return nil, err
	}
	p, err := parse(data, path, allowMissingScripts, file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

// Parse parses and validates a profile with no file of its own: a probe
// path, an extends: name, or any other reference that would otherwise
// resolve relative to the profile file, resolves relative to the current
// directory instead.
// An unknown field is an error, so that a typo cannot go through without
// an error.
func Parse(data []byte) (*Profile, error) {
	return parse(data, "", false, nil)
}

// parse climbs data's extends chain (see [loadChain]), merges it (see
// [mergeChain]), decodes the merged document into a profile, sets its
// Path to path and records where each entry the merge tracks came from,
// before it validates, so that a validation rule that resolves a path (a
// trigger's probe) resolves it against the right level's own directory.
func parse(data []byte, path string, allowMissingScripts bool, file *Unwritten) (*Profile, error) {
	chain, err := loadChain(data, path, file)
	if err != nil {
		return nil, err
	}
	root, err := builtinRootLevel()
	if err != nil {
		return nil, fmt.Errorf("built-in root profile: %w", err)
	}
	chain = append([]chainLevel{root}, chain...)

	merged, origin := mergeChain(chain)

	mergedData, err := yaml.Marshal(merged)
	if err != nil {
		return nil, err
	}
	var p Profile
	dec := yaml.NewDecoder(bytes.NewReader(mergedData))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return nil, err
	}
	p.Path = path
	p.allowMissingScripts = allowMissingScripts
	p.merged = merged
	p.origin = origin
	p.levels = chain
	p.rootRoutes = rootRoutes(chain)
	p.chain = make([]string, len(chain))
	for i, l := range chain {
		p.chain[i] = l.path
	}
	p.readStatusOrder(merged)
	p.applyOrigin()
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

// rootRoutes names, as "type.outcome", each route that the built-in root, the
// first level of chain, declares and no later level writes again.
func rootRoutes(chain []chainLevel) map[string]bool {
	routes := func(level chainLevel) []string {
		var found []string
		items := mappingValue(level.node, "items")
		if items == nil {
			return nil
		}
		for i := 0; i+1 < len(items.Content); i += 2 {
			outcomes := mappingValue(items.Content[i+1], "outcomes")
			if outcomes == nil {
				continue
			}
			for j := 0; j+1 < len(outcomes.Content); j += 2 {
				if mappingValue(outcomes.Content[j+1], "route") != nil {
					found = append(found, items.Content[i].Value+"."+outcomes.Content[j].Value)
				}
			}
		}
		return found
	}
	own := map[string]bool{}
	for _, name := range routes(chain[0]) {
		own[name] = true
	}
	for _, level := range chain[1:] {
		for _, name := range routes(level) {
			delete(own, name)
		}
	}
	return own
}

// readStatusOrder records the declared order of statuses, which a Go map
// does not keep, from the merged document root.
func (p *Profile) readStatusOrder(root *yaml.Node) {
	workflows := mappingValue(root, "workflows")
	if workflows == nil {
		return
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
}

// applyOrigin sets dir on every agent type, trigger, declared action,
// status and transition, from p.origin: the directory of the profile
// file, among an extends chain, that last set that entry, or the
// directory of p.Path if the entry carries no origin (a profile with no
// [Profile.Extends]).
func (p *Profile) applyOrigin() {
	def := profileDir(p.Path)
	dirFor := func(key string) string {
		if o, ok := p.origin[key]; ok {
			return profileDir(o)
		}
		return def
	}
	for name, a := range p.Agents {
		a.dir = dirFor("agents." + name)
		p.Agents[name] = a
	}
	for name, tr := range p.Triggers {
		tr.dir = dirFor("triggers." + name)
		p.Triggers[name] = tr
	}
	for name, act := range p.Actions {
		act.dir = dirFor("actions." + name)
		p.Actions[name] = act
	}
	for wname, w := range p.Workflows {
		if w == nil {
			continue
		}
		for sname, s := range w.Statuses {
			s.dir = dirFor("workflows." + wname + ".statuses." + sname)
			w.Statuses[sname] = s
		}
		for tname, t := range w.Transitions.ByName {
			t.dir = dirFor("workflows." + wname + ".transitions." + tname)
			w.Transitions.ByName[tname] = t
		}
	}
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
	for name := range p.Settings {
		if !SettingNamePattern.MatchString(name) {
			add("settings: name %q must match %s", name, SettingNamePattern)
		}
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
		if a.PromptMode != "" && a.PromptMode != PromptModeReplace {
			add("agents.%s: prompt_mode %q is not known (known: %s)", name, a.PromptMode, PromptModeReplace)
		}
		if a.CompactAt != nil && (*a.CompactAt < 1 || *a.CompactAt > 100) {
			add("agents.%s: compact_at must be a whole number from 1 to 100", name)
		}
		if a.StaleAfter != nil && *a.StaleAfter <= 0 {
			add("agents.%s: stale_after must be a duration above zero, for example 20m", name)
		}
		if a.Questions != "" && !slices.Contains(QuestionsModes, a.Questions) {
			add("agents.%s: questions %q is not known (known: %s)", name, a.Questions, strings.Join(QuestionsModes, ", "))
		}
	}
	if _, ok := p.Agents[ActorCoordinator]; !ok {
		add("agents: %q is mandatory; the built-in root profile declares it, and a profile cannot remove it", ActorCoordinator)
	}
	for _, a := range p.Project.Adopt.Restrict {
		if !p.IsActor(a) {
			add("project.adopt.restrict: %q is not an agent type or a known actor", a)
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
	for name, act := range p.Actions {
		if act.Run == "" {
			add("actions.%s: run is empty", name)
		}
		if slices.Contains(KnownActions, name) {
			add("actions.%s: %q is already a built-in action name; a declared action cannot use it (built-in: %s)", name, name, strings.Join(KnownActions, ", "))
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
	errs = append(errs, p.validateLimits()...)
	errs = append(errs, p.validateItems()...)
	errs = append(errs, p.validateForbiddenCommands()...)
	claimed := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(p.Workflows)) {
		w := p.Workflows[name]
		if w == nil {
			add("workflows.%s: the workflow is empty", name)
			continue
		}
		errs = append(errs, p.validateWorkflow(name, w)...)
		for _, former := range w.Was {
			if _, live := p.Workflows[former]; live {
				add("workflows.%s: was %q, which is also the name of a live workflow", name, former)
			}
			if other, dup := claimed[former]; dup && other != name {
				add("workflows.%s: was %q, which workflow %s also claims as a former name", name, former, other)
			}
			claimed[former] = name
		}
	}
	return errors.Join(errs...)
}

func (p *Profile) validateLimits() []error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(p.Limits)) {
		l := p.Limits[name]
		add := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("limits.%s: "+format, append([]any{name}, args...)...))
		}
		if l.Max < 1 {
			add("max must be a whole number, 1 or more")
		}
		named := 0
		for _, wname := range slices.Sorted(maps.Keys(l.Statuses)) {
			named += len(l.Statuses[wname])
			w := p.Workflows[wname]
			if w == nil {
				add("workflow %q does not exist", wname)
				continue
			}
			for _, sname := range l.Statuses[wname] {
				s, ok := w.Statuses[sname]
				switch {
				case !ok:
					add("status %q does not exist in workflow %s", sname, wname)
				case s.Interrupt != "":
					add("status %q of workflow %s is an interrupt, and a limit cannot name it", sname, wname)
				case s.Final:
					add("status %q of workflow %s is final, and a limit cannot name it", sname, wname)
				}
			}
		}
		if named == 0 {
			add("names no status")
		}
	}
	return errs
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
		for _, name := range s.Shortcuts {
			if !slices.ContainsFunc(w.From(sn), func(t Transition) bool { return t.Name == name }) {
				add("statuses.%s: shortcuts: %q is not a transition from %s", sn, name, sn)
			}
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

	seen := map[[3]string]string{}
	for _, t := range w.AllTransitions() {
		where := fmt.Sprintf("transitions.%s", t.Name)
		if !w.Transitions.Legacy && !transitionNamePattern.MatchString(t.Name) {
			add("%s: a transition name must be lower case, digits or hyphens", where)
		}
		key := [3]string{t.From, t.To, t.On}
		if other, dup := seen[key]; dup {
			add("%s: has the same from, to and trigger as %q", where, other)
		}
		seen[key] = t.Name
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
			} else if path := resolveInDir(trig.dir, trig.Probe); trig.Probe != "" && !p.allowMissingScripts {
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
				add("%s: each validator must set exactly one of approval, blockers, check, repo-check, stacked_on, after", where)
			case v.Approval != "" && v.Approval != ActorHuman:
				add("%s: approval %q is not known (known: human)", where, v.Approval)
			case v.Blockers != "" && v.Blockers != "done":
				add("%s: blockers %q is not known (known: done)", where, v.Blockers)
			case v.RepoCheck != "" && v.RepoCheck != "true":
				add("%s: repo-check %q is not known (known: true)", where, v.RepoCheck)
			case v.StackedOn != "" && v.StackedOn != "branched" && v.StackedOn != "done":
				add("%s: stacked_on %q is not known (known: branched, done)", where, v.StackedOn)
			case v.After != "" && v.After != "done":
				add("%s: after %q is not known (known: done)", where, v.After)
			}
		}
		for i, act := range t.Actions {
			switch decl, declared := p.Actions[act]; {
			case slices.Contains(KnownActions, act):
				// A built-in name; nothing more to check here.
			case declared:
				if path := resolveInDir(decl.dir, decl.Run); decl.Run != "" && !p.allowMissingScripts {
					if _, err := os.Stat(path); err != nil {
						add("%s: action %q script %q does not exist", where, act, path)
					}
				}
			default:
				add("%s: action %q is not known (known: %s)", where, act, strings.Join(p.ActionNames(), ", "))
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

// AdoptRestrict returns who may run `acs adopt`: p's own
// project.adopt.restrict list, or [ActorHuman] alone when the profile
// names none.
func (p *Profile) AdoptRestrict() Actors {
	if len(p.Project.Adopt.Restrict) == 0 {
		return Actors{ActorHuman}
	}
	return p.Project.Adopt.Restrict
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

// CurrentWorkflow returns the live name of the workflow that name stands
// for: name itself if the profile has a workflow with that name, or the
// workflow that lists name in was. ok is false if neither is true.
func (p *Profile) CurrentWorkflow(name string) (current string, ok bool) {
	if _, live := p.Workflows[name]; live {
		return name, true
	}
	for _, live := range slices.Sorted(maps.Keys(p.Workflows)) {
		if w := p.Workflows[live]; w != nil && slices.Contains(w.Was, name) {
			return live, true
		}
	}
	return "", false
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

// AllTransitions returns every transition of w, in the order the profile
// declares them: the sequence for the deprecated list form, or the map's
// key order for the current form.
func (w *Workflow) AllTransitions() []Transition {
	out := make([]Transition, 0, len(w.Transitions.Order))
	for _, name := range w.Transitions.Order {
		out = append(out, w.Transitions.ByName[name])
	}
	return out
}

// From returns the transitions that start at the status from, in the order
// the profile declares them.
func (w *Workflow) From(from string) []Transition {
	var out []Transition
	for _, t := range w.AllTransitions() {
		if t.From == from {
			out = append(out, t)
		}
	}
	return out
}

// TriggeredFrom returns the transitions that start at the status from and
// fire On a trigger, in the priority order [Project.Poll] tries their
// probes: the lowest [Transition.EffectiveOrder] first, then the name.
func (w *Workflow) TriggeredFrom(from string) []Transition {
	var out []Transition
	for _, t := range w.From(from) {
		if t.On != "" {
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if oi, oj := out[i].EffectiveOrder(), out[j].EffectiveOrder(); oi != oj {
			return oi < oj
		}
		return out[i].Name < out[j].Name
	})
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

// ManualFrom returns the candidates a manual move (`acs move`, which names
// a target status, not a transition) chooses among for a move from status
// from to status to: the transitions between them with no On, in the order
// it tries them when more than one shares this from/to pair — by name. A
// triggered transition (On set) is never among them, whatever its restrict
// says: only a poll of the trigger can make that move, by naming it.
// ManualFrom is empty when the workflow's only transition, or transitions,
// between the two statuses fire on a trigger; see [Workflow.TriggeredFrom]
// for those.
func (w *Workflow) ManualFrom(from, to string) []Transition {
	var out []Transition
	for _, t := range w.From(from) {
		if t.To == to && t.On == "" {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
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
// resolved relative to the directory of the profile file that last set that
// agent type, among an extends chain. The default path is agents/name.md;
// [Agent.Prompt] overrides it.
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
	return resolveInDir(a.dir, ref), nil
}

// ActivityPath returns the path of the activity prose file of the status
// named name, resolved relative to the directory of the profile file that
// last set that status, among an extends chain, and whether the path came
// from [Status.Activity] rather than the default, activities/name/SKILL.md.
func (p *Profile) ActivityPath(name string, s Status) (path string, explicit bool) {
	if s.Activity != "" {
		return resolveInDir(s.dir, s.Activity), true
	}
	return resolveInDir(s.dir, filepath.Join("activities", name, "SKILL.md")), false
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

// ProjectScopeAgentNames returns, in sorted order, the names of the agent
// types whose scope is [ScopeProject]: the coordinator, always, and any
// other project-wide agent type the profile declares, such as an
// architect. acs start is the only command that ever spawns one of them.
func (p *Profile) ProjectScopeAgentNames() []string {
	names := make([]string, 0, len(p.Agents))
	for name, a := range p.Agents {
		if a.IsProjectScope() {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// ProjectScopeAgentOrder returns the same names as [Profile.ProjectScopeAgentNames],
// with [ActorCoordinator] moved first: the order the dashboard's header
// shows a project-scope session's own button in, so the coordinator's is
// always leftmost.
func (p *Profile) ProjectScopeAgentOrder() []string {
	names := p.ProjectScopeAgentNames()
	order := make([]string, 0, len(names))
	order = append(order, ActorCoordinator)
	for _, name := range names {
		if name != ActorCoordinator {
			order = append(order, name)
		}
	}
	return order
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

// ActionNames returns every action name a transition's own `actions:`
// list may use, sorted: the built-in names from [KnownActions] plus this
// profile's own declared ones.
func (p *Profile) ActionNames() []string {
	names := make([]string, 0, len(KnownActions)+len(p.Actions))
	names = append(names, KnownActions...)
	for n := range p.Actions {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// LegacyWorkflows returns the names, sorted, of the workflows whose profile
// declares transitions: as the deprecated list rather than the current map
// keyed by name. acs check warns about each one, naming the acs profile
// migrate command that rewrites the file.
func (p *Profile) LegacyWorkflows() []string {
	var names []string
	for name, w := range p.Workflows {
		if w != nil && w.Transitions.Legacy {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// TriggerProbePath returns the resolved path of the probe of the trigger
// named name, relative to the directory of the profile file that last set
// that trigger, among an extends chain. [Profile.Validate] guarantees that
// this succeeds for every trigger that a transition's `on:` names, and, but
// for a profile from [LoadAllowingMissingScripts], that the file exists.
func (p *Profile) TriggerProbePath(name string) (string, error) {
	tr, ok := p.Triggers[name]
	if !ok {
		return "", fmt.Errorf("%q is not a declared trigger (known: %s)", name, strings.Join(p.TriggerNames(), ", "))
	}
	return resolveInDir(tr.dir, tr.Probe), nil
}

// ActionScriptPath returns the resolved path of the script of the
// profile-declared action named name, relative to the directory of the
// profile file that last set that action, among an extends chain.
// [Profile.Validate] guarantees that this succeeds for every declared name
// that a transition's own `actions:` list uses, and, but for a profile from
// [LoadAllowingMissingScripts], that the file exists.
func (p *Profile) ActionScriptPath(name string) (string, error) {
	act, ok := p.Actions[name]
	if !ok {
		return "", fmt.Errorf("%q is not a declared action (known: %s)", name, strings.Join(p.ActionNames(), ", "))
	}
	return resolveInDir(act.dir, act.Run), nil
}

// CheckCommand resolves a check validator's command for execution, dir the
// directory of the profile file that last set the transition the validator
// belongs to (see [Transition.Dir]), among an extends chain. If the first
// word of command names a file, resolved relative to dir the same way
// [Profile.TriggerProbePath] resolves a probe, CheckCommand returns command
// with that word replaced by the resolved path. Otherwise it returns
// command unchanged, for a plain shell command such as "make check".
func (p *Profile) CheckCommand(dir, command string) string {
	first, rest := cutFirstWord(command)
	if first == "" {
		return command
	}
	path := resolveInDir(dir, first)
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

// Chain returns the paths of this profile's extends chain, root-most
// ancestor first, this profile's own [Profile.Path] last. It has that one
// entry for a profile that names no [Profile.Extends].
func (p *Profile) Chain() []string {
	return slices.Clone(p.chain)
}

// Sources returns the paths of the files this profile was loaded from: its
// own file and every extends: parent, root-most first. A profile that
// [Parse] built has none.
func (p *Profile) Sources() []string {
	var out []string
	for _, path := range p.chain {
		if path != "" {
			out = append(out, path)
		}
	}
	return out
}

// Origin returns the path, among [Profile.Chain], of the profile file
// whose own content last set the document entry named by key: a top-level
// scalar ("profile", "description", "harness" or "tracker"),
// "agents.NAME", "resources.NAME", "task_types.NAME", "triggers.NAME",
// "actions.NAME", "workflows.WORKFLOW.statuses.STATUS",
// "workflows.WORKFLOW.statuses.STATUS.shortcuts" or
// "workflows.WORKFLOW.transitions.TRANSITION". The second result is false
// if key names no entry that carries an origin.
func (p *Profile) Origin(key string) (string, bool) {
	v, ok := p.origin[key]
	return v, ok
}

// MergedYAML marshals this profile's merged document — its own content
// merged over its extends chain — as YAML. If origin, each entry that
// [Profile.Origin] tracks carries a trailing comment naming the profile
// file that last set it.
func (p *Profile) MergedYAML(origin bool) ([]byte, error) {
	node := p.merged
	if origin {
		node = annotateOrigin(cloneNode(node), p.origin)
	}
	return yaml.Marshal(node)
}
