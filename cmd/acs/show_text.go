package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// renderShowText writes `acs show`'s text format: the sections named in
// sections, in that order, colored through paint. A section that has
// nothing to show, for example an empty body, contributes no text and no
// blank line of its own; the default sections and order reproduce the
// exact text `acs show` always printed.
func renderShowText(w io.Writer, p *board.Project, s *board.State, t *board.Task, a board.Actor, aerr error, describe func(eventlog.Event) string, sections []string, paint painter) error {
	st := p.Status(t)
	var out strings.Builder
	for _, name := range sections {
		switch name {
		case "header":
			out.WriteString(showHeaderSection(p, s, t, st, paint))
		case "sessions":
			out.WriteString(showSessionsSection(p, t, paint))
		case "body":
			out.WriteString(showBodySection(t))
		case "notes":
			out.WriteString(showNotesSection(t))
		case "links":
			out.WriteString(showLinksSection(t))
		case "labels":
			out.WriteString(showLabelsSection(t))
		case "transitions":
			out.WriteString(showTransitionsSection(p, s, t, a, aerr, paint))
		case "history":
			section, err := showHistorySection(p, t, describe, paint)
			if err != nil {
				return err
			}
			out.WriteString(section)
		}
	}
	_, err := io.WriteString(w, strings.TrimPrefix(out.String(), "\n"))
	return err
}

// showHeaderSection is the task's own facts: its ID and title, its type
// and workflow, its status, its workdir and branch when it has them, and,
// for a project that declares acs.yaml's repos:, the task's own resolved
// repository ([showRepoLine]).
func showHeaderSection(p *board.Project, s *board.State, t *board.Task, st profile.Status, paint painter) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s\n", paint.paint(ansiCyan, t.ID), t.Title)
	fmt.Fprintf(&b, "type %s, workflow %s\n", t.Type, t.Workflow)
	status := paint.paint(categoryColor(st.Category), t.Status)
	fmt.Fprintf(&b, "status %s (%s, owner %s) since %s\n", status, st.Category, orNone(st.Owner), t.Since.UTC().Format("2006-01-02 15:04Z"))
	fmt.Fprintf(&b, "priority %s\n", board.PriorityLabel(t.Priority))
	for _, i := range p.HeldBy(t) {
		typ, mark := p.Profile.Items[i.Type], "waits"
		if typ != nil && typ.Show.Mark != "" {
			mark = typ.Show.Mark
		}
		fmt.Fprintf(&b, "%s (%s #%d): %s\n", paint.paint(ansiBold, mark), i.Type, i.Seq, strings.ReplaceAll(i.Text(), "\n", " "))
	}
	b.WriteString(showRepoLine(p, t))
	if t.Workdir != "" {
		fmt.Fprintf(&b, "workdir %s\n", t.Workdir)
	}
	if t.Branch != "" {
		if t.BranchFrom != "" {
			fmt.Fprintf(&b, "branch %s (from %s)\n", t.Branch, t.BranchFrom)
		} else {
			fmt.Fprintf(&b, "branch %s\n", t.Branch)
		}
	}
	b.WriteString(showStackLines(s, t, paint))
	b.WriteString(showAfterLines(s, t, paint))
	b.WriteString(showUndeliveredLines(p, t))
	return b.String()
}

// showUndeliveredLines prints each pointer that the engine owes for an item of
// t, with the recipient and why the last attempt failed.
func showUndeliveredLines(p *board.Project, t *board.Task) string {
	var b strings.Builder
	for _, u := range p.Undelivered(t) {
		why := u.Why
		if why == "" {
			why = "not tried yet"
		}
		fmt.Fprintf(&b, "not delivered: %s #%d %s to %s: %s\n", u.Type, u.Item, u.Outcome, u.To, why)
	}
	return b.String()
}

// showStackLines prints the stack relations of t both ways: the base that t
// is stacked on, with the base's branch and status, and the tasks stacked on
// t.
func showStackLines(s *board.State, t *board.Task, paint painter) string {
	var b strings.Builder
	if base, ok := s.Tasks[t.StackedOn]; ok {
		branch := base.Branch
		if branch == "" {
			branch = "none yet"
		}
		fmt.Fprintf(&b, "stacked on %s (branch %s, %s)\n", paint.paint(ansiCyan, base.ID), branch, base.Status)
	}
	if by := s.StackedBy(t.ID); len(by) > 0 {
		ids := make([]string, len(by))
		for i, id := range by {
			ids[i] = paint.paint(ansiCyan, id)
		}
		fmt.Fprintf(&b, "stacked by: %s\n", strings.Join(ids, ", "))
	}
	return b.String()
}

// showAfterLines prints the after relations of t both ways: the tasks that t
// finishes after, with the status of each, and the tasks that wait for t.
func showAfterLines(s *board.State, t *board.Task, paint painter) string {
	var b strings.Builder
	if len(t.After) > 0 {
		parts := make([]string, len(t.After))
		for i, id := range t.After {
			status := "unknown"
			if a, ok := s.Tasks[id]; ok {
				status = a.Status
			}
			parts[i] = fmt.Sprintf("%s (%s)", paint.paint(ansiCyan, id), status)
		}
		fmt.Fprintf(&b, "after: %s\n", strings.Join(parts, ", "))
	}
	if by := s.AwaitedBy(t.ID); len(by) > 0 {
		ids := make([]string, len(by))
		for i, id := range by {
			ids[i] = paint.paint(ansiCyan, id)
		}
		fmt.Fprintf(&b, "awaited by: %s\n", strings.Join(ids, ", "))
	}
	return b.String()
}

// showRepoLine prints the task's own resolved repository
// ([board.Project.ResolveRepo]) when p's own acs.yaml declares repos:, or
// nothing for a project that names none — a project with no repos: keeps
// today's header, with no repo line at all. name is "(default)" for a
// task that resolves to the project's own workdir/worktrees with no repo
// label of its own; a label acs.yaml's repos: does not know prints
// instead of a directory, since ResolveRepo itself refuses to resolve one.
func showRepoLine(p *board.Project, t *board.Task) string {
	if len(p.Config.Repos) == 0 {
		return ""
	}
	repo, err := p.ResolveRepo(t)
	if err != nil {
		return fmt.Sprintf("repo %s (not in acs.yaml)\n", t.Labels[board.RepoLabel])
	}
	name := repo.Name
	if name == "" {
		name = "(default)"
	}
	return fmt.Sprintf("repo %s (workdir %s)\n", name, repo.Workdir)
}

// showSessionsSection is what currently keeps the task moving, or stops
// it: its sessions, whether one waits for input in its own window, and
// the tasks that block it. It carries blocked-by, not [showHeaderSection],
// because that is where it already printed, right after a session's own
// lines, in the text `acs show` always printed. [showLinksSection] follows
// it the same way, with no blank line, since a link printed right after
// blocked-by too.
func showSessionsSection(p *board.Project, t *board.Task, paint painter) string {
	var b strings.Builder
	views := p.SessionViews(t)
	p.MarkGoneProcesses(views)
	for _, sess := range t.Sessions {
		state := "open"
		if sess.Closed {
			state = sess.Result
		}
		if sess.ResumedFrom != "" {
			state += ", resumed " + sess.ResumedFrom
		}
		fmt.Fprintf(&b, "session %s: %s %s (%s, %s)%s%s\n", sess.Agent, sess.Backend, sess.Ref, sess.Name, state, sessionPromptSuffix(views, sess), sessionActivitySuffix(p, views, sess)+sessionGoneSuffix(views, sess))
		b.WriteString(sessionBackgroundLine(views, sess))
	}
	if p.Waits(t) {
		since := t.WaitingSince.UTC().Format("2006-01-02 15:04Z")
		if t.WaitingWords != "" {
			fmt.Fprintf(&b, "%s in its window, since %s\n", t.WaitingWords, since)
		} else {
			fmt.Fprintf(&b, "waits for input in its window, since %s: %s\n", since, t.WaitingMessage)
		}
	}
	if len(t.BlockedBy) > 0 {
		ids := make([]string, len(t.BlockedBy))
		for i, id := range t.BlockedBy {
			ids[i] = paint.paint(ansiCyan, id)
		}
		fmt.Fprintf(&b, "blocked by %s\n", strings.Join(ids, ", "))
	}
	return b.String()
}

// sessionActivitySuffix returns ", in Bash for 40s" for the session that sess
// records when it runs a tool, ", last activity 12s ago (Read)" when it only
// has a heartbeat in views, or "" if it has none.
func sessionActivitySuffix(p *board.Project, views []board.SessionView, sess board.Session) string {
	for _, v := range views {
		if v.Agent != sess.Agent || v.Backend != sess.Backend || v.Ref != sess.Ref {
			continue
		}
		if v.InTool != "" && !v.ProcessGone && !sess.Closed {
			return ", in " + v.InTool + " for " + board.FormatAge(p.Log.Now().Sub(v.InToolSince)) + subagentSuffix(p, v, sess)
		}
		suffix := subagentSuffix(p, v, sess)
		if !v.LastActivity.IsZero() {
			own := ", last activity " + board.FormatAge(p.Log.Now().Sub(v.LastActivity)) + " ago"
			if v.LastTool != "" {
				own += " (" + v.LastTool + ")"
			}
			suffix = own + suffix
		}
		if suffix == "" {
			continue
		}
		return suffix
	}
	return ""
}

// subagentSuffix returns ", a subagent in Bash for 40s" when a subagent of the
// session of v runs a tool, or "".
func subagentSuffix(p *board.Project, v board.SessionView, sess board.Session) string {
	if v.Subagent == nil || v.Subagent.InTool == "" || v.ProcessGone || sess.Closed {
		return ""
	}
	return ", a subagent in " + v.Subagent.InTool + " for " + board.FormatAge(p.Log.Now().Sub(v.Subagent.InToolSince))
}

// sessionBackgroundLine returns the line that says what background work the
// last stop of the session that sess records reported. It is "" for a closed
// session and for a record that no view matches. When two views match the
// record, the later one is used.
func sessionBackgroundLine(views []board.SessionView, sess board.Session) string {
	if sess.Closed {
		return ""
	}
	for _, v := range slices.Backward(views) {
		if v.Agent != sess.Agent || v.Backend != sess.Backend || v.Ref != sess.Ref {
			continue
		}
		return "  background: " + backgroundText(v.Background) + "\n"
	}
	return ""
}

// backgroundText words b on one line.
func backgroundText(b board.SessionBackground) string {
	if !b.Known {
		return "not known"
	}
	text := "none"
	if len(b.Work) > 0 {
		parts := make([]string, len(b.Work))
		for i, w := range b.Work {
			parts[i] = fmt.Sprintf("%s %q", w.Kind, w.Text)
			if w.Schedule != "" {
				parts[i] += " (" + w.Schedule + ")"
			}
		}
		text = strings.Join(parts, ", ")
	}
	if b.BeforeTurn {
		text += " (from before this turn)"
	}
	return text
}

// sessionGoneSuffix returns ", its process is gone" for the session that
// sess records when views says that it is gone, or "". A closed session
// gets "": with the Terminal backend it has the same ref as the session spawned after it.
func sessionGoneSuffix(views []board.SessionView, sess board.Session) string {
	for _, v := range views {
		if v.Agent == sess.Agent && v.Backend == sess.Backend && v.Ref == sess.Ref && v.Gone() && !sess.Closed {
			return ", its process is gone"
		}
	}
	return ""
}

// sessionPromptSuffix returns ", prompt: current|acked|stale" for the
// session that sess records, as views marks its [board.SessionView.Prompt],
// or "" for one with no prompt reference: a session that a human started by
// hand, or one from before the stale-prompt notice.
func sessionPromptSuffix(views []board.SessionView, sess board.Session) string {
	ref, ok := sess.ReferenceHash()
	if !ok {
		return ""
	}
	for _, v := range views {
		if v.Agent != sess.Agent || v.Backend != sess.Backend || v.Ref != sess.Ref || v.PromptHash != ref || v.Prompt == "" {
			continue
		}
		return ", prompt: " + v.Prompt
	}
	return ""
}

// showBodySection is the task's own body text, with a blank line before
// it, or nothing when the task has no body.
func showBodySection(t *board.Task) string {
	if t.Body == "" {
		return ""
	}
	return "\n" + t.Body + "\n"
}

// showNotesSection is the task's last note, with a blank line before it,
// or nothing when the task has none.
func showNotesSection(t *board.Task) string {
	if t.LastNote == "" {
		return ""
	}
	return "\nlast note: " + t.LastNote + "\n"
}

// showLinksSection is the task's outside references, by kind, from
// `acs link`, or nothing when the task has none.
func showLinksSection(t *board.Task) string {
	if len(t.Links) == 0 {
		return ""
	}
	return fmt.Sprintf("links %s\n", strings.Join(linkList(t.Links), ", "))
}

// showLabelsSection is the task's labels, by name, from acs create/edit
// --label, or nothing when the task has none.
func showLabelsSection(t *board.Task) string {
	if len(t.Labels) == 0 {
		return ""
	}
	return fmt.Sprintf("labels %s\n", strings.Join(labelList(t.Labels), ", "))
}

// showTransitionsSection is the transitions open from the task's current
// status, for actor a: a green line for one the actor can do now, a red
// line and its reason for one that stops the actor at this time.
func showTransitionsSection(p *board.Project, s *board.State, t *board.Task, a board.Actor, aerr error, paint painter) string {
	var b strings.Builder
	b.WriteString("\n")
	if aerr != nil {
		fmt.Fprintf(&b, "transitions: %v\n", aerr)
		return b.String()
	}
	fmt.Fprintf(&b, "%s\n", paint.paint(ansiBold, fmt.Sprintf("transitions for %s:", a)))
	if hint := board.InterruptHint(p.Profile.Workflows[t.Workflow], t); hint != "" {
		fmt.Fprintf(&b, "  %s %s\n", t.ID, hint)
		return b.String()
	}
	opts := p.Options(s, t, a)
	if len(opts) == 0 {
		b.WriteString("  none: this status has no transitions\n")
	}
	for _, o := range opts {
		who := strings.Join(o.Transition.Restrict, ", ")
		if o.Transition.On != "" {
			who = strings.TrimPrefix(who+", on "+o.Transition.On, ", ")
		}
		verb := "->"
		switch {
		case o.Transition.On != "":
			verb = "by trigger " + o.Transition.On + " ->"
		case o.Verb != "":
			verb = o.Verb + " ->"
		}
		label := fmt.Sprintf("%s %s", verb, o.Transition.To)
		if o.Transition.To == "" {
			label = o.Verb
		}
		if o.Transition.Name != "" {
			label = fmt.Sprintf("%s: %s", o.Transition.Name, label)
		}
		color := ansiGreen
		if len(o.Blocked) > 0 {
			color = ansiRed
		}
		fmt.Fprintln(&b, paint.paint(color, fmt.Sprintf("  %s  (%s)", label, who)))
		for _, reason := range o.Blocked {
			fmt.Fprintln(&b, paint.paint(color, "       not now: "+reason))
		}
		for _, i := range o.Info {
			fmt.Fprintf(&b, "       %s\n", i)
		}
	}
	return b.String()
}

// showHistorySection is one dimmed line for each event of the task, in
// the format [board.Describe] or [board.DescribeFull] gives it.
func showHistorySection(p *board.Project, t *board.Task, describe func(eventlog.Event) string, paint painter) (string, error) {
	events, err := t.Events()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("\nhistory:\n")
	for _, e := range events {
		line := describe(e)
		// An item's id is the sequence number of the event that opened it.
		item := t.Item(e.Seq())
		if item != nil {
			line += " (" + p.HistoryState(item) + ")"
		}
		fmt.Fprintln(&b, paint.paint(ansiDim, "  "+line))
		if item != nil && !item.Open() && item.Note != "" {
			fmt.Fprintln(&b, paint.paint(ansiDim, "       "+p.ItemState(item)+" by "+item.ClosedBy+": "+item.Note))
		}
	}
	return b.String(), nil
}
