package board

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/version"
)

// partLines is the number of lines of each part of the log that a checkpoint
// stores, except the last part, which has the rest. A test can lower it; the
// reader of a checkpoint does not depend on it.
var partLines = 4096

const (
	pushTimeout = 30 * time.Second

	// gitWaitDelay is how long acs waits for the pipes of a stopped git
	// process. A child of git, such as ssh, can keep them open.
	gitWaitDelay = 2 * time.Second
)

// CheckpointRef returns the git ref that holds the checkpoints of the project.
func (p *Project) CheckpointRef() string { return "refs/acs/boards/" + p.Config.Name }

// A CheckpointResult tells what [Project.Checkpoint] did.
type CheckpointResult struct {
	Commit    string
	Events    int
	Unchanged bool
	// Validated is the number of events that the checkpoint validated. It is
	// the events after the previous checkpoint. It is all the events when
	// there is no previous checkpoint, when another version of acs made it, or
	// when the repository does not use SHA-1 object ids.
	Validated int
	// PartsWritten is the number of parts of the log that the checkpoint
	// wrote as new objects. It is zero when the log is unchanged.
	PartsWritten int
	Pushed       bool
}

// ErrNotExtension means that the log does not start with the log of the last
// checkpoint. The log is shorter than the checkpoint, or it is a different
// history.
var ErrNotExtension = errors.New("the log does not continue the last checkpoint")

// Checkpoint commits a snapshot of the log to [Project.CheckpointRef] in the
// git repository that contains the project root. Each checkpoint commit has
// the previous checkpoint as its parent, and its log must start with the log
// of the previous checkpoint, so that the ref only gets longer. The commit
// does not change the index, the working tree or a branch. If push is `true`,
// Checkpoint also pushes the ref to the configured remote.
//
// A development build on a board that is not a fixture returns [ErrLiveBoard]
// and changes nothing ([Project.checkLiveBoard]).
func (p *Project) Checkpoint(ctx context.Context, push bool) (CheckpointResult, error) {
	var res CheckpointResult
	if err := p.checkLiveBoard(); err != nil {
		return res, err
	}
	if _, err := p.git(ctx, nil, "rev-parse", "--git-dir"); err != nil {
		return res, fmt.Errorf("the project root is not in a git repository: %w", err)
	}
	// Read the previous checkpoint before the snapshot. Then a snapshot can
	// only be newer than the checkpoint that it replaces.
	ref := p.CheckpointRef()
	old, _ := p.git(ctx, nil, "rev-parse", "-q", "--verify", ref+"^{commit}")
	var prev previousLog
	if old != "" {
		var err error
		if prev, err = p.readPreviousLog(ctx, old); err != nil {
			return res, err
		}
	}

	var snapshot []byte
	err := p.Log.WithSharedLock(func() error {
		var err error
		snapshot, err = os.ReadFile(p.Log.Path())
		return err
	})
	if err != nil {
		return res, err
	}
	// trusted is the number of bytes of snapshot that need no validation: the
	// log of the previous checkpoint, which was validated when it was made.
	// unchanged is true if snapshot is that log and nothing more, and the next
	// checkpoint can trust it: in a SHA-1 repository, only when this version of
	// acs made the previous checkpoint.
	trusted, unchanged := 0, false
	if old != "" {
		extends := false
		if prev.sha1() {
			extends = prev.isPrefixOf(snapshot)
			if extends && prev.sameVersion {
				trusted = prev.size()
			}
			unchanged = extends && prev.sameVersion && !prev.legacy && len(snapshot) == prev.size()
		} else {
			var oldLog []byte
			if oldLog, err = p.readParts(ctx, prev.parts); err != nil {
				return res, err
			}
			extends = bytes.HasPrefix(snapshot, oldLog)
			unchanged = extends && !prev.legacy && len(snapshot) == len(oldLog)
		}
		if !extends {
			return res, fmt.Errorf("%w %s: the log is shorter, it is a different history, or a line that the last checkpoint holds was edited; examine it, or use acs restore", ErrNotExtension, short(old))
		}
	}
	trustedLines, trustedEvents := 0, 0
	if trusted > 0 && snapshot[trusted-1] == '\n' {
		trustedLines, trustedEvents = eventlog.CountLines(snapshot[:trusted])
	} else {
		trusted = 0
	}
	validated, err := eventlog.ValidateTail(snapshot[trusted:], trustedEvents, trustedLines)
	if err != nil {
		return res, fmt.Errorf("the log is not correct, so it is not checkpointed: %w", err)
	}
	res.Validated = validated
	p.traceLine(checkpointValidatedEnv, strconv.Itoa(validated))
	res.Events = trustedEvents + validated

	if unchanged {
		res.Commit, res.Unchanged = old, true
	} else {
		tree, written, err := p.writeParts(ctx, snapshot, prev)
		if err != nil {
			return res, err
		}
		res.PartsWritten = written
		// A program makes checkpoint commits. A prompt for a signature can only
		// stop the program.
		args := []string{"commit-tree", "--no-gpg-sign", tree, "-m", fmt.Sprintf("checkpoint: %d events\n\n%s%s", res.Events, versionTrailer, version.Version)}
		if old != "" {
			args = append(args, "-p", old)
		}
		commit, err := p.git(ctx, nil, args...)
		if err != nil {
			return res, err
		}
		// With the previous value, the update stops if a different process
		// changed the ref after this process read it.
		if _, err := p.git(ctx, nil, "update-ref", ref, commit, old); err != nil {
			return res, err
		}
		res.Commit = commit
	}
	if push {
		if _, err := p.PushCheckpoint(ctx); err != nil {
			return res, err
		}
		res.Pushed = true
	}
	return res, nil
}

// versionTrailer starts the line of a checkpoint's commit message that names
// the version of acs that made it.
const versionTrailer = "acs-version: "

// A logPart is one blob of the log in the tree of a checkpoint: its object id
// and its size.
type logPart struct {
	id   string
	size int
}

// previousLog is what the previous checkpoint holds of the log: the id and the
// size of each blob, and whether the version of acs that made it is this one.
// legacy is true when the checkpoint holds the whole log as one blob named
// [LogFile], the form that earlier versions made, and not as parts.
type previousLog struct {
	parts       []logPart
	legacy      bool
	sameVersion bool
}

// partName returns the name of the part with the zero-based number n.
func partName(n int) string { return fmt.Sprintf("%06d", n) }

// size returns the size of the log that the previous checkpoint holds.
func (l previousLog) size() int {
	n := 0
	for _, part := range l.parts {
		n += part.size
	}
	return n
}

// readPreviousLog reads the id and the size of each blob of the log of the
// checkpoint commit, and the version in its message. It does not read the
// content of the log.
func (p *Project) readPreviousLog(ctx context.Context, commit string) (previousLog, error) {
	var prev previousLog
	out, err := p.gitBytes(ctx, nil, "ls-tree", "--full-tree", "-l", "-z", commit)
	if err != nil {
		return prev, err
	}
	for _, entry := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		header, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 4 || fields[1] != "blob" {
			return prev, fmt.Errorf("the checkpoint %s holds an entry that is not a part of the log: %q", short(commit), entry)
		}
		size, err := strconv.Atoi(fields[3])
		if err != nil {
			return prev, fmt.Errorf("the checkpoint %s holds an entry with no size: %q", short(commit), entry)
		}
		switch {
		case name == LogFile && len(prev.parts) == 0:
			prev.legacy = true
		case prev.legacy || name != partName(len(prev.parts)):
			return prev, fmt.Errorf("the checkpoint %s holds the entry %q where it should hold the part %s", short(commit), name, partName(len(prev.parts)))
		}
		prev.parts = append(prev.parts, logPart{id: fields[2], size: size})
	}
	if len(prev.parts) == 0 || prev.legacy && len(prev.parts) != 1 {
		return prev, fmt.Errorf("the checkpoint %s holds no %s", short(commit), LogFile)
	}
	message, err := p.git(ctx, nil, "show", "-s", "--format=%B", commit)
	if err != nil {
		return prev, err
	}
	prev.sameVersion = strings.Contains("\n"+message+"\n", "\n"+versionTrailer+version.Version+"\n")
	return prev, nil
}

// sha1 reports whether the ids of the previous log are SHA-1 object ids, which
// [previousLog.isPrefixOf] can compute.
func (l previousLog) sha1() bool { return len(l.parts[0].id) == sha1.Size*2 }

// blobID returns the id that git, in a SHA-1 repository, gives to a blob with
// the content data.
func blobID(data []byte) string {
	h := sha1.New() //nolint:gosec // The id is git's own object id.
	_, _ = fmt.Fprintf(h, "blob %d\x00", len(data))
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// isPrefixOf reports whether the previous log is the first bytes of snapshot.
// It computes, part by part, the blob id that git gives to the bytes of
// snapshot at the place of the part, and compares it with the id of the part.
func (l previousLog) isPrefixOf(snapshot []byte) bool {
	offset := 0
	for _, part := range l.parts {
		if offset+part.size > len(snapshot) || blobID(snapshot[offset:offset+part.size]) != part.id {
			return false
		}
		offset += part.size
	}
	return true
}

// splitParts cuts the log into parts of [partLines] lines. The last part has
// the rest. An empty log is one empty part.
func splitParts(log []byte) [][]byte {
	var parts [][]byte
	for len(log) > 0 {
		end, lines := 0, 0
		for end < len(log) && lines < partLines {
			i := bytes.IndexByte(log[end:], '\n')
			if i < 0 {
				end = len(log)
				break
			}
			end += i + 1
			lines++
		}
		parts = append(parts, log[:end])
		log = log[end:]
	}
	if len(parts) == 0 {
		parts = [][]byte{nil}
	}
	return parts
}

// writeParts writes the parts of snapshot that the previous checkpoint does
// not hold as objects, and the tree of all parts. It returns the id of the tree
// and the number of parts that it wrote. The caller has proved that snapshot
// starts with the previous log. So a part that starts where the old part of the
// same number starts, and has its size, has its bytes and its id.
func (p *Project) writeParts(ctx context.Context, snapshot []byte, prev previousLog) (string, int, error) {
	var tree strings.Builder
	written := 0
	same := !prev.legacy
	for i, part := range splitParts(snapshot) {
		var id string
		if same && i < len(prev.parts) && len(part) == prev.parts[i].size {
			id = prev.parts[i].id
		} else {
			same = false
			var err error
			if id, err = p.git(ctx, part, "hash-object", "-w", "--stdin"); err != nil {
				return "", 0, err
			}
			written++
		}
		fmt.Fprintf(&tree, "100644 blob %s\t%s\n", id, partName(i))
	}
	id, err := p.git(ctx, []byte(tree.String()), "mktree")
	return id, written, err
}

// readParts returns the concatenation of the blobs of parts.
func (p *Project) readParts(ctx context.Context, parts []logPart) ([]byte, error) {
	var ids strings.Builder
	for _, part := range parts {
		ids.WriteString(part.id + "\n")
	}
	out, err := p.gitBytes(ctx, []byte(ids.String()), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	var log []byte
	for _, part := range parts {
		header, rest, ok := bytes.Cut(out, []byte("\n"))
		fields := strings.Fields(string(header))
		if !ok || len(fields) != 3 || fields[1] != "blob" || fields[2] != strconv.Itoa(part.size) || len(rest) < part.size+1 {
			return nil, fmt.Errorf("git cat-file did not return the blob %s: %q", part.id, header)
		}
		log = append(log, rest[:part.size]...)
		out = rest[part.size+1:]
	}
	return log, nil
}

// HasRemoteCheckpoint reports whether [Project.CheckpointRef] already
// exists on the project's own configured remote. [Project.Checkpoint]
// only ever pushes that ref, never removes it, so a project with one is
// genuinely shared: `acs check` reads this to warn when [Config.Fixture]
// lingers on a project that is no longer, or never was, a scratch board.
// It reports false, with no error, for any failure — no remote, no
// network, no git repository at all — because this is a best-effort
// warning, not a check the caller should fail on.
func (p *Project) HasRemoteCheckpoint(ctx context.Context) bool {
	out, err := p.git(ctx, nil, "ls-remote", "--exit-code", p.Config.RemoteName(), p.CheckpointRef())
	return err == nil && out != ""
}

// A RestoreResult tells what [Project.Restore] did.
type RestoreResult struct {
	Events     int
	LocalAhead bool
	FromLocal  bool
}

// Restore writes the log of the newest checkpoint to the project root.
//
// Restore fetches the checkpoint ref from the remote and compares it with the
// local checkpoint ref. The newer of the two is the source. The local ref is
// newer if it has checkpoints that the push did not send. If the two refs
// have different histories, Restore returns an error and changes nothing.
//
// Restore writes the source log only if the local log is missing, or if the
// local log is a prefix of the source log. If the local log has events that
// the source log does not have, Restore changes nothing. If the two logs are
// different in a shared event, Restore returns an error.
//
// A development build on a board that is not a fixture returns [ErrLiveBoard]
// before the fetch ([Project.checkLiveBoard]).
func (p *Project) Restore(ctx context.Context) (RestoreResult, error) {
	var res RestoreResult
	if err := p.checkLiveBoard(); err != nil {
		return res, err
	}
	ref := p.CheckpointRef()
	tmp := "refs/acs/fetched/" + p.Config.Name
	fctx, cancel := context.WithTimeout(ctx, pushTimeout)
	defer cancel()
	if _, err := p.git(fctx, nil, "fetch", "--quiet", p.Config.RemoteName(), "+"+ref+":"+tmp); err != nil {
		return res, err
	}
	defer func() { _, _ = p.git(context.Background(), nil, "update-ref", "-d", tmp) }()
	fetched, err := p.git(ctx, nil, "rev-parse", tmp)
	if err != nil {
		return res, err
	}
	local, _ := p.git(ctx, nil, "rev-parse", "-q", "--verify", ref+"^{commit}")

	source := fetched
	switch {
	case local == "" || local == fetched:
	case p.isAncestor(ctx, local, fetched):
	case p.isAncestor(ctx, fetched, local):
		source, res.FromLocal = local, true
	default:
		return res, fmt.Errorf("the local ref %s and the remote ref %s have different histories", short(local), short(fetched))
	}

	stored, err := p.readPreviousLog(ctx, source)
	if err != nil {
		return res, err
	}
	content, err := p.readParts(ctx, stored.parts)
	if err != nil {
		return res, err
	}
	if _, err := eventlog.Validate(content); err != nil {
		return res, fmt.Errorf("the checkpoint %s is not a correct log: %w", short(source), err)
	}
	err = p.Log.Extend(func(current []byte) ([]byte, error) {
		switch {
		case bytes.HasPrefix(content, current):
			res.Events = bytes.Count(content, []byte("\n"))
			return content, nil
		case bytes.HasPrefix(current, content):
			res.LocalAhead = true
			res.Events = bytes.Count(current, []byte("\n"))
			return current, nil
		}
		return nil, errors.New("the local log and the checkpoint are different in a shared event; they are two different histories")
	})
	if err != nil {
		return res, err
	}
	if source == fetched && local != fetched {
		if _, err := p.git(ctx, nil, "update-ref", ref, fetched, local); err != nil {
			return res, err
		}
	}
	return res, p.Render()
}

// isAncestor reports whether commit a is an ancestor of commit b.
func (p *Project) isAncestor(ctx context.Context, a, b string) bool {
	_, err := p.git(ctx, nil, "merge-base", "--is-ancestor", a, b)
	return err == nil
}

func (p *Project) git(ctx context.Context, stdin []byte, args ...string) (string, error) {
	out, err := p.gitBytes(ctx, stdin, args...)
	return strings.TrimSpace(string(out)), err
}

func (p *Project) gitBytes(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", p.Root}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.WaitDelay = gitWaitDelay
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}
