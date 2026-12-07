package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
	"github.com/ditrytus/acs/internal/version"
)

// commandProject is the project that the running command loaded with
// [load], so that its notices use the same one. keepsState is false for a
// command that runs for a long time, whose state and profile go out of date.
var commandProject struct {
	loaded     *board.Project
	root       string
	keepsState bool
}

func load(dir string) (*board.Project, error) {
	p, err := loadWith(dir, board.Load)
	if err == nil {
		if commandProject.keepsState {
			p.KeepState()
			commandProject.loaded = p
		}
	}
	return p, err
}

func loadWith(dir string, loadRoot func(string) (*board.Project, error)) (*board.Project, error) {
	root, _, err := board.FindRootOrSession(dir, os.Getenv)
	if err != nil {
		return nil, err
	}
	commandProject.root = root
	return loadRoot(root)
}

func loadWithActor(dir string) (*board.Project, board.Actor, error) {
	p, id, err := loadWithIdentity(dir)
	return p, id.Actor, err
}

func loadWithIdentity(dir string) (*board.Project, board.Identity, error) {
	p, err := load(dir)
	if err != nil {
		return nil, board.Identity{}, err
	}
	id, err := board.DetectIdentity(p, os.Getenv)
	return p, id, err
}

// afterWrite renders the board. For a change of state, it also makes a
// checkpoint, and, in the mode push, starts the push of it as a process that
// afterWrite does not wait for. If the checkpoint fails, afterWrite prints a
// warning and starts no push; the change is already in the log.
func afterWrite(p *board.Project, checkpoint bool) error {
	if err := p.Render(); err != nil {
		return err
	}
	mode := p.Config.CheckpointMode()
	if !checkpoint || mode == board.CheckpointOff {
		return nil
	}
	if _, err := p.Checkpoint(context.Background(), false); err != nil {
		fmt.Fprintf(os.Stderr, "acs: warning: %v\n", err)
		return nil
	}
	if mode == board.CheckpointPush {
		if err := p.StartPush(context.Background()); err != nil {
			fmt.Fprintf(os.Stderr, "acs: warning: the push of the checkpoint did not start: %v\n", err)
		}
	}
	return nil
}

// runInit implements `acs init`. With --profile, and no profile.yaml in
// root yet, it first runs [board.Bootstrap]: a project's own profile.yaml,
// extending --profile, and agents/coordinator.md, with the project's facts
// filled in from --workdir and --knowledge, or left as a placeholder `acs
// check` later reports. Either way, cfg.Profile then names that
// profile.yaml, so board.Init only ever loads a file that is already
// there — its own, or one this run just wrote. [board.CheckInit] runs before
// the first write, so a refused init leaves the directory as it was.
//
// With no --profile, cfg.Profile defaults to "profile.yaml" unchanged:
// today's behaviour, for a project that already has a profile file of its
// own.
func runInit(dir string, args []string) error {
	fs := newFlags("init")
	var cfg board.Config
	fs.StringVar(&cfg.Name, "name", "", "project name, part of the checkpoint ref")
	fs.StringVar(&cfg.Prefix, "prefix", "", "prefix of task IDs, for example ACS")
	fs.StringVar(&cfg.Profile, "profile", "", "a library profile, resolved through the profile search path, that a fresh project profile.yaml extends")
	fs.StringVar(&cfg.Workdir, "workdir", "", "directory of the project's code")
	knowledge := fs.String("knowledge", "", "where the project's design notes and decisions live")
	fs.StringVar(&cfg.Worktrees, "worktrees", "", "directory for task worktrees (default: workdir-worktrees)")
	fs.StringVar(&cfg.Checkpoint, "checkpoint", "", "push, local or off (default push)")
	live := fs.Bool("live", false, "a project a development build may still write to, although it carries no fixture: true")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	if dir == "" {
		dir = "."
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if version.Build != version.Release && !*live {
		cfg.Fixture = true
	}

	ref := cfg.Profile
	cfg.Profile = "profile.yaml"
	if ref != "" {
		if err := board.CheckInit(root, cfg, ref, os.Getenv); err != nil {
			return err
		}
		wrote, err := board.Bootstrap(root, ref, cfg.Workdir, *knowledge)
		if err != nil {
			return err
		}
		if wrote {
			fmt.Printf("wrote profile.yaml (extends %s) and agents/coordinator.md\n", ref)
		}
	}

	p, err := board.Init(root, cfg, os.Getenv)
	if err != nil {
		return err
	}
	fmt.Printf("project %s in %s, profile %s\n", p.Config.Name, p.Root, p.Profile.Name)
	if p.Config.Fixture {
		fmt.Println("acs.yaml has fixture: true, so a development build may write to it; use --live for a project that is not a fixture")
	}
	if refs, err := board.ScanPlaceholders(root); err == nil && len(refs) > 0 {
		fmt.Printf("%d placeholder(s) left to fill in; run `acs check` to see them\n", len(refs))
	}
	return nil
}

// runStart implements `acs start TYPE`: the second of the two commands
// that take a project from nothing to a running coordinator. TYPE is an
// agent type of scope project in the merged profile — the coordinator,
// always, or a different one the profile declares, such as an architect.
func runStart(dir string, args []string) error {
	fs := newFlags("start")
	mode := fs.String("permission-mode", "", "permission mode for the session (default "+board.DefaultPermissionMode()+"; known: "+strings.Join(board.PermissionModes(), ", ")+")")
	forceNew := fs.Bool("force-new", false, "start a session although the log shows one is live (for one that hangs)")
	handoff := fs.Duration("handoff-timeout", board.DefaultHandoffTimeout, "how long to wait for the live session's handoff note before it is replaced; 0 asks for none")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if err := exactly(1, pos, "acs start TYPE [--permission-mode MODE] [--force-new] [--handoff-timeout DURATION]"); err != nil {
		return err
	}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	backend, err := board.DefaultBackend()
	if err != nil {
		return err
	}
	p.HandoffTimeout = *handoff
	res, err := p.Start(context.Background(), a, backend, pos[0], *mode, *forceNew)
	if err != nil {
		return err
	}
	verb := "started"
	if res.Resumed {
		verb = "resumed"
	}
	if res.Backend == board.NoneBackendName {
		verb = "not started (ACS_BACKEND=none)"
		if res.Resumed {
			verb = "not resumed (ACS_BACKEND=none)"
		}
	}
	fmt.Printf("%s: %s %s on %s (harness %s)\n", res.Plan.SessionName, verb, res.Ref, res.Backend, res.Plan.Harness)
	if res.Resumed {
		fmt.Fprintf(os.Stderr, "acs start: resumed harness session %s\n", res.SessionID)
	}
	if res.Note != "" {
		fmt.Fprintf(os.Stderr, "acs start: note: %s\n", res.Note)
	}
	if res.Warning != "" {
		fmt.Fprintf(os.Stderr, "acs start: warning: %s\n", res.Warning)
	}
	if !res.Confirmed {
		if res.ConfirmError != nil {
			fmt.Fprintf(os.Stderr, "acs start: warning: could not confirm the session: %v\n", res.ConfirmError)
		} else {
			fmt.Fprintln(os.Stderr, "acs start: warning: could not confirm the session; check it by hand")
		}
	}
	return afterWrite(p, true)
}

func runCreate(dir string, args []string) error {
	fs := newFlags("create")
	var nt board.NewTask
	var blocked, after string
	var priority int
	var label repeated
	fs.StringVar(&nt.Title, "title", "", "task title")
	fs.StringVar(&nt.Type, "type", "", "task type (can be empty if the profile has one task type)")
	fs.StringVar(&nt.ID, "id", "", "task ID (default: the next free ID)")
	fs.StringVar(&blocked, "blocked-by", "", "comma-separated IDs of the tasks that block this task")
	fs.StringVar(&after, "after", "", "comma-separated IDs of the tasks that this task finishes after")
	fs.StringVar(&nt.StackedOn, "stacked-on", "", "ID of the task that this task is stacked on")
	fs.StringVar(&nt.Body, "body", "", "task description")
	fs.IntVar(&priority, "priority", 0, "priority, a number where 1 is first")
	fs.Var(&label, "label", "label NAME=VALUE to set (repeatable)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if nt.Title == "" && len(pos) > 0 {
		nt.Title = strings.Join(pos, " ")
	}
	if err := refuseDash(nt.Body); err != nil {
		return err
	}
	nt.BlockedBy = splitList(blocked)
	nt.After = splitList(after)
	nt.Labels, err = parseLabelPairs(label)
	if err != nil {
		return err
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "priority" {
			nt.Priority = &priority
		}
	})
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	t, err := p.CreateTask(a, nt)
	if err != nil {
		return err
	}
	fmt.Printf("%s %s (%s)\n", t.ID, t.Title, t.Status)
	return afterWrite(p, true)
}

// parseLabelPairs parses each "NAME=VALUE" of pairs into a map. A pair with
// no "=" is an error naming the flag that built pairs.
func parseLabelPairs(pairs []string) (map[string]string, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	labels := make(map[string]string, len(pairs))
	for _, pair := range pairs {
		name, value, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, fmt.Errorf("--label %q: want NAME=VALUE", pair)
		}
		labels[name] = value
	}
	return labels, nil
}

// repeated is a flag.Value that appends each occurrence of the flag, so
// that a flag, for example --add-blocker, can take more than one value.
type repeated []string

func (r *repeated) String() string { return strings.Join(*r, ",") }

func (r *repeated) Set(v string) error {
	*r = append(*r, v)
	return nil
}

func runEdit(dir string, args []string) error {
	fs := newFlags("edit")
	var e board.Edit
	var body, bodyFile, blockedBy, after, stackedOn, priority string
	var addBlockers, removeBlockers, addAfter, removeAfter, label, unlabel repeated
	fs.StringVar(&e.Title, "title", "", "new title")
	fs.StringVar(&body, "body", "", "new body")
	fs.StringVar(&bodyFile, "body-file", "", "file with the new body")
	fs.StringVar(&blockedBy, "blocked-by", "", "comma-separated IDs that replace the blocker list (empty clears it)")
	fs.Var(&addBlockers, "add-blocker", "ID to add to the blocker list (repeatable)")
	fs.Var(&removeBlockers, "remove-blocker", "ID to remove from the blocker list (repeatable)")
	fs.StringVar(&after, "after", "", "comma-separated IDs that replace the after list (empty clears it)")
	fs.Var(&addAfter, "add-after", "ID to add to the after list (repeatable)")
	fs.Var(&removeAfter, "remove-after", "ID to remove from the after list (repeatable)")
	fs.StringVar(&stackedOn, "stacked-on", "", "ID of the task that this task is stacked on")
	unstack := fs.Bool("unstack", false, "remove the base task")
	fs.StringVar(&priority, "priority", "", "priority, a number where 1 is first ('none' clears it)")
	fs.Var(&label, "label", "label NAME=VALUE to set (repeatable)")
	fs.Var(&unlabel, "unlabel", "label NAME to remove (repeatable)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if err := exactly(1, pos, "acs edit ID [--title T] [--body B | --body-file F] [--blocked-by IDS | --add-blocker ID | --remove-blocker ID] [--after IDS | --add-after ID | --remove-after ID] [--stacked-on ID | --unstack] [--priority N] [--label NAME=VALUE] [--unlabel NAME]"); err != nil {
		return err
	}
	e.ID = pos[0]
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	e.SetTitle = given["title"]
	if given["body"] && given["body-file"] {
		return errors.New("give --body or --body-file, not both")
	}
	switch {
	case given["body"]:
		if err := refuseDash(body); err != nil {
			return err
		}
		e.Body, e.SetBody = body, true
	case given["body-file"]:
		data, err := os.ReadFile(bodyFile)
		if err != nil {
			return err
		}
		e.Body, e.SetBody = string(data), true
	}
	if given["blocked-by"] && (len(addBlockers) > 0 || len(removeBlockers) > 0) {
		return errors.New("give --blocked-by, or --add-blocker or --remove-blocker, not both")
	}
	if given["blocked-by"] {
		e.BlockedBy, e.SetBlockedBy = splitList(blockedBy), true
	}
	e.AddBlockedBy = addBlockers
	e.RemoveBlockedBy = removeBlockers
	if given["after"] && (len(addAfter) > 0 || len(removeAfter) > 0) {
		return errors.New("give --after, or --add-after or --remove-after, not both")
	}
	if given["after"] {
		e.After, e.SetAfter = splitList(after), true
	}
	e.AddAfter = addAfter
	e.RemoveAfter = removeAfter
	if given["stacked-on"] && *unstack {
		return errors.New("give --stacked-on or --unstack, not both")
	}
	if given["stacked-on"] && stackedOn == "" {
		return errors.New("--stacked-on needs a task ID; use --unstack to remove the base")
	}
	if given["stacked-on"] || *unstack {
		e.StackedOn, e.SetStackedOn = stackedOn, true
	}
	if given["priority"] {
		e.SetPriority = true
		if priority != "none" {
			n, err := strconv.Atoi(priority)
			if err != nil {
				return fmt.Errorf("--priority: %q is not a number or \"none\"", priority)
			}
			e.Priority = &n
		}
	}
	e.Label, err = parseLabelPairs(label)
	if err != nil {
		return err
	}
	e.Unlabel = unlabel

	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	t, err := p.EditTask(a, e)
	if err != nil {
		return err
	}
	fmt.Printf("%s: edited\n", t.ID)
	return afterWrite(p, true)
}

func runList(dir string, args []string) error {
	fs := newFlags("list")
	var output string
	fs.StringVar(&output, "o", "", "output format: table (default), yaml, json, csv or mermaid")
	fs.StringVar(&output, "output", "", "same as -o")
	full := fs.Bool("full", false, "yaml and json only: also include each task's body and history")
	all := fs.Bool("all", false, "mermaid only: also show tasks whose category is done")
	onlyStale := fs.Bool("stale", false, "list only the stale tasks (silent past their owner's stale_after, session idle or gone); a table prints the stale line of each")
	var where, label repeated
	fs.Var(&where, "where", "filter: KEY=VALUE, KEY!=VALUE or KEY~TEXT (contains); repeatable (AND), a comma in VALUE means OR")
	fs.Var(&label, "label", "filter: NAME=VALUE (that value) or NAME (any value); repeatable (AND)")
	var status, owner, typ string
	fs.StringVar(&status, "status", "", "same as --where status=VALUE")
	fs.StringVar(&owner, "owner", "", "same as --where owner=VALUE")
	fs.StringVar(&typ, "type", "", "same as --where type=VALUE")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	format, err := parseFormat(output, "table", "yaml", "json", "csv", "mermaid")
	if err != nil {
		return err
	}
	filters, err := parseWhereFlags(where, status, owner, typ)
	if err != nil {
		return err
	}
	labelFilters := make([]board.LabelFilter, 0, len(label))
	for _, raw := range label {
		f, err := board.ParseLabelFilter(raw)
		if err != nil {
			return err
		}
		labelFilters = append(labelFilters, f)
	}

	p, err := load(dir)
	if err != nil {
		return err
	}
	defer p.TraceEventAsks()
	s, err := p.State()
	if err != nil {
		return err
	}
	a, _, aerr := board.DetectActorOrRecord(p, os.Getenv)
	var actor *board.Actor
	if aerr == nil {
		actor = &a
	}
	staleLines := map[string]board.StaleView{}
	if *onlyStale {
		now := p.Log.Now()
		stale, _ := p.Stale(s, now)
		// A task with background work or a scheduled prompt is not stale, so
		// only the table lists it, on its own "background:" line.
		if format == "table" {
			stale = append(stale, p.Background(s, now)...)
		}
		for _, sv := range stale {
			staleLines[sv.Task] = sv
		}
	}
	view := p.TaskViewWithoutHistory
	if *full {
		view = p.TaskView
	}
	views := make([]board.TaskView, 0, len(s.Order))
	for _, id := range s.Order {
		if _, ok := staleLines[id]; *onlyStale && !ok {
			continue
		}
		v, err := view(s, s.Tasks[id], actor)
		if err != nil {
			return err
		}
		ok, err := board.MatchesAllWhere(filters, v)
		if err != nil {
			return err
		}
		if !ok || !board.MatchesAllLabels(labelFilters, v) {
			continue
		}
		if !*full {
			v.Body = ""
		}
		views = append(views, v)
	}

	if format == "table" {
		if len(views) == 0 {
			fmt.Println("no tasks match")
			return nil
		}
		board.SortTaskViewsForList(views)
		if *onlyStale {
			// The silent tasks come first.
			for _, background := range []bool{false, true} {
				for _, v := range views {
					if line := staleLines[v.ID]; line.HasBackground() == background {
						fmt.Println(line)
					}
				}
			}
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		for _, v := range views {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", v.ID, board.PriorityLabel(v.Priority), v.Status, v.Title)
		}
		return tw.Flush()
	}
	if format == "csv" {
		return writeListCSV(os.Stdout, views)
	}
	if format == "mermaid" {
		waitingOn := map[string]string{}
		for id, t := range s.Tasks {
			if t.WaitingOn != "" {
				waitingOn[id] = t.WaitingOn
			}
		}
		return writeListMermaid(os.Stdout, views, waitingOn, *all)
	}
	return writeStructured(os.Stdout, format, views)
}

// parseWhereFlags parses `acs list`'s --where clauses, plus its --status,
// --owner and --type shortcuts (each the same as --where KEY=VALUE),
// into the filters that every clause must match (AND).
func parseWhereFlags(where []string, status, owner, typ string) ([]board.WhereFilter, error) {
	clauses := append([]string(nil), where...)
	for _, kv := range [...][2]string{{"status", status}, {"owner", owner}, {"type", typ}} {
		if kv[1] != "" {
			clauses = append(clauses, kv[0]+"="+kv[1])
		}
	}
	filters := make([]board.WhereFilter, 0, len(clauses))
	for _, c := range clauses {
		f, err := board.ParseWhere(c)
		if err != nil {
			return nil, err
		}
		filters = append(filters, f)
	}
	return filters, nil
}

func runShow(dir string, args []string) error {
	fs := newFlags("show")
	var output string
	fs.StringVar(&output, "o", "", "output format: text (default), yaml or json")
	fs.StringVar(&output, "output", "", "same as -o")
	full := fs.Bool("history-full", false, "print the old and the new value of each field an edit changed, including the full old body")
	var sectionsFlag string
	fs.StringVar(&sectionsFlag, "sections", "", "sections to print, in order, or -NAME to remove one from the default: "+strings.Join(showSections, ", "))
	var colorFlag string
	fs.StringVar(&colorFlag, "color", "", "color the text output: auto (default), always or never")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	const usage = "acs show [ID] [-o text|yaml|json] [--history-full] [--sections LIST] [--color auto|always|never]"
	if len(pos) > 1 {
		return errors.New("usage: " + usage)
	}
	format, err := parseFormat(output, "text", "yaml", "json")
	if err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	identity, aerr := board.DetectIdentity(p, os.Getenv)
	a := identity.Actor
	taskID := identity.Task
	if len(pos) == 1 {
		taskID = pos[0]
	}
	if taskID == "" {
		return errors.New("usage: " + usage + "; with no ID, ACS_TASK or the session's record names the task")
	}
	s, err := p.State()
	if err != nil {
		return err
	}
	t, err := s.Task(taskID)
	if err != nil {
		return err
	}
	describe := board.Describe
	if *full {
		describe = board.DescribeFull
	}
	if format != "text" {
		var actor *board.Actor
		if aerr == nil {
			actor = &a
		}
		v, err := p.TaskView(s, t, actor)
		if err != nil {
			return err
		}
		p.MarkGoneProcesses(v.Sessions)
		events, err := t.Events()
		if err != nil {
			return err
		}
		for i := range v.History {
			v.History[i].Summary = describe(events[i])
		}
		if sectionsFlag == "" {
			return writeStructured(os.Stdout, format, v)
		}
		sections, err := resolveSections(sectionsFlag, showSections)
		if err != nil {
			return err
		}
		filtered, err := filterView(v, sections)
		if err != nil {
			return err
		}
		return writeStructured(os.Stdout, format, filtered)
	}

	terminal := isTerminalFunc(os.Stdout)
	var cfg userConfig
	if terminal {
		if cfg, err = loadUserConfig(); err != nil {
			return err
		}
	}
	defaultSections := showSections
	if len(cfg.Show.Sections) > 0 {
		defaultSections = cfg.Show.Sections
	}
	sections, err := resolveSections(sectionsFlag, defaultSections)
	if err != nil {
		return err
	}
	_, noColor := os.LookupEnv("NO_COLOR")
	colorOn, err := resolveColor(colorFlag, cfg.Show.Color, terminal, noColor)
	if err != nil {
		return err
	}
	return renderShowText(os.Stdout, p, s, t, a, aerr, describe, sections, painter(colorOn))
}

// assumptionState is the state of an assumption, for one line of `acs show`'s
// history.
func assumptionState(a *board.Assumption) string {
	if a == nil {
		return board.AssumptionOpen
	}
	switch state := a.State(); state {
	case board.AssumptionAcked:
		return "acked"
	default:
		return state
	}
}

func runPrompt(dir string, args []string) error {
	const usage = "acs prompt ID | acs prompt --role TYPE [--status S] [--task ID] | acs prompt --diff | acs prompt --ack"
	fs := newFlags("prompt")
	role := fs.String("role", "", "print the composed prompt for this agent type or the coordinator, instead of a task's owner")
	status := fs.String("status", "", "with --role, limit the generated entries to this status, as a preview")
	task := fs.String("task", "", "with --role, compose the prompt for this task, so that a condition in the prose sees its facts")
	diff := fs.Bool("diff", false, "show what changed in this session's own prompt, grouped by part, since it started or was last acknowledged")
	ack := fs.Bool("ack", false, "record that this session has read its prompt's latest change")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}

	p, err := load(dir)
	if err != nil {
		return err
	}

	if *diff || *ack {
		if *diff && *ack {
			return errors.New("usage: --diff and --ack are exclusive: " + usage)
		}
		if *role != "" || *status != "" || *task != "" {
			return errors.New("usage: --diff and --ack take no --role, --status or --task: " + usage)
		}
		if err := exactly(0, pos, usage); err != nil {
			return err
		}
		if *diff {
			out, err := p.PromptDiff(os.Getenv)
			if err != nil {
				return err
			}
			if out == "" {
				fmt.Println("your prompt has not changed.")
				return nil
			}
			fmt.Print(out)
			return nil
		}
		a, _, err := board.DetectActorOrRecord(p, os.Getenv)
		if err != nil {
			return err
		}
		acked, err := p.PromptAck(a, os.Getenv)
		if err != nil {
			return err
		}
		if !acked {
			fmt.Println("your prompt has not changed; nothing to acknowledge.")
			return nil
		}
		fmt.Println("acknowledged: your prompt's reference is now the version composed just now.")
		return nil
	}

	if *role != "" {
		if err := exactly(0, pos, usage); err != nil {
			return err
		}
		var t *board.Task
		if *task != "" {
			s, err := p.State()
			if err != nil {
				return err
			}
			if t, err = s.Task(*task); err != nil {
				return err
			}
		}
		c, err := p.ComposePrompt(*role, *status, t)
		if err != nil {
			return err
		}
		fmt.Print(c.Text)
		return nil
	}
	if *status != "" {
		return errors.New("usage: --status needs --role: " + usage)
	}
	if *task != "" {
		return errors.New("usage: --task needs --role: " + usage)
	}
	if err := exactly(1, pos, usage); err != nil {
		return err
	}
	s, err := p.State()
	if err != nil {
		return err
	}
	t, err := s.Task(pos[0])
	if err != nil {
		return err
	}
	pr, err := p.Prompt(t)
	if err != nil {
		return err
	}
	fmt.Print(pr.Text)
	return nil
}

func runSpawn(dir string, args []string) error {
	fs := newFlags("spawn")
	cwd := fs.String("cwd", "", "the directory to start the session in (default: the owner's own cwd mode decides it)")
	mode := fs.String("permission-mode", "", "permission mode for the session (default "+board.DefaultPermissionMode()+"; known: "+strings.Join(board.PermissionModes(), ", ")+")")
	forceNew := fs.Bool("force-new", false, "start a session although the log shows one is live (humans only, for a session that hangs)")
	handoff := fs.Duration("handoff-timeout", board.DefaultHandoffTimeout, "how long to wait for the live session's handoff note before it is replaced; 0 asks for none")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if err := exactly(1, pos, "acs spawn ID [--cwd DIR] [--permission-mode MODE] [--force-new] [--handoff-timeout DURATION]"); err != nil {
		return err
	}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	s, err := p.State()
	if err != nil {
		return err
	}
	t, err := s.Task(pos[0])
	if err != nil {
		return err
	}
	spawnCwd, err := p.SpawnCwd(t, t.Status, *cwd)
	if err != nil {
		return err
	}
	backend, err := board.DefaultBackend()
	if err != nil {
		return err
	}
	p.HandoffTimeout = *handoff
	res, err := p.Spawn(context.Background(), a, backend, t, spawnCwd, *mode, *forceNew)
	if err != nil {
		return err
	}
	if res.Reused {
		fmt.Printf("%s: reused %s on %s (harness %s); alive", res.Plan.SessionName, res.Ref, res.Backend, res.Plan.Harness)
		if res.Reason != "" {
			fmt.Printf(" (%s)", res.Reason)
		}
		fmt.Println()
		return nil
	}
	verb := res.Outcome()
	if res.Backend == board.NoneBackendName {
		verb = "not started (ACS_BACKEND=none)"
	}
	if res.Restarted && res.Reason != "" {
		verb += " (" + res.Reason + ")"
	}
	fmt.Printf("%s: %s %s on %s (harness %s, %s)\n", res.Plan.SessionName, verb, res.Ref, res.Backend, res.Plan.Harness, res.Plan.Cwd)
	if res.Note != "" {
		fmt.Fprintf(os.Stderr, "acs spawn: note: %s\n", res.Note)
	}
	if res.Warning != "" {
		fmt.Fprintf(os.Stderr, "acs spawn: warning: %s\n", res.Warning)
	}
	if !res.Confirmed {
		if res.ConfirmError != nil {
			fmt.Fprintf(os.Stderr, "acs spawn: warning: could not confirm the session: %v\n", res.ConfirmError)
		} else {
			fmt.Fprintln(os.Stderr, "acs spawn: warning: could not confirm the session; check it by hand")
		}
	}
	return afterWrite(p, true)
}

func runMove(dir string, args []string) error {
	fs := newFlags("move")
	var m board.Move
	fs.StringVar(&m.Note, "note", "", "note to record with the transition")
	fs.BoolVar(&m.Force, "force", false, "skip the conditions and the checks; the actions still run (humans only)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if err := exactly(2, pos, "acs move ID STATUS [--note TEXT] [--force]"); err != nil {
		return err
	}
	if err := refuseDash(m.Note); err != nil {
		return err
	}
	m.ID, m.To = pos[0], pos[1]
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	before, err := p.State()
	if err != nil {
		return err
	}
	from := ""
	if t, ok := before.Tasks[m.ID]; ok {
		from = t.Status
	}
	printSpawnProblems := collectSpawnProblems(p)
	t, err := p.MoveTask(a, m)
	if err != nil {
		return err
	}
	fmt.Printf("%s: %s -> %s\n", t.ID, from, t.Status)
	printSpawnProblems()
	return afterWrite(p, true)
}

// textFileFlag registers --file on fs and returns where the flag's value
// lands.
func textFileFlag(fs *flag.FlagSet) *string {
	return fs.String("file", "", "file with the text, in place of TEXT ('-' reads standard input)")
}

// textOrFile returns the text of a command that takes it as TEXT words or,
// with file set, from that file — "-" for standard input — with its
// newlines kept. Giving both is an error, and so is a text that [refuseDash]
// refuses: the error then says how to read standard input.
func textOrFile(file string, words []string) (string, error) {
	text := strings.Join(words, " ")
	if file != "" {
		if len(words) > 0 {
			return "", errors.New("give TEXT or --file, not both")
		}
		var data []byte
		var err error
		if file == "-" {
			data, err = io.ReadAll(os.Stdin)
		} else {
			data, err = os.ReadFile(file)
		}
		if err != nil {
			return "", err
		}
		text = string(data)
	}
	if err := refuseDash(text); err != nil {
		return "", fmt.Errorf("%w: to read standard input, write --file -", err)
	}
	return text, nil
}

// refuseDash returns an error when text is only "-", with white space around
// it not counted. Each command applies it to the free text that it records from
// TEXT, --file, --note or --body, but not to a title or to the content of a
// --body-file. The error names no flag, because some of these commands have no
// --file.
func refuseDash(text string) error {
	if strings.TrimSpace(text) == "-" {
		return errors.New(`the text is "-"`)
	}
	return nil
}

// recordText is textOrFile for a note, an assumption and a question, which
// also refuse a text that is the lone path of a file.
func recordText(file string, words []string) (string, error) {
	text, err := textOrFile(file, words)
	if err != nil {
		return "", err
	}
	if isPathOfFile(text) {
		return "", errors.New("the text is the path of a file: to record the file's content, write --file PATH")
	}
	return text, nil
}

// isPathOfFile reports whether text is one word that starts with "/", "./" or
// "~/" and names a file that exists.
func isPathOfFile(text string) bool {
	words := strings.Fields(text)
	if len(words) != 1 {
		return false
	}
	path := words[0]
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		path = filepath.Join(home, rest)
	} else if !strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "./") {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func runAsk(dir string, args []string) error {
	fs := newFlags("ask")
	var blockedBy string
	fs.StringVar(&blockedBy, "blocked-by", "", "ID of the task that this task waits for")
	file := textFileFlag(fs)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 1 {
		return errors.New("usage: acs ask ID [--blocked-by OTHER-ID] [--file F] [TEXT]")
	}
	text, err := recordText(*file, pos[1:])
	if err != nil {
		return err
	}
	ak := board.Ask{ID: pos[0], Text: text, BlockedBy: blockedBy}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	t, err := p.AskTask(a, ak)
	if err != nil {
		return err
	}
	fmt.Printf("%s: %s -> %s\n", t.ID, t.ReturnTo, t.Status)
	return afterWrite(p, true)
}

func runAnswer(dir string, args []string) error {
	fs := newFlags("answer")
	file := textFileFlag(fs)
	var question int
	fs.Func("question", "refuse the answer unless the open question is the one asked by event `N`", func(v string) error {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return errors.New("want the sequence number of the event that asked")
		}
		question = n
		return nil
	})
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 1 || (*file == "" && len(pos) < 2) {
		return errors.New("usage: acs answer ID [--question N] [--file F] TEXT")
	}
	text, err := textOrFile(*file, pos[1:])
	if err != nil {
		return err
	}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	before, err := p.State()
	if err != nil {
		return err
	}
	id := pos[0]
	from := ""
	if t, ok := before.Tasks[id]; ok {
		from = t.Status
	}
	printSpawnProblems := collectSpawnProblems(p)
	t, err := p.AnswerTask(a, board.Answer{ID: id, Text: text, Question: question})
	if err != nil {
		return err
	}
	if t.Deferred == nil {
		fmt.Printf("%s: %s -> %s\n", t.ID, from, t.Status)
	} else {
		after, err := p.State()
		if err != nil {
			return err
		}
		fmt.Printf("%s: answer recorded; %s\n", t.ID, p.ReturnDeferredText(after, t))
	}
	printSpawnProblems()
	return afterWrite(p, true)
}

// collectSpawnProblems notes each wake of p that fails and each session that
// starts with a warning from now on, and returns the call that prints them.
func collectSpawnProblems(p *board.Project) (printAll func()) {
	var failed []board.WakeFailure
	var warned []board.SpawnWarning
	p.OnWakeFailed = func(f board.WakeFailure) { failed = append(failed, f) }
	p.OnSpawnWarning = func(w board.SpawnWarning) { warned = append(warned, w) }
	return func() {
		for _, w := range warned {
			fmt.Printf("%s: warning: %s; the %s's session (%s) started\n", w.Task, w.Warning, w.Agent, w.Ref)
		}
		for _, f := range failed {
			fmt.Printf("%s: wake failed: %s; send the %s's session (%s) a pointer\n", f.Task, f.Error, f.Agent, f.Ref)
		}
	}
}

func runNote(dir string, args []string) error {
	fs := newFlags("note")
	file := textFileFlag(fs)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 1 || (*file == "" && len(pos) < 2) {
		return errors.New("usage: acs note ID [--file F] TEXT")
	}
	text, err := recordText(*file, pos[1:])
	if err != nil {
		return err
	}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	if err := p.NoteTask(a, pos[0], text); err != nil {
		return err
	}
	return afterWrite(p, false)
}

func runAssume(dir string, args []string) error {
	fs := newFlags("assume")
	file := textFileFlag(fs)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 1 || (*file == "" && len(pos) < 2) {
		return errors.New("usage: acs assume ID [--file F] TEXT")
	}
	text, err := recordText(*file, pos[1:])
	if err != nil {
		return err
	}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	if err := p.AssumeTask(a, pos[0], text); err != nil {
		return err
	}
	return afterWrite(p, false)
}

func runAck(dir string, args []string) error {
	pos, err := parse(newFlags("ack"), args)
	if err != nil {
		return err
	}
	if len(pos) < 1 {
		return errors.New("usage: acs ack ID [SEQ...]")
	}
	seqs, err := parseSeqs(pos[1:])
	if err != nil {
		return err
	}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	if err := p.AckTask(a, pos[0], seqs); err != nil {
		return err
	}
	fmt.Printf("%s: acknowledged by %s\n", pos[0], a)
	return afterWrite(p, false)
}

func runReject(dir string, args []string) error {
	fs := newFlags("reject")
	file := textFileFlag(fs)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 2 || (*file == "" && len(pos) < 3) {
		return errors.New("usage: acs reject ID SEQ [--file F] NOTE")
	}
	text, err := textOrFile(*file, pos[2:])
	if err != nil {
		return err
	}
	seqs, err := parseSeqs(pos[1:2])
	if err != nil {
		return err
	}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	if err := p.RejectAssumption(a, pos[0], seqs[0], text); err != nil {
		return err
	}
	fmt.Printf("%s: assumption #%d rejected by %s\n", pos[0], seqs[0], a)
	return afterWrite(p, false)
}

func runWithdraw(dir string, args []string) error {
	fs := newFlags("withdraw")
	file := textFileFlag(fs)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 2 || (*file == "" && len(pos) < 3) {
		return errors.New("usage: acs withdraw ID SEQ [--file F] NOTE")
	}
	text, err := textOrFile(*file, pos[2:])
	if err != nil {
		return err
	}
	seqs, err := parseSeqs(pos[1:2])
	if err != nil {
		return err
	}
	p, id, err := loadWithIdentity(dir)
	if err != nil {
		return err
	}
	a := id.Actor
	if err := p.WithdrawAssumption(a, id.Task, pos[0], seqs[0], text); err != nil {
		return err
	}
	fmt.Printf("%s: assumption #%d withdrawn by %s\n", pos[0], seqs[0], a)
	return afterWrite(p, false)
}

// parseSeqs converts each word to a sequence number.
func parseSeqs(words []string) ([]int, error) {
	seqs := make([]int, len(words))
	for i, w := range words {
		n, err := strconv.Atoi(w)
		if err != nil {
			return nil, fmt.Errorf("%q is not a sequence number", w)
		}
		seqs[i] = n
	}
	return seqs, nil
}

func runLink(dir string, args []string) error {
	pos, err := parse(newFlags("link"), args)
	if err != nil {
		return err
	}
	if err := exactly(3, pos, "acs link ID KIND URL"); err != nil {
		return err
	}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	if err := p.LinkTask(a, pos[0], pos[1], pos[2]); err != nil {
		return err
	}
	fmt.Printf("%s: linked %s %s\n", pos[0], pos[1], pos[2])
	return afterWrite(p, false)
}

func runApprove(dir string, args []string) error {
	fs := newFlags("approve")
	var note string
	fs.StringVar(&note, "note", "", "note to record with the approval")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if err := exactly(1, pos, "acs approve ID [--note TEXT]"); err != nil {
		return err
	}
	if err := refuseDash(note); err != nil {
		return err
	}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	if err := p.ApproveTask(a, pos[0], note); err != nil {
		return err
	}
	fmt.Printf("%s: approved by %s\n", pos[0], a)
	return afterWrite(p, false)
}

func runRender(dir string, args []string) error {
	if err := parseNone(newFlags("render"), args); err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	if err := p.Render(); err != nil {
		return err
	}
	fmt.Println(p.BoardPath())
	return nil
}

func runCheckpoint(dir string, args []string) error {
	fs := newFlags("checkpoint")
	push := fs.Bool("push", true, "push the ref to the remote; use --push=false to keep it local")
	pushOnly := fs.Bool("push-only", false, "do not make a checkpoint: push the ref that exists, and record the result")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	if *pushOnly && !*push {
		return errors.New("usage: --push-only pushes; it cannot be used with --push=false")
	}
	if *pushOnly {
		commit, err := p.PushCheckpoint(context.Background())
		if err != nil {
			return err
		}
		fmt.Printf("%s %s: pushed to %s\n", p.CheckpointRef(), commit, p.Config.RemoteName())
		return nil
	}
	res, err := p.Checkpoint(context.Background(), *push)
	if err != nil {
		return err
	}
	state := "new"
	if res.Unchanged {
		state = "unchanged"
	}
	pushed := "not pushed"
	if res.Pushed {
		pushed = "pushed to " + p.Config.RemoteName()
	}
	fmt.Printf("%s %s: %d events, %s, %s\n", p.CheckpointRef(), res.Commit, res.Events, state, pushed)
	return nil
}

func runRestore(dir string, args []string) error {
	if err := parseNone(newFlags("restore"), args); err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	res, err := p.Restore(context.Background())
	if err != nil {
		return err
	}
	if res.LocalAhead {
		fmt.Printf("the local log is ahead of the checkpoint (%d events); nothing changed\n", res.Events)
		return nil
	}
	fmt.Printf("restored %d events from %s\n", res.Events, p.CheckpointRef())
	return nil
}

func runLog(dir string, args []string) error {
	fs := newFlags("log")
	n := fs.Int("n", 20, "number of events")
	sinceFlag := fs.String("since", "", "only events at or after `TIME`: a date, 2006-01-02, or an RFC 3339 time")
	untilFlag := fs.String("until", "", "only events before `TIME`: a date, 2006-01-02, or an RFC 3339 time")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	if *n < 0 {
		return errors.New("-n must be 0 or more")
	}
	limited := false
	fs.Visit(func(f *flag.Flag) { limited = limited || f.Name == "n" })
	var since, until time.Time
	var err error
	if *sinceFlag != "" {
		if since, err = parseLogTime("--since", *sinceFlag); err != nil {
			return err
		}
	}
	if *untilFlag != "" {
		if until, err = parseLogTime("--until", *untilFlag); err != nil {
			return err
		}
	}
	if !since.IsZero() && !until.IsZero() && !until.After(since) {
		return errors.New("--until must be after --since")
	}
	windowed := !since.IsZero() || !until.IsZero()
	p, err := load(dir)
	if err != nil {
		return err
	}
	events, err := p.Log.ReadAll()
	if err != nil {
		return err
	}
	if windowed {
		kept := events[:0:0]
		for _, e := range events {
			if (since.IsZero() || !e.Time.Before(since)) && (until.IsZero() || e.Time.Before(until)) {
				kept = append(kept, e)
			}
		}
		events = kept
	}
	if limited || !windowed {
		events = events[max(0, len(events)-*n):]
	}
	for _, e := range events {
		fmt.Println(board.Describe(e))
	}
	return nil
}

// parseLogTime reads a time for a log window: a date, which is midnight
// UTC, or an RFC 3339 timestamp.
func parseLogTime(flagName, s string) (time.Time, error) {
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("%s: %q is not a time; write a date, 2026-11-16 (midnight UTC), or an RFC 3339 time, 2026-11-16T12:00:00Z", flagName, s)
}

func runPoll(dir string, args []string) error {
	fs := newFlags("poll")
	last := fs.Bool("last", false, "print the record of the last polling pass and run no probe")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	if *last {
		return printLastPoll(p)
	}
	res, err := p.Poll()
	if err != nil && !errors.Is(err, board.ErrInterrupted) {
		return err
	}
	for _, m := range res.Moved {
		fmt.Println(m)
	}
	for _, h := range res.Pass.Held {
		fmt.Println(h)
	}
	for _, d := range res.Pass.Dropped {
		fmt.Println(d)
	}
	for _, e := range res.Errors {
		fmt.Fprintf(os.Stderr, "acs poll: %v\n", e)
	}
	fmt.Println(res.Pass.Summary())
	if werr := afterWrite(p, len(res.Moved) > 0); werr != nil {
		return werr
	}
	return err
}

// printLastPoll prints the record of the last polling pass: when it ran, what
// it did and its summary line.
func printLastPoll(p *board.Project) error {
	pass, running, ok, err := p.LastPoll()
	if err != nil {
		return err
	}
	if !ok {
		fmt.Println("no polling pass is recorded")
		return nil
	}
	const layout = "2006-01-02 15:04:05Z"
	var end string
	switch {
	case !pass.Ended.IsZero():
		end = fmt.Sprintf("ended %s (%s ago)", pass.Ended.UTC().Format(layout), time.Since(pass.Ended).Round(time.Second))
	case running:
		end = "still runs"
	default:
		end = "did not end"
	}
	fmt.Printf("last pass: %s, started %s, %s\n", pass.By, pass.Started.UTC().Format(layout), end)
	for _, m := range pass.Moves {
		fmt.Println(m)
	}
	for _, h := range pass.Held {
		fmt.Println(h)
	}
	for _, d := range pass.Dropped {
		fmt.Println(d)
	}
	for _, e := range pass.Errors {
		fmt.Println("error:", e)
	}
	fmt.Println(pass.Summary())
	return nil
}

func runWorkflow(dir string, args []string) error {
	pos, err := parse(newFlags("workflow"), args)
	if err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	types := pos
	if len(types) == 0 {
		types = p.Profile.TaskTypeNames()
	}
	seen := map[*profile.Workflow]bool{}
	for _, t := range types {
		w, err := p.Profile.Workflow(t)
		if err != nil {
			return err
		}
		if seen[w] {
			continue
		}
		seen[w] = true
		fmt.Printf("%%%% workflow %s\n%s", p.Profile.WorkflowName(w), w.Mermaid())
	}
	return nil
}

// runCheck implements `acs check [FILE | DIR...]` and `acs check --event
// SEQ`. With no argument, it checks the current project, found the way -C
// or ACS_BOARD would. One argument that names an existing file, not a
// directory, validates that file alone as a profile: no project, no log.
// Otherwise, every argument names a project directory, found from there the
// way -C would, and runCheck checks each one in turn: this is the check
// across projects that a change to a shared library profile runs before it
// lands. --event SEQ takes no other argument; it prints the one event at
// that sequence number, whatever the rest of the log folds to.
func runCheck(dir string, args []string) error {
	fs := newFlags("check")
	event := fs.Int("event", 0, "print the whole event at this sequence number, straight from BOARD.log, even if the fold refuses it")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if *event > 0 {
		if len(pos) > 0 {
			return errors.New("--event takes no other argument")
		}
		return checkEvent(dir, *event)
	}
	switch {
	case len(pos) == 1 && !isDir(pos[0]):
		return checkProfileFile(pos[0])
	case len(pos) == 0:
		return checkProject(dir)
	default:
		return checkProjects(pos)
	}
}

// checkEvent implements `acs check --event SEQ`: it prints the whole event
// at that sequence number, straight from BOARD.log, whether or not the
// project's fold succeeds. [checkProject] cannot get past a line the fold
// refuses; this is the escape hatch that lets a human read that one line
// anyway, the case the engine itself never repairs or skips.
func checkEvent(dir string, seq int) error {
	p, err := load(dir)
	if err != nil {
		return err
	}
	events, err := p.Log.ReadAll()
	if err != nil {
		return err
	}
	for _, e := range events {
		if e.Seq() != seq {
			continue
		}
		if line, err := p.Log.LineNumber(seq); err == nil {
			fmt.Printf("BOARD.log line %d:\n", line)
		}
		fmt.Println(board.Describe(e))
		data, err := json.MarshalIndent(e, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	}
	return fmt.Errorf("no event with sequence %d in %s", seq, p.Log.Path())
}

// isDir reports whether path exists and is a directory.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// checkProfileFile validates path alone as a profile: no project, no log.
func checkProfileFile(path string) error {
	prof, err := profile.LoadAllowingMissingScripts(path)
	if err != nil {
		return err
	}
	fmt.Printf("profile %s: valid\n", prof.Name)
	warnLegacyTransitions(prof, path)
	warnUnsupportedCompactAt(prof)
	warnUnsupportedQuestionsWindow(prof)
	return errors.Join(reportProseTemplates(board.ParseProseTemplates(prof)), reportMissingScripts(prof.MissingScripts(nil)), checkProseMoves(prof))
}

// checkProject validates the project found from dir: its profile, and its
// log against the profile.
func checkProject(dir string) error {
	p, err := loadWith(dir, board.LoadForCheck)
	if err != nil {
		return err
	}
	s, err := p.State()
	if err != nil {
		return err
	}
	fmt.Printf("project %s, profile %s (%s): valid, %d tasks agree with it\n", p.Config.Name, p.Profile.Name, p.Profile.Path, len(s.Order))
	warnLegacyTransitions(p.Profile, p.Profile.Path)
	warnUnsupportedCompactAt(p.Profile)
	warnUnsupportedQuestionsWindow(p.Profile)
	if err := warnVersionAdoption(p, s); err != nil {
		return err
	}
	warnFixtureOnRealProject(p)
	pushErr := checkCheckpointPush(p)
	savedErr, err := checkSavedState(p)
	if err != nil {
		return err
	}
	if err := warnPlaceholders(p.Root); err != nil {
		return err
	}
	missing, undeclared := p.SettingProblems()
	for _, u := range undeclared {
		fmt.Fprintf(os.Stderr, "acs check: warning: %s\n", u)
	}
	if err := warnStaleWaitRecords(p); err != nil {
		return err
	}
	if err := warnStaleSessionRecords(p, s); err != nil {
		return err
	}
	scripts := reportMissingScripts(p.MissingScripts())
	templates := reportProseTemplates(p.CheckProseTemplates())
	for _, m := range missing {
		fmt.Println(m)
	}
	if len(missing) > 0 {
		return errors.Join(fmt.Errorf("%d setting(s) declared with no value", len(missing)), pushErr, savedErr, templates, scripts)
	}
	return errors.Join(pushErr, savedErr, templates, scripts, checkProseMoves(p.Profile))
}

// checkCheckpointPush reports the failed last push of a checkpoint, and a
// remote whose checkpoint ref is behind the local one. It checks nothing for a
// project that does not push its checkpoints, and it says nothing about a
// remote that it cannot read. A push that still runs is not a fault.
func checkCheckpointPush(p *board.Project) error {
	if p.Config.CheckpointMode() != board.CheckpointPush {
		return nil
	}
	var errs []error
	if ignored, names := p.PushFilesIgnored(context.Background()); !ignored {
		fmt.Fprintf(os.Stderr, "acs check: warning: git does not ignore the files of the pushes of a checkpoint; add %s to .gitignore\n", strings.Join(names, ", "))
	}
	rec, ok, err := p.ReadPushRecord()
	if err != nil {
		fmt.Fprintf(os.Stderr, "acs check: warning: %v\n", err)
	}
	running := ok && rec.Running(time.Now())
	if ok && rec.Error != "" {
		msg := fmt.Sprintf("the last push of a checkpoint failed at %s: %s; run `acs checkpoint` to push it again", rec.Ended.Format(time.RFC3339), rec.Error)
		fmt.Println(msg)
		errs = append(errs, errors.New("the last push of a checkpoint failed"))
	}
	behind, err := p.RemoteBehind(context.Background())
	switch {
	case err != nil || !behind:
	case running:
		fmt.Fprintf(os.Stderr, "acs check: warning: a push of the checkpoint %s is still running\n", rec.Commit)
	default:
		fmt.Printf("the remote is behind: %s has an older checkpoint than the project; run `acs checkpoint` to push it\n", p.Config.RemoteName())
		errs = append(errs, errors.New("the remote is behind the local checkpoint"))
	}
	return errors.Join(errs...)
}

// checkSavedState compares the saved state of p with the log
// ([board.Project.CheckSavedState]) and prints what it found. It returns the
// error of the check for a difference or a switch-off file, and failed for a
// failure to check.
func checkSavedState(p *board.Project) (checkErr, failed error) {
	rep, err := p.CheckSavedState()
	for _, n := range rep.Notes {
		fmt.Fprintf(os.Stderr, "acs check: %s\n", n)
	}
	return rep.Err, err
}

// reportMissingScripts prints one line for each of scripts, and returns an
// error if scripts is not empty.
func reportMissingScripts(scripts []profile.MissingScript) error {
	for _, s := range scripts {
		fmt.Println(s)
	}
	if len(scripts) > 0 {
		return fmt.Errorf("%d script(s) named that acs cannot read as a file", len(scripts))
	}
	return nil
}

// reportProseTemplates prints one line for each prose file that fails as a
// template, and returns an error if there is one.
func reportProseTemplates(errs []error) error {
	for _, e := range errs {
		fmt.Println(e)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d prose file(s) fail as a template", len(errs))
	}
	return nil
}

// checkProseMoves prints one line for each `acs move` command in the prose
// of prof that its role cannot run ([profile.Profile.CheckProseMoves]), and
// returns an error if there is one.
func checkProseMoves(prof *profile.Profile) error {
	errs, err := prof.CheckProseMoves()
	if err != nil {
		return err
	}
	for _, e := range errs {
		fmt.Println(e)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d acs move command(s) in the prose that the role cannot run", len(errs))
	}
	return nil
}

// fixtureCheckTimeout bounds warnFixtureOnRealProject's own
// [board.Project.HasRemoteCheckpoint] call, so a slow or unreachable
// remote cannot make `acs check` hang.
const fixtureCheckTimeout = 10 * time.Second

// warnFixtureOnRealProject prints one warning to stderr when p's own
// acs.yaml carries `fixture: true` ([board.Config.Fixture]) but its
// checkpoint ref already exists on the configured remote
// ([board.Project.HasRemoteCheckpoint]): a fixture is never pushed, so
// this means the flag is lingering on a project that a development build
// no longer needs protecting from itself.
func warnFixtureOnRealProject(p *board.Project) {
	if !p.Config.Fixture {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), fixtureCheckTimeout)
	defer cancel()
	if p.HasRemoteCheckpoint(ctx) {
		fmt.Fprintf(os.Stderr, "acs check: warning: acs.yaml has fixture: true, but %s already has a checkpoint at %s; remove the flag, or a development build no longer protects this project\n",
			p.Config.RemoteName(), p.CheckpointRef())
	}
}

// warnVersionAdoption prints p's own [board.Project.VersionAdoptionWarning]
// to stderr, the same fact [board.Project.CheckVersion] gives an agent's
// session once, but here every time `acs check` runs, since a human
// running it by hand has no session marker to throttle it against.
func warnVersionAdoption(p *board.Project, s *board.State) error {
	message, ok, err := p.VersionAdoptionWarning(s)
	if ok {
		fmt.Fprintf(os.Stderr, "acs check: warning: %s\n", message)
	}
	return err
}

// checkProjects checks every one of dirs, even after one fails, so that one
// bad project does not hide a report on the others; it returns an error
// naming each one that failed.
func checkProjects(dirs []string) error {
	var failed []string
	for _, d := range dirs {
		if err := checkProject(d); err != nil {
			fmt.Printf("project %s: FAILS: %v\n", d, err)
			failed = append(failed, d)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d of %d project(s) failed: %s", len(failed), len(dirs), strings.Join(failed, ", "))
	}
	return nil
}

// warnLegacyTransitions prints one warning to stderr for each workflow of
// prof that still declares transitions: as the deprecated list, naming the
// acs profile migrate command that rewrites path to the current map form.
func warnLegacyTransitions(prof *profile.Profile, path string) {
	for _, w := range prof.LegacyWorkflows() {
		fmt.Fprintf(os.Stderr, "acs check: warning: workflow %s uses the deprecated transitions list; run `acs profile migrate %s` to update it\n", w, path)
	}
}

// warnUnsupportedCompactAt prints one warning to stderr for each agent type
// whose profile sets compact_at but whose harness reports, through
// [harness.Harness.CompactAtEnv], that it has no way to act on it: the
// field is not an error, only a lowered threshold that never takes effect.
func warnUnsupportedCompactAt(prof *profile.Profile) {
	for _, name := range prof.AgentNames() {
		a := prof.Agents[name]
		if a.CompactAt == nil {
			continue
		}
		h, err := harness.Get(prof.AgentHarnessName(name))
		if err != nil {
			continue // profile.Validate already reports an unknown harness
		}
		if _, _, ok := h.CompactAtEnv(*a.CompactAt); !ok {
			fmt.Fprintf(os.Stderr, "acs check: warning: agents.%s: harness %q has no compact_at control; the field is ignored\n", name, h.Name())
		}
	}
}

// warnUnsupportedQuestionsWindow prints one warning to stderr for each agent
// type whose profile sets questions: window but whose harness reports,
// through [harness.Harness.HasQuestionTool], that it has no in-window
// question tool at all: the field is not an error, only a tool to keep that
// was never there to remove.
func warnUnsupportedQuestionsWindow(prof *profile.Profile) {
	for _, name := range prof.AgentNames() {
		a := prof.Agents[name]
		if !a.KeepsWindowQuestions() {
			continue
		}
		h, err := harness.Get(prof.AgentHarnessName(name))
		if err != nil {
			continue // profile.Validate already reports an unknown harness
		}
		if !h.HasQuestionTool() {
			fmt.Fprintf(os.Stderr, "acs check: warning: agents.%s: harness %q has no question tool to keep; the field is ignored\n", name, h.Name())
		}
	}
}

// warnPlaceholders prints one warning to stderr for each [board.PlaceholderRef]
// that [board.ScanPlaceholders] finds under root: a fact acs init left
// unfilled, or a human's own TODO, named by its file and its line.
func warnPlaceholders(root string) error {
	refs, err := board.ScanPlaceholders(root)
	if err != nil {
		return err
	}
	for _, r := range refs {
		fmt.Fprintf(os.Stderr, "acs check: warning: %s:%d: unfilled placeholder %s\n", r.Path, r.Line, r.Text)
	}
	return nil
}

// warnStaleWaitRecords prints one warning to stderr for each stale
// [board.WaitRecord] that [board.Project.PruneWaitRecords] finds under
// prompts/waits: a record a killed `acs wait` left behind, with nobody
// there to remove it on the way out.
func warnStaleWaitRecords(p *board.Project) error {
	stale, err := p.PruneWaitRecords()
	if err != nil {
		return err
	}
	for _, name := range stale {
		warnStaleRecord(p, board.WaitDir, name, "wait", "its process is gone, or a different one now holds its pid")
	}
	return nil
}

// warnStaleSessionRecords prints one warning to stderr for each stale
// [board.SessionRecord] that [board.Project.PruneSessionRecords] finds under
// prompts/sessions: a session that ended without ever removing its own
// record, a version of `acs hook` that crashed between the event and the
// file, or a machine that slept through it.
func warnStaleSessionRecords(p *board.Project, s *board.State) error {
	stale, err := p.PruneSessionRecords(s)
	if err != nil {
		return err
	}
	for _, name := range stale {
		warnStaleRecord(p, board.SessionRecordDir, name, "session", "its session already ended")
	}
	return nil
}

// warnStaleRecord prints the warning for one stale record of the given kind.
// A removed record's warning says why the record was stale. The warning for a
// record left in place ([board.Project.KeepsStaleRecords]) says why it stays.
func warnStaleRecord(p *board.Project, dir, name, kind, whyStale string) {
	verdict := fmt.Sprintf("removed (%s)", whyStale)
	if p.KeepsStaleRecords() {
		verdict = "left in place (a development build removes nothing from a board that is not a fixture)"
	}
	fmt.Fprintf(os.Stderr, "acs check: warning: %s/%s/%s: stale %s record %s\n", board.PromptDir, dir, name, kind, verdict)
}

func runProfile(dir string, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: acs profile migrate FILE | acs profile show [--merged] [--origin]")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "migrate":
		return runProfileMigrate(rest)
	case "show":
		return runProfileShow(dir, rest)
	default:
		return fmt.Errorf("acs profile: %q is not a known sub-command (known: migrate, show)", sub)
	}
}

// runProfileShow implements `acs profile show [--merged] [--origin]`: the
// project's profile, this profile's own content merged over its extends
// chain (see [profile.Profile.MergedYAML]). --merged is accepted for the
// documented command line, but changes nothing: the merged document is
// what acs profile show always prints. --origin marks each entry that
// [profile.Profile.Origin] tracks with a trailing comment naming the
// profile file that last set it, so that a surprise in the merge can be
// traced to the level of the chain that caused it.
func runProfileShow(dir string, args []string) error {
	fs := newFlags("profile show")
	fs.Bool("merged", false, "print the merged document (the default, and the only one there is)")
	origin := fs.Bool("origin", false, "mark each entry with the profile file that last set it")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	out, err := p.Profile.MergedYAML(*origin)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(out)
	return err
}

// runProfileMigrate implements `acs profile migrate FILE`: it rewrites
// FILE's deprecated transitions: lists into the current map form, in
// place. See [profile.Migrate].
func runProfileMigrate(args []string) error {
	pos, err := parse(newFlags("profile migrate"), args)
	if err != nil {
		return err
	}
	if err := exactly(1, pos, "acs profile migrate FILE"); err != nil {
		return err
	}
	path := pos[0]
	res, err := profile.Migrate(path)
	if err != nil {
		return err
	}
	if res.Workflows == 0 {
		fmt.Printf("%s: no deprecated transitions list found; nothing to migrate\n", path)
		return nil
	}
	if err := os.WriteFile(path, res.Data, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: named %d transition(s) across %d workflow(s)\n", path, res.Transitions, res.Workflows)
	for _, w := range res.LostComments {
		fmt.Fprintf(os.Stderr, "acs profile migrate: warning: workflow %s: a comment inside the transitions list was not kept\n", w)
	}
	return nil
}

func runRepair(dir string, args []string) error {
	if err := parseNone(newFlags("repair"), args); err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	cut, err := p.Log.Repair()
	if err != nil {
		return err
	}
	if err := p.RemoveSavedState(); err != nil {
		return err
	}
	if len(cut) == 0 {
		fmt.Println("the log has no partial line")
		return nil
	}
	fmt.Printf("removed a partial last line of %d bytes: %q\n", len(cut), cut)
	return p.Render()
}

func runWhoami(dir string, args []string) error {
	if err := parseNone(newFlags("whoami"), args); err != nil {
		return err
	}
	p, id, err := loadWithIdentity(dir)
	if err != nil {
		return err
	}
	if !id.FromRecord {
		if id.TaskFromRecord {
			fmt.Printf("%s on task %s, project %s (task from the session's record)\n", id.Actor, id.Task, p.Config.Name)
			return nil
		}
		fmt.Printf("%s on project %s\n", id.Actor, p.Config.Name)
		return nil
	}
	source := "agent from the session's record"
	where := "project " + p.Config.Name
	switch {
	case id.TaskFromRecord:
		source = "agent and task from the session's record"
		where = "task " + id.Task + ", " + where
	case id.Task != "":
		source += ", task from ACS_TASK"
		where = "task " + id.Task + ", " + where
	}
	fmt.Printf("%s on %s (%s; ACS_AGENT is not set in the environment)\n", id.Actor, where, source)
	return nil
}

// runVersion implements `acs version`: it prints the running binary's own
// version, so a script can capture it directly from the first line, then
// its build kind ([version.Build]: `dev` or `release`) on a second line,
// and nothing else.
func runVersion(dir string, args []string) error {
	if err := parseNone(newFlags("version"), args); err != nil {
		return err
	}
	fmt.Println(version.Version)
	fmt.Println(version.Build)
	return nil
}

// runAdopt implements `acs adopt [VERSION]`: it records that this project
// now adopts VERSION, default the running binary's own version.
func runAdopt(dir string, args []string) error {
	pos, err := parse(newFlags("adopt"), args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return errors.New("usage: acs adopt [VERSION]")
	}
	ver := ""
	if len(pos) == 1 {
		ver = pos[0]
	}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	adopted, err := p.Adopt(a, ver)
	if err != nil {
		return err
	}
	fmt.Printf("adopted acs %s\n", adopted)
	return afterWrite(p, false)
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// linkList returns a task's links as "kind url" pairs, sorted by kind.
func linkList(links map[string]string) []string {
	kinds := make([]string, 0, len(links))
	for k := range links {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = k + " " + links[k]
	}
	return out
}

// labelList returns a task's labels as "name=value" pairs, sorted by name.
func labelList(labels map[string]string) []string {
	names := make([]string, 0, len(labels))
	for n := range labels {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = n + "=" + labels[n]
	}
	return out
}
