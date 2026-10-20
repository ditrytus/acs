package board

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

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
	Pushed    bool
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
func (p *Project) Checkpoint(ctx context.Context, push bool) (CheckpointResult, error) {
	var res CheckpointResult
	if _, err := p.git(ctx, nil, "rev-parse", "--git-dir"); err != nil {
		return res, fmt.Errorf("the project root is not in a git repository: %w", err)
	}
	// Read the previous checkpoint before the snapshot. Then a snapshot can
	// only be newer than the checkpoint that it replaces.
	ref := p.CheckpointRef()
	old, _ := p.git(ctx, nil, "rev-parse", "-q", "--verify", ref+"^{commit}")
	var oldLog []byte
	if old != "" {
		var err error
		if oldLog, err = p.gitBytes(ctx, nil, "cat-file", "blob", old+":"+LogFile); err != nil {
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
	if res.Events, err = eventlog.Validate(snapshot); err != nil {
		return res, fmt.Errorf("the log is not correct, so it is not checkpointed: %w", err)
	}
	if !bytes.HasPrefix(snapshot, oldLog) {
		return res, fmt.Errorf("%w %s: the log is shorter or it is a different history; examine it, or use acs restore", ErrNotExtension, short(old))
	}

	if len(snapshot) == len(oldLog) {
		res.Commit, res.Unchanged = old, true
	} else {
		blob, err := p.git(ctx, snapshot, "hash-object", "-w", "--stdin")
		if err != nil {
			return res, err
		}
		tree, err := p.git(ctx, []byte("100644 blob "+blob+"\t"+LogFile+"\n"), "mktree")
		if err != nil {
			return res, err
		}
		// A program makes checkpoint commits. A prompt for a signature can only
		// stop the program.
		args := []string{"commit-tree", "--no-gpg-sign", tree, "-m", fmt.Sprintf("checkpoint: %d events", res.Events)}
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
		pctx, cancel := context.WithTimeout(ctx, pushTimeout)
		defer cancel()
		// The push is for a side ref, not for code, so the hooks of the
		// repository do not apply to it.
		if _, err := p.git(pctx, nil, "push", "--quiet", "--no-verify", p.Config.RemoteName(), ref+":"+ref); err != nil {
			return res, fmt.Errorf("the checkpoint %s is local, but the push failed: %w", short(res.Commit), err)
		}
		res.Pushed = true
	}
	return res, nil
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
func (p *Project) Restore(ctx context.Context) (RestoreResult, error) {
	var res RestoreResult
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

	content, err := p.gitBytes(ctx, nil, "cat-file", "blob", source+":"+LogFile)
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
