// Package board operates one ACS project.
// It folds the event log into the current state, and it applies the workflow
// rules to each change. It also renders the board, and it keeps checkpoints
// of the log in git.
package board

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
	"github.com/ditrytus/acs/internal/version"
)

// Names of the files in a project root.
const (
	ConfigFile = "acs.yaml"
	LogFile    = "BOARD.log"
	BoardFile  = "BOARD.md"
)

// Checkpoint modes of a project.
const (
	CheckpointPush  = "push"
	CheckpointLocal = "local"
	CheckpointOff   = "off"
)

// A Config is the project configuration in [ConfigFile].
type Config struct {
	Name       string `yaml:"name"`
	Prefix     string `yaml:"prefix"`
	Profile    string `yaml:"profile"`
	Workdir    string `yaml:"workdir,omitempty"`
	Worktrees  string `yaml:"worktrees,omitempty"`
	Checkpoint string `yaml:"checkpoint,omitempty"`
	Remote     string `yaml:"remote,omitempty"`

	// Fixture marks the project as a fixture: a scratch board, never
	// checkpointed to a shared remote, that a development build may
	// write to. A development build refuses to write to a project with
	// Fixture false; a release build ignores it. See
	// [Project.checkLiveBoard].
	Fixture bool `yaml:"fixture,omitempty"`

	// Emoji is the one emoji of the project, a fact about the project and
	// not about a workflow, so it lives here rather than in a profile.
	// The dashboard shows it before the name of the project, and the workspace
	// of the project's own sessions starts with it. Empty means that the
	// project has none.
	Emoji string `yaml:"emoji,omitempty"`

	// Otel configures `acs otel`. The standard OTEL_EXPORTER_OTLP_*
	// variables win over it, and it holds no header: a project carries no
	// secret.
	Otel *OtelConfig `yaml:"otel,omitempty"`

	// Relay configures `acs relay`.
	Relay *RelayConfig `yaml:"relay,omitempty"`

	// Repos maps a repository name to its own workdir and worktrees
	// directory, for a project whose work spans more than one repository. A
	// task selects an entry with its own "repo" label ([RepoLabel]); see
	// [Project.ResolveRepo]. A task with no such label, or a project with
	// no Repos at all, uses Workdir/Worktrees above, exactly as before this
	// field existed.
	Repos map[string]RepoConfig `yaml:"repos,omitempty"`

	// Backends holds each backend's own options, by backend name, for
	// example {"cmux": {"group": "ACS"}}. The engine passes a chosen
	// backend its own entry unexamined, except "group" ([Config.GroupName]):
	// any other key is that backend's own business, never the engine's.
	Backends map[string]map[string]string `yaml:"backends,omitempty"`

	// Check is the command that the repo-check validator runs for a task on
	// the project's own repository, when no entry of Repos applies.
	Check CheckCommand `yaml:"check,omitempty"`

	// Settings supplies the values that the profile declares under its own
	// `settings` key. A check, an action and a probe get each one as
	// ACS_SETTING_<NAME>, and a prose file names one as {{setting.NAME}}.
	Settings Settings `yaml:"settings,omitempty"`
}

// A CheckCommand is the `check` key of acs.yaml: a shell command. YAML
// accepts only a string for it; a number or a boolean is refused, because
// `check: true` would otherwise run the command "true".
type CheckCommand string

// UnmarshalYAML accepts a string scalar only.
func (c *CheckCommand) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!str" {
		return fmt.Errorf("line %d: check must be a string", n.Line)
	}
	*c = CheckCommand(n.Value)
	return nil
}

// An OtelConfig is the `otel` key of [Config].
type OtelConfig struct {
	// Endpoint is the base URL of an OTLP/HTTP receiver, used when no
	// OTEL_EXPORTER_OTLP_ENDPOINT or OTEL_EXPORTER_OTLP_TRACES_ENDPOINT
	// variable is set. `acs otel` adds the path /v1/traces.
	Endpoint string `yaml:"endpoint,omitempty"`
	// Logs makes `acs otel` send every event of a task as an OTLP log
	// record too, as `--logs` does. A backend may bill logs apart from
	// traces, so it is off unless set.
	Logs bool `yaml:"logs,omitempty"`
}

// MinRelayInterval is the least interval between the passes of `acs relay`,
// and of `acs wait --poll`: a probe can run real commands, so it must not run
// too often.
const MinRelayInterval = 30 * time.Second

// defaultRelayInterval is the interval of a project that sets none.
const defaultRelayInterval = 90 * time.Second

// A RelayConfig is the `relay` key of [Config].
type RelayConfig struct {
	// Interval is the time from the end of a pass to the start of the next,
	// as a Go duration of [MinRelayInterval] or more. Empty means 90s.
	Interval string `yaml:"interval,omitempty"`
}

// RelayInterval returns the interval between the passes of `acs relay`.
func (c Config) RelayInterval() time.Duration {
	if c.Relay != nil {
		if d, err := time.ParseDuration(c.Relay.Interval); err == nil && d >= MinRelayInterval {
			return d
		}
	}
	return defaultRelayInterval
}

// A RepoConfig is one entry of [Config.Repos]: a repository's own workdir,
// required, and worktrees directory, defaulted the same way
// [Project.WorktreesDir] defaults the project's own: Workdir with
// "-worktrees" appended, next to it. A leading '~' in either field expands
// the same way [Config.Workdir] does.
type RepoConfig struct {
	Workdir   string `yaml:"workdir"`
	Worktrees string `yaml:"worktrees,omitempty"`
	// Check is the command that the repo-check validator runs for a task
	// on this repository.
	Check CheckCommand `yaml:"check,omitempty"`
}

// workdirResolved returns c's own Workdir, resolved against root the same
// way [Config.Workdir] is.
func (c RepoConfig) workdirResolved(root string) string {
	return resolvePath(root, c.Workdir)
}

// worktreesResolved returns c's own Worktrees, resolved against root the
// same way [Project.WorktreesDir] resolves the project's own.
func (c RepoConfig) worktreesResolved(root string) string {
	if c.Worktrees == "" {
		return c.workdirResolved(root) + "-worktrees"
	}
	return resolvePath(root, c.Worktrees)
}

// GroupName resolves the name of the workspace group a session's spawn
// should join, for the backend named backend: the "group" option under
// backends.<backend> in acs.yaml if the project sets one for it (an empty
// value turns grouping off), the project's own name otherwise.
func (c Config) GroupName(backend string) string {
	if opts, ok := c.Backends[backend]; ok {
		if g, ok := opts["group"]; ok {
			return g
		}
	}
	return c.Name
}

// namePattern accepts a name that is also a correct git ref component: a
// dot only between two other characters.
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*(\.[a-z0-9_-]+)*$`)
var prefixPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]*$`)

// Validate returns an error if the configuration is not usable.
func (c Config) Validate() error {
	var errs []error
	if !namePattern.MatchString(c.Name) || strings.HasSuffix(c.Name, ".lock") {
		errs = append(errs, fmt.Errorf("name %q must match %s, because it is part of a git ref", c.Name, namePattern))
	}
	if !prefixPattern.MatchString(c.Prefix) {
		errs = append(errs, fmt.Errorf("prefix %q must match %s", c.Prefix, prefixPattern))
	}
	if c.Profile == "" {
		errs = append(errs, errors.New("profile is empty"))
	}
	if !slices.Contains([]string{"", CheckpointPush, CheckpointLocal, CheckpointOff}, c.Checkpoint) {
		errs = append(errs, fmt.Errorf("checkpoint %q is not known (known: push, local, off)", c.Checkpoint))
	}
	if c.Emoji != "" && !validEmoji(c.Emoji) {
		errs = append(errs, fmt.Errorf("emoji %q must be exactly one emoji", c.Emoji))
	}
	if c.Relay != nil && c.Relay.Interval != "" {
		if d, err := time.ParseDuration(c.Relay.Interval); err != nil || d < MinRelayInterval {
			errs = append(errs, fmt.Errorf("relay.interval %q must be a duration of %s or more", c.Relay.Interval, MinRelayInterval))
		}
	}
	for name, r := range c.Repos {
		if r.Workdir == "" {
			errs = append(errs, fmt.Errorf("repos.%s.workdir is empty", name))
		}
	}
	return errors.Join(errs...)
}

// CheckpointMode returns the checkpoint mode, with push as the default.
func (c Config) CheckpointMode() string {
	if c.Checkpoint == "" {
		return CheckpointPush
	}
	return c.Checkpoint
}

// RemoteName returns the git remote for checkpoints, with `origin` as the
// default.
func (c Config) RemoteName() string {
	if c.Remote == "" {
		return "origin"
	}
	return c.Remote
}

// expandHome expands a leading '~' in path to the home directory of the
// user that runs acs. It expands '~' alone and '~/...'; a '~' anywhere
// else in path is left unchanged. acs.yaml syncs between machines, so
// every path field with a leading '~' must resolve here, when the
// configuration loads on the machine that reads it — no caller expands
// it again. '~user', another user's home directory, is not supported
// and is a validation error.
func expandHome(path string) (string, error) {
	if path == "" || path[0] != '~' {
		return path, nil
	}
	rest := path[1:]
	if rest != "" && rest[0] != '/' {
		return "", fmt.Errorf("%q: another user's home directory (~user) is not supported", path)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if rest == "" {
		return home, nil
	}
	return filepath.Join(home, rest), nil
}

// A Project is one project root with its configuration, profile and log.
type Project struct {
	Root    string
	Config  Config
	Profile *profile.Profile
	Log     *eventlog.Log

	// OnWakeFailed, when set, is called for each session that agent.spawn
	// found and could not wake.
	OnWakeFailed func(WakeFailure)

	// OnSpawnWarning, when set, is called for each session that agent.spawn
	// started with a warning.
	OnSpawnWarning func(SpawnWarning)

	// loadForReload overrides [Load] in the [Reloader] of [Project.Wait], for a test.
	loadForReload func(root string) (*Project, error)

	// kept is nil until [Project.KeepState].
	kept *keptState

	// checkTimeout overrides [defaultCheckTimeout] for a check validator's
	// command. Zero keeps the default; tests set it to run a short time
	// limit.
	checkTimeout time.Duration

	// actionDelay, when set, is a pause that runAction takes before it does
	// an action's own work. Zero (the default) adds no delay; a test sets it
	// to widen the window in which it can observe that the log lock is free
	// while an action runs.
	actionDelay time.Duration

	// onFold, when set, is called at each [Project.fold], for a test.
	onFold func()

	// fromSaved makes each read and each transaction of p start from the saved
	// state, when the state fits the log ([Project.savedToStartFrom]). [Load]
	// sets it; [LoadForCheck] does not, so `acs check` reads the whole log.
	fromSaved bool

	// hookLockTimeout overrides [HookLockTimeout] for [Project.RecordHook].
	// Zero keeps the default; tests set it to run a short time limit.
	hookLockTimeout time.Duration

	// backendByName overrides [Project.resolveBackend]'s lookup of "cmux" and
	// "terminal" to the real backends. Nil (the default) keeps that lookup; a
	// test sets it to make agents.close reach a fake [Backend] instead.
	backendByName func(name string) (Backend, error)

	// wakeConfirmTimeout overrides [WakeConfirmTimeout] for agent.spawn's
	// wake confirmation. Zero keeps the default; tests set it to run a
	// short time limit.
	wakeConfirmTimeout time.Duration

	// spawnBackend overrides [DefaultBackend] for the agent.spawn action.
	// Nil (the default) keeps the real machine choice; a test sets it to
	// make agent.spawn reach a fake [Backend] instead.
	spawnBackend Backend

	// probeTimeout overrides [defaultProbeTimeout] for a trigger's probe
	// command. Zero keeps the default; tests set it to run a short time
	// limit.
	probeTimeout time.Duration

	// getenv overrides [os.Getenv] for [Project.groupPlan]'s own detection
	// of the real caller (ACS_AGENT), independent of the actor a triggered
	// move logs. Nil (the default) reads the real environment; a test sets
	// it to control ACS_AGENT without mutating the process's own.
	getenv func(string) string

	// now overrides [time.Now] for [Project.Wait]'s own settle window and
	// quiet-backlog timing. Nil (the default) reads the real clock; a test
	// sets it to a clock that advances on its own terms, so a scenario that
	// spans minutes runs in milliseconds.
	now func() time.Time

	// processStartTimeFunc overrides [Project.processStartTime]'s own OS
	// lookup of a pid's start time, which [Project.RecordWait] and
	// [Project.waitRecordLive] use to tell a wait record's process apart
	// from an unrelated one that later reused its pid. Nil (the default)
	// reads the real process table ([osProcessStartTime]); a test sets it
	// to a fake table it controls, so a reused pid can be simulated with no
	// real process involved.
	processStartTimeFunc func(pid int) (started time.Time, ok bool, err error)

	// ancestorsFunc overrides [Project.processAncestors]'s own OS walk up
	// the process tree from the calling process. Nil (the default) reads
	// the real process table; a test sets it to a chain it controls.
	ancestorsFunc func() ([]harness.Process, error)

	// processTableFunc overrides [Project.processTable]'s own listing of the
	// running processes. Nil (the default) reads the real process table; a
	// test sets it to a list it controls.
	processTableFunc func() ([]harness.Process, error)

	// resumeConfirmTimeout overrides [ResumeConfirmTimeout]: how long a
	// resumed session has to send its session.started event. Zero (the
	// default) uses the constant.
	resumeConfirmTimeout time.Duration

	// prompts is the prompt cache of [Project.composed].
	prompts promptCache

	// onCompose, when set, is called with the role of each prompt that is
	// built from its files, and not read from the prompt cache.
	onCompose func(role string)
}

// Source returns the CloudEvents source of the events of the project.
func (p *Project) Source() string { return "/acs/" + p.Config.Name }

// WorktreesDir returns the directory where worktree.create makes a task's
// worktree. [Config.Worktrees] names it, already expanded by [expandHome];
// the default is the project's workdir with "-worktrees" appended, beside
// it. Like [Config.Workdir], a relative path resolves against the project
// root.
func (p *Project) WorktreesDir() string {
	if p.Config.Worktrees == "" {
		return p.workdirOrRoot() + "-worktrees"
	}
	return resolvePath(p.Root, p.Config.Worktrees)
}

// BoardPath returns the path of the rendered board.
func (p *Project) BoardPath() string { return filepath.Join(p.Root, BoardFile) }

// FindRoot returns the project root. If dir is not empty, FindRoot examines
// dir and its parents for [ConfigFile]. If dir is empty, the environment
// variable ACS_BOARD names the root. If it is not set, FindRoot examines the
// current directory and its parents.
func FindRoot(dir string, getenv func(string) string) (string, error) {
	if dir == "" {
		if root := getenv("ACS_BOARD"); root != "" {
			return filepath.Abs(root)
		}
		dir = "."
	}
	start := dir
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ConfigFile)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s in %s or its parents; set ACS_BOARD or use -C", ConfigFile, start)
		}
		dir = parent
	}
}

// FindRootOrSession returns the project root for a command. Without dir and
// ACS_BOARD, a harness session that the session index names a board for uses
// that board, with fromIndex true: a task worktree can hold a copy of
// acs.yaml, so a walk up from the current directory is not a safe first
// choice for it. In every other case it returns what [FindRoot] returns, so
// a value from the command line or the environment always comes first.
func FindRootOrSession(dir string, getenv func(string) string) (root string, fromIndex bool, err error) {
	if dir == "" && getenv("ACS_BOARD") == "" {
		if _, session, found := harness.Detect(getenv); found {
			if indexed, ok := indexedBoardRoot(session); ok {
				return indexed, true, nil
			}
		}
	}
	root, err = FindRoot(dir, getenv)
	return root, false, err
}

// Load returns the project at root. Its reads and writes start from the saved
// state, which those of [LoadForCheck] do not.
func Load(root string) (*Project, error) {
	p, err := loadProject(root, profile.Load)
	if err != nil {
		return nil, err
	}
	p.fromSaved = true
	return p, nil
}

// LoadForCheck is [Load] for acs check, which reports each missing script
// itself, with [Project.MissingScripts].
func LoadForCheck(root string) (*Project, error) {
	return loadProject(root, profile.LoadAllowingMissingScripts)
}

func loadProject(root string, loadProfile func(string) (*profile.Profile, error)) (*Project, error) {
	cfg, err := readConfig(root)
	if err != nil {
		return nil, err
	}
	path, err := profile.Resolve(root, cfg.Profile)
	if err != nil {
		return nil, err
	}
	prof, err := loadProfile(path)
	if err != nil {
		return nil, err
	}
	log := eventlog.Open(filepath.Join(root, LogFile))
	if now := fixtureClock(cfg); now != nil {
		log.Now = now
	}
	return &Project{
		Root:    root,
		Config:  cfg,
		Profile: prof,
		Log:     log,
	}, nil
}

// readConfig reads, validates and expands the [ConfigFile] of root.
func readConfig(root string) (Config, error) {
	data, err := os.ReadFile(filepath.Join(root, ConfigFile))
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	cfg, err = cfg.resolved()
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	return cfg, nil
}

// resolved validates c and returns a copy with each leading '~' of a path
// expanded.
func (c Config) resolved() (Config, error) {
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	var err error
	if c.Workdir, err = expandHome(c.Workdir); err != nil {
		return Config{}, fmt.Errorf("workdir: %w", err)
	}
	if c.Worktrees, err = expandHome(c.Worktrees); err != nil {
		return Config{}, fmt.Errorf("worktrees: %w", err)
	}
	c.Repos = maps.Clone(c.Repos)
	for name, r := range c.Repos {
		if r.Workdir, err = expandHome(r.Workdir); err != nil {
			return Config{}, fmt.Errorf("repos.%s.workdir: %w", name, err)
		}
		if r.Worktrees, err = expandHome(r.Worktrees); err != nil {
			return Config{}, fmt.Errorf("repos.%s.worktrees: %w", name, err)
		}
		c.Repos[name] = r
	}
	return c, nil
}

// SourceFiles returns the paths of the files this project was loaded from:
// [ConfigFile] and each file of the profile's extends chain.
func (p *Project) SourceFiles() []string {
	return append([]string{filepath.Join(p.Root, ConfigFile)}, p.Profile.Sources()...)
}

// CheckInit returns the first reason for which [Bootstrap] or [Init] would
// refuse root, of those that it can find with no written file: the
// configuration, the profile, the actor and the guard of a development build.
// It writes nothing. An existing [ConfigFile] takes the place of cfg. ref is
// the library profile that [Bootstrap] gets, or empty.
func CheckInit(root string, cfg Config, ref string, getenv func(string) string) error {
	have, err := readConfig(root)
	if errors.Is(err, os.ErrNotExist) {
		have, err = cfg.resolved()
	}
	if err != nil {
		return err
	}
	path, err := profile.Resolve(root, have.Profile)
	if err != nil {
		return err
	}
	prof, err := initProfile(root, path, ref)
	if err != nil {
		return err
	}
	if _, err := DetectActor(prof, getenv); err != nil {
		return err
	}
	return (&Project{Root: root, Config: have}).checkLiveBoard()
}

// Init makes root a project root. It writes [ConfigFile] if there is no such
// file, adds the board files to the .gitignore file in root, and records the
// project.created event if the log is empty. It finds the actor with
// [DetectActor] and getenv, like each other write. It writes nothing if
// [CheckInit] refuses.
func Init(root string, cfg Config, getenv func(string) string) (*Project, error) {
	if err := CheckInit(root, cfg, "", getenv); err != nil {
		return nil, err
	}
	cfgPath := filepath.Join(root, ConfigFile)
	if _, err := os.Stat(cfgPath); errors.Is(err, os.ErrNotExist) {
		data, err := yaml.Marshal(cfg)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(cfgPath, data, 0o644); err != nil {
			return nil, err
		}
	}
	if err := ensureIgnored(root, append(append([]string{LogFile, BoardFile}, savedStateIgnored...), pushIgnored...)...); err != nil {
		return nil, err
	}
	p, err := Load(root)
	if err != nil {
		return nil, err
	}
	a, err := DetectActor(p.Profile, getenv)
	if err != nil {
		return nil, err
	}
	if err := p.Log.Create(); err != nil {
		return nil, err
	}
	_, err = p.transact(func(s *State) ([]eventlog.Event, error) {
		if s.EventCount() > 0 {
			return nil, nil
		}
		e, err := eventlog.New(TypeProjectCreated, "", ProjectCreated{Name: p.Config.Name, Profile: p.Profile.Name, Version: version.Version})
		if err != nil {
			return nil, err
		}
		e.Source = p.Source()
		e.Actor = a.Name
		e.ActorSession = a.Session
		return []eventlog.Event{e}, nil
	})
	if err != nil {
		return nil, err
	}
	return p, p.Render()
}

// ensureIgnored adds each name to root/.gitignore if the file does not
// contain the name.
func ensureIgnored(root string, names ...string) error {
	path := filepath.Join(root, ".gitignore")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lines := strings.Split(string(data), "\n")
	var add []string
	for _, n := range names {
		if !slices.Contains(lines, n) && !slices.Contains(lines, "/"+n) {
			add = append(add, "/"+n)
		}
	}
	if len(add) == 0 {
		return nil
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	text += strings.Join(add, "\n") + "\n"
	tmp, err := os.CreateTemp(root, ".gitignore.tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(text)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o644)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}
