package board

import (
	"fmt"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// sessionStartBlockMaxLines is the most lines the diff [Project.sessionStartBlock]
// prints for a resumed, compacted or cleared session ever runs to before it
// falls back to naming the parts that changed instead: long enough for a
// real prompt change to show in full, short enough that a huge one cannot
// flood a session's own context on the one hook call it cannot see coming.
const sessionStartBlockMaxLines = 200

// startHeadlines gives the first line of [Project.sessionStartBlock] for
// every [harness.StartReason] that prints one at all — [harness.StartNew]
// is not here, and never prints anything, since a fresh session has nothing
// to catch up on. %s is filled with [refFileModTime]'s own time, formatted
// by [stamp], or "an earlier start" with none recorded.
var startHeadlines = map[harness.StartReason]string{
	harness.StartResumed:   "Your session resumed. Your system prompt is the one from %s.",
	harness.StartCompacted: "Your context was compacted. Your system prompt is the one from %s.",
	harness.StartCleared:   "Your context was cleared. Your system prompt is the one from %s.",
}

// sessionStartBoardLine is [Project.sessionStartBlock]'s own line (4): a
// task session's summary of a conversation is never the board.
const sessionStartBoardLine = "Run acs show %s: the board is the truth, your summary is not."

// sessionStartBlock builds the text [Project.recordSessionStart] writes to
// its own standard output for a session whose SessionStart hook fired for
// reason: nothing for [harness.StartNew] (ok is false), otherwise up to
// [sessionStartBlockMaxLines] lines built from, in order: (1) what happened
// to the session's own context, and since when its system prompt has stood
// (see [startHeadlines]); (2) what changed in its prompt since then, the
// same text `acs prompt --diff` gives, or that nothing did; (3) for an
// agent type that watches ([profile.Agent.Watch]), whether a wait is armed
// and what to run if not; (4) for a task session, that the board, not its
// own summary, is the truth. Any error composing (2) or (3) degrades that
// one line rather than failing the whole block: a hook must never fail the
// session that runs it over what is, at bottom, an aid on top of the
// ordinary session.started record [Project.recordSessionStart] already
// made.
func (p *Project) sessionStartBlock(getenv func(string) string, a Actor, task string, reason harness.StartReason) (text string, ok bool) {
	headlineFormat, ok := startHeadlines[reason]
	if !ok {
		return "", false
	}

	diffText, since := p.sessionStartPromptStatus(getenv)
	when := "an earlier start"
	if !since.IsZero() {
		when = stamp(since)
	}

	lines := []string{fmt.Sprintf(headlineFormat, when), diffText}

	if p.Profile.Agents[a.Name].Watch {
		lines = append(lines, p.waitStatusLine(a))
	}
	if task != "" {
		lines = append(lines, fmt.Sprintf(sessionStartBoardLine, task))
	}

	return strings.Join(lines, "\n\n"), true
}

// sessionStartPromptStatus returns [Project.sessionStartBlock]'s own line
// (2): the same text `acs prompt --diff` would print for the calling
// session — "Your prompt is current." with nothing changed, or the diff
// itself, falling back to naming the parts that changed once it runs past
// [sessionStartBlockMaxLines] — and the time its reference was set. A
// session with no prompt reference at all (a project session from before
// ACS-62 gave `acs start` one, or one started by hand) gets a line that
// says so, not a diff against nothing that would read as if its whole
// prompt were new.
func (p *Project) sessionStartPromptStatus(getenv func(string) string) (text string, since time.Time) {
	oldParts, newParts, promptFile, err := p.promptDiffParts(getenv)
	if err != nil {
		return "No prompt reference is recorded for this session; skipping the diff.", time.Time{}
	}
	return diffOrChangedParts(oldParts, newParts, sessionStartBlockMaxLines), refFileModTime(promptFile)
}

// diffOrChangedParts returns [diffParts](oldParts, newParts), or "Your
// prompt is current." if that is empty, or, once the diff itself runs past
// maxLines, the names [changedPartNames] gives instead, with the command
// that still shows it in full.
func diffOrChangedParts(oldParts, newParts []ComposedPart, maxLines int) string {
	diff := strings.TrimRight(diffParts(oldParts, newParts), "\n")
	if diff == "" {
		return "Your prompt is current."
	}
	if countLines(diff) <= maxLines {
		return diff
	}
	names := changedPartNames(oldParts, newParts)
	return fmt.Sprintf("Your prompt changed in: %s. Too long to show here; run: acs prompt --diff", strings.Join(names, ", "))
}

// countLines returns the number of lines text has, 0 for "".
func countLines(text string) int {
	if text == "" {
		return 0
	}
	return strings.Count(text, "\n") + 1
}

// waitStatusLine returns [Project.sessionStartBlock]'s own line (3): whether
// a's session already has a live wait armed, and, if not, its agent type's
// own stored [WaitCursor] and how many events follow it, with the command
// [Project.armWaitReason] already gives a refused Stop hook for the exact
// same state. Any error reading either fact reads as "no wait armed, no
// cursor stored": the session still gets the plain arm command, which is
// always safe to run.
func (p *Project) waitStatusLine(a Actor) string {
	if live, err := p.LiveWait(a.Session); err == nil && live {
		return "A wait is already armed for this session."
	}
	seq, hasCursor, waiting, _, err := p.CursorStatus(a.Name)
	if err != nil {
		hasCursor = false
	}
	cursor := "no cursor stored yet"
	if hasCursor {
		cursor = fmt.Sprintf("cursor #%d, %d event(s) after it", seq, waiting)
	}
	return fmt.Sprintf("No wait is armed (%s). %s", cursor, p.armWaitReason(waiting))
}

// recordSessionStart handles a SessionStart hook: it always records the
// ordinary session.started event first, exactly like any other hook kind,
// then, with envPresent true, writes a's own [SessionRecord] so that a
// later hook of this same session, resumed by hand with no environment,
// can still find out who it is ([findRecordedSession]) — envPresent false
// means Hook itself only reached this point by way of an existing record,
// which already holds the same facts, so writing it again would add
// nothing. Only then, for a start that continues a conversation the
// session already had (a resume, a compaction or a clear — never a fresh
// start, which has nothing to catch up on), it returns
// [Project.sessionStartBlock]'s own text for the caller to print: the
// second exception to "a hook prints nothing" ([harness.RefuseStop]'s
// refusal, in [Project.stopGuard], is the first).
func (p *Project) recordSessionStart(getenv func(string) string, a Actor, task string, data harness.HookData, envPresent bool) ([]byte, error) {
	if err := p.RecordHook(a, task, harness.HookSessionStart, data); err != nil {
		return nil, err
	}
	if envPresent {
		if err := p.writeSessionRecord(a, task); err != nil {
			return nil, err
		}
	}
	text, ok := p.sessionStartBlock(getenv, a, task, data.StartReason)
	if !ok {
		return nil, nil
	}
	return []byte(text + "\n"), nil
}
