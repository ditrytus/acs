package board

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

// staleNoticeInterval is how often [Project.CheckStalePrompt] lets a
// session see its stderr notice again, so that a session that runs many
// commands in a row is told once, not on every one of them.
const staleNoticeInterval = 10 * time.Minute

// stalePromptThreshold is how long a live session's own prompt must have
// stayed stale before [Project.stalePromptLines] names its task in the
// board's "Stale prompts" subsection: long enough that a session which
// simply has not run an acs command in the last few minutes does not show
// up the moment its prompt drifts.
const stalePromptThreshold = 30 * time.Minute

// SessionIsLive reports whether state, a [SessionView.State], names a
// session that could still be running: anything but "ended" or "closed".
func SessionIsLive(state string) bool {
	return state != "ended" && state != "closed"
}

// stalePromptLines returns the "Stale prompts" subsection of "Needs you":
// one line per task whose live session's own composed prompt has not
// matched its reference for at least [stalePromptThreshold]. Computed
// fresh at render time, the same reasoning [Project.unwatchedLines] already
// uses for "Unwatched": nothing folds "stale" into the log, so a line goes
// away the moment the session's own reference catches up — an ack, or a
// fresh session.spawned — with no new event needed.
func (p *Project) stalePromptLines(s *State) string {
	now := p.Log.Now()
	var b strings.Builder
	for _, id := range s.Order {
		t := s.Tasks[id]
		sessions := sessionViews(t)
		p.fillPromptStates(sessions, t)
		for _, sess := range sessions {
			if sess.Prompt != PromptStale || !SessionIsLive(sess.State) {
				continue
			}
			if sess.PromptSince == nil || now.Sub(*sess.PromptSince) < stalePromptThreshold {
				continue
			}
			fmt.Fprintf(&b, "- **%s** %s's session has run on a stale prompt since %s: `acs prompt --diff` in its own window shows what changed\n",
				t.ID, sess.Agent, stamp(*sess.PromptSince))
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "### Stale prompts\n\n" + b.String() + "\n"
}

// hashText returns the SHA-256 of text, hex-encoded: a composed prompt's
// own identity, for [SessionSpawned.PromptHash], ACS_PROMPT_HASH, and every
// comparison [Project.CheckStalePrompt], `acs prompt --diff` and `acs
// prompt --ack` make.
func hashText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// PromptHash returns text's own [hashText]: the same hash a composed
// prompt's SHA-256 always is, for a caller outside this package that needs
// to compare a freshly composed prompt against a [Session.ReferenceHash],
// such as `acs show`'s own text renderer.
func PromptHash(text string) string { return hashText(text) }

// shortHash returns hash's first 8 hex characters, for [Describe]'s own
// one-line summary of a session.prompt-acked event: short enough to read
// on one line, the same rule [shortSession] applies to a session ID.
func shortHash(hash string) string {
	if len(hash) > 8 {
		return hash[:8]
	}
	return hash
}

// promptRefFile is the on-disk shape of a session's stale-prompt reference:
// the composed prompt it must currently match, kept as named parts so that
// `acs prompt --diff` can show which one changed, without the event log
// ever carrying full prompt text. [writeSpawnFiles] writes one at spawn
// time; `acs prompt --ack` replaces it.
type promptRefFile struct {
	Hash  string         `json:"hash"`
	Parts []ComposedPart `json:"parts"`
}

// promptRefPath returns the path of promptFile's own [promptRefFile]:
// promptFile with its extension replaced. promptFile is always a session's
// [SpawnPlan.PromptFile], which [Project.PlanSpawn] always gives a ".md"
// extension of its own.
func promptRefPath(promptFile string) string {
	return strings.TrimSuffix(promptFile, filepath.Ext(promptFile)) + ".prompt-ref.json"
}

// writePromptRef writes path as parts' own [promptRefFile], with hash as
// its own recorded hash (the caller's, so a test can give one that does not
// have to match [joinParts](parts) exactly, though every real caller's
// does).
func writePromptRef(path, hash string, parts []ComposedPart) error {
	data, err := json.MarshalIndent(promptRefFile{Hash: hash, Parts: parts}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// readPromptRef reads path's own [promptRefFile]. It is not an error for
// path not to exist: ok is false, for a session that predates this
// mechanism, or whose reference file was removed by hand.
func readPromptRef(path string) (ref promptRefFile, ok bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return promptRefFile{}, false, nil
	}
	if err != nil {
		return promptRefFile{}, false, err
	}
	if err := json.Unmarshal(data, &ref); err != nil {
		return promptRefFile{}, false, err
	}
	return ref, true, nil
}

// noticeStatePath returns the path of the small state file that
// [noticeDue] and [recordNoticeShown] use to throttle
// [Project.CheckStalePrompt]'s own stderr notice for one task's agent
// session, under [PromptDir], the same directory every other spawn-time
// file lives in.
func noticeStatePath(root, taskID, agent string) string {
	return filepath.Join(root, PromptDir, "notice-"+taskID+"-"+agent+".json")
}

// noticeState is [noticeStatePath]'s own file: the last time
// [Project.CheckStalePrompt] printed its notice for this task's agent
// session.
type noticeState struct {
	LastShown time.Time `json:"last_shown"`
}

// noticeDue reports whether a notice for taskID's agent session is due
// now: true if no notice was ever recorded, or the last one was
// [staleNoticeInterval] or longer ago.
func noticeDue(root, taskID, agent string, now time.Time) (bool, error) {
	data, err := os.ReadFile(noticeStatePath(root, taskID, agent))
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	var st noticeState
	if err := json.Unmarshal(data, &st); err != nil {
		return true, nil
	}
	return !now.Before(st.LastShown.Add(staleNoticeInterval)), nil
}

// recordNoticeShown records that [Project.CheckStalePrompt] printed its
// notice for taskID's agent session at now.
func recordNoticeShown(root, taskID, agent string, now time.Time) error {
	dir := filepath.Join(root, PromptDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(noticeState{LastShown: now})
	if err != nil {
		return err
	}
	return os.WriteFile(noticeStatePath(root, taskID, agent), data, 0o644)
}

// A StalePromptNotice is what [Project.CheckStalePrompt] found for the
// calling session. Stale is true if the prompt that a spawn would hand the
// session now differs from its recorded reference. Message is set,
// and must be printed to stderr and nowhere else, only when Stale is true
// and the notice is due now, by [staleNoticeInterval]; CheckStalePrompt
// itself already recorded that it is showing it, so a caller must not call
// it twice for the same check.
type StalePromptNotice struct {
	Stale   bool
	Message string
}

// CheckStalePrompt reports whether the prompt of the session that getenv
// describes still matches the prompt that a spawn would hand a session of
// its role on its task now. The session is ACS_PROMPT_HASH, and the agent
// and the task of [Project.sessionAgentTask]. The prompt is recomposed the
// same cheap way every acs command already loads its profile: from files and
// the merged profile, no daemon, no separate cache. now is compared against
// [PromptDir]'s own small notice-throttle file, so that a test can give a
// fake clock instead of sleeping [staleNoticeInterval].
//
// It never returns an error a caller must act on: any problem finding the
// task, composing its prompt, or reading or writing the throttle file
// means CheckStalePrompt gives up quietly and reports nothing stale,
// because this check must never turn into a reason an unrelated command
// fails, or prints to stdout, or changes its exit code. A session with no
// ACS_PROMPT_HASH — started by hand, or by a version of acs before this
// feature — gets an empty result the same way: nothing to check, nothing
// breaks.
func (p *Project) CheckStalePrompt(getenv func(string) string, now time.Time) StalePromptNotice {
	hash := getenv("ACS_PROMPT_HASH")
	if hash == "" {
		return StalePromptNotice{}
	}
	agent, taskID := p.sessionAgentTask(getenv)
	if taskID == "" || agent == "" {
		return StalePromptNotice{}
	}

	s, err := p.latest()
	if err != nil {
		return StalePromptNotice{}
	}
	t, err := s.Task(taskID)
	if err != nil {
		return StalePromptNotice{}
	}

	ref := hash
	for i := len(t.Sessions) - 1; i >= 0; i-- {
		if t.Sessions[i].Agent != agent {
			continue
		}
		if h, ok := t.Sessions[i].ReferenceHash(); ok {
			ref = h
		}
		break
	}

	current, err := p.taskPromptParts(t, agent, t.spawnStatus(agent))
	if err != nil {
		return StalePromptNotice{}
	}
	if hashText(joinParts(current)) == ref {
		return StalePromptNotice{}
	}

	due, err := noticeDue(p.Root, taskID, agent, now)
	if err != nil || !due {
		return StalePromptNotice{Stale: true}
	}
	if err := recordNoticeShown(p.Root, taskID, agent, now); err != nil {
		return StalePromptNotice{Stale: true}
	}
	return StalePromptNotice{
		Stale:   true,
		Message: "your prompt changed since this session started; run: acs prompt --diff",
	}
}

// sessionAgentTask returns the agent and the task of the session that getenv
// describes: ACS_AGENT and ACS_TASK, and for a variable that is not set, the
// value of the harness session's [SessionRecord] on p. When ACS_AGENT is set
// and the record names a different agent, the record is ignored. The task is empty for a project
// session.
func (p *Project) sessionAgentTask(getenv func(string) string) (agent, taskID string) {
	agent, taskID = getenv("ACS_AGENT"), getenv("ACS_TASK")
	if agent != "" && taskID != "" {
		return agent, taskID
	}
	_, session, found := harness.Detect(getenv)
	if !found || session == "" {
		return agent, taskID
	}
	rec, ok, err := readSessionRecord(p.Root, session)
	if err != nil || !ok || (agent != "" && agent != rec.Agent) {
		return agent, taskID
	}
	if taskID == "" {
		taskID = rec.Task
	}
	return rec.Agent, taskID
}

// promptSessionEnv returns what `acs prompt --diff` and `acs prompt --ack`
// need from the running session: the agent and the task of
// [Project.sessionAgentTask], and ACS_PROMPT_FILE, which no record holds.
// The task is empty for a project session, which
// [Project.sessionPromptParts] then reads as "cover every status this role
// owns" rather than one task's own status. It is an error if the agent or
// ACS_PROMPT_FILE is empty: a session started by hand, by a version of acs
// with no prompt reference, or restored without ACS_PROMPT_FILE, has no
// prompt reference to diff or acknowledge.
func (p *Project) promptSessionEnv(getenv func(string) string) (agent, taskID, promptFile string, err error) {
	agent, taskID = p.sessionAgentTask(getenv)
	promptFile = getenv("ACS_PROMPT_FILE")
	if agent == "" || promptFile == "" {
		return "", "", "", errors.New("this session has no recorded prompt: ACS_PROMPT_FILE is not set (a session started by hand, by an earlier acs, or restored by its terminal)")
	}
	return agent, taskID, promptFile, nil
}

// sessionPromptParts returns the prompt that acs would hand a fresh session
// of agent now: [Project.taskPromptParts] for the task of the session, or,
// with taskID empty for a project session, every status agent owns.
func (p *Project) sessionPromptParts(agent, taskID string) ([]ComposedPart, error) {
	if taskID == "" {
		return p.ComposePromptParts(agent, "")
	}
	s, err := p.State()
	if err != nil {
		return nil, err
	}
	t, err := s.Task(taskID)
	if err != nil {
		return nil, err
	}
	return p.taskPromptParts(t, agent, t.spawnStatus(agent))
}

// refFileModTime returns when promptFile's own [promptRefPath] file was
// last written — at spawn time, or, if `acs prompt --ack` has run since, at
// the last ack — or, with no such file (a session from before this
// mechanism), when promptFile itself was written. It is the zero time, not
// an error, if neither exists: [Project.sessionStartBlock]'s own headline
// then names no time rather than fail the hook over a fact that is only
// ever a nicety.
func refFileModTime(promptFile string) time.Time {
	if promptFile == "" {
		return time.Time{}
	}
	if info, err := os.Stat(promptRefPath(promptFile)); err == nil {
		return info.ModTime()
	}
	if info, err := os.Stat(promptFile); err == nil {
		return info.ModTime()
	}
	return time.Time{}
}

// referenceParts returns the parts a session's [promptRefPath] file
// records, or, if that file is missing (a session from before this
// mechanism), the whole of promptFile's own content as one unnamed part,
// so that `acs prompt --diff` still has something to compare against.
func referenceParts(promptFile string) ([]ComposedPart, error) {
	ref, ok, err := readPromptRef(promptRefPath(promptFile))
	if err != nil {
		return nil, err
	}
	if ok {
		return ref.Parts, nil
	}
	text, err := os.ReadFile(promptFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []ComposedPart{{Name: "prompt", Text: string(text)}}, nil
}

// promptDiffParts resolves the calling session's own environment (see
// [Project.promptSessionEnv]) into the two [ComposedPart] lists a diff
// needs: the session's own reference (its [promptRefPath] file, or
// ACS_PROMPT_FILE's own content if that is missing) and the prompt of
// [Project.sessionPromptParts]. It is the shared first step of
// [Project.PromptDiff] and [Project.sessionStartPromptStatus], which also
// needs promptFile's own name, for its "since" time.
func (p *Project) promptDiffParts(getenv func(string) string) (oldParts, newParts []ComposedPart, promptFile string, err error) {
	agent, taskID, promptFile, err := p.promptSessionEnv(getenv)
	if err != nil {
		return nil, nil, "", err
	}
	oldParts, err = referenceParts(promptFile)
	if err != nil {
		return nil, nil, "", err
	}
	newParts, err = p.sessionPromptParts(agent, taskID)
	if err != nil {
		return nil, nil, "", err
	}
	return oldParts, newParts, promptFile, nil
}

// PromptDiff returns a unified diff, grouped by the composition's own named
// parts (see [ComposedPart]), between the calling session's prompt
// reference — its [promptRefPath] file, or ACS_PROMPT_FILE's own content if
// that is missing — and the prompt of [Project.sessionPromptParts]. It is
// empty, with no error, if nothing changed.
func (p *Project) PromptDiff(getenv func(string) string) (string, error) {
	oldParts, newParts, _, err := p.promptDiffParts(getenv)
	if err != nil {
		return "", err
	}
	return diffParts(oldParts, newParts), nil
}

// PromptAck records that the calling session has read its prompt's latest
// change: it overwrites the session's [promptRefPath] file with the prompt
// of [Project.sessionPromptParts], and appends a session.prompt-acked event
// with the old and the new hash. a is the caller's own actor, whose Name is
// the event's agent, the same rule every other write in this package
// follows. ok is false, with no error, if the prompt already matches the
// session's reference: there is nothing to acknowledge, so PromptAck writes
// nothing.
func (p *Project) PromptAck(a Actor, getenv func(string) string) (ok bool, err error) {
	agent, taskID, promptFile, err := p.promptSessionEnv(getenv)
	if err != nil {
		return false, err
	}
	newParts, err := p.sessionPromptParts(agent, taskID)
	if err != nil {
		return false, err
	}
	newHash := hashText(joinParts(newParts))

	oldHash := ""
	if ref, found, err := readPromptRef(promptRefPath(promptFile)); err != nil {
		return false, err
	} else if found {
		oldHash = ref.Hash
	} else if text, err := os.ReadFile(promptFile); err == nil {
		oldHash = hashText(string(text))
	}

	if newHash == oldHash {
		return false, nil
	}

	_, err = p.transact(func(st *State) ([]eventlog.Event, error) {
		if taskID != "" {
			if _, err := st.Task(taskID); err != nil {
				return nil, err
			}
		}
		e, err := p.event(a, TypeSessionPromptAcked, taskID, SessionPromptAcked{
			Agent: agent, OldHash: oldHash, NewHash: newHash,
		})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	if err != nil {
		return false, p.explain(err)
	}

	if err := writePromptRef(promptRefPath(promptFile), newHash, newParts); err != nil {
		return false, err
	}
	return true, nil
}

// partsByName returns parts' own Text, keyed by Name, for [diffParts] and
// [changedPartNames].
func partsByName(parts []ComposedPart) map[string]string {
	m := make(map[string]string, len(parts))
	for _, pt := range parts {
		m[pt.Name] = pt.Text
	}
	return m
}

// partOrder returns every name oldParts or newParts carries, oldParts in
// its own order first, then any of newParts' names oldParts does not have,
// in newParts' own order, for [diffParts] and [changedPartNames].
func partOrder(oldParts, newParts []ComposedPart) []string {
	var order []string
	seen := map[string]bool{}
	add := func(parts []ComposedPart) {
		for _, pt := range parts {
			if !seen[pt.Name] {
				seen[pt.Name] = true
				order = append(order, pt.Name)
			}
		}
	}
	add(oldParts)
	add(newParts)
	return order
}

// changedPartNames returns the name of every part whose text differs
// between oldParts and newParts, in [partOrder]'s order: the parts
// [diffParts] would print a hunk for, without building the diff text
// itself. [sessionStartBlock] falls back to this, instead of the diff
// itself, when the diff is too long for its own line limit.
func changedPartNames(oldParts, newParts []ComposedPart) []string {
	oldByName, newByName := partsByName(oldParts), partsByName(newParts)
	var names []string
	for _, name := range partOrder(oldParts, newParts) {
		if oldByName[name] != newByName[name] {
			names = append(names, name)
		}
	}
	return names
}

// diffParts returns a unified diff between oldParts and newParts, one part
// at a time: oldParts in their own order, then any of newParts' names
// oldParts does not have, appended in newParts' own order. A part whose
// text did not change contributes nothing. It returns "" if no part
// differs.
func diffParts(oldParts, newParts []ComposedPart) string {
	oldByName, newByName := partsByName(oldParts), partsByName(newParts)
	var b strings.Builder
	for _, name := range changedPartNames(oldParts, newParts) {
		fmt.Fprintf(&b, "--- %s\n+++ %s\n", name, name)
		b.WriteString(unifiedDiff(splitLines(oldByName[name]), splitLines(newByName[name])))
	}
	return b.String()
}

// splitLines splits text into lines, keeping each one's own trailing
// newline, so [unifiedDiff] can join them back exactly. An empty text
// splits into no lines at all, not one empty line.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.SplitAfter(text, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return lines
}
