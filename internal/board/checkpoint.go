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
)

const pushTimeout = 30 * time.Second

// CheckpointRef returns the git ref that holds the checkpoints of the project.
func (p *Project) CheckpointRef() string { return "refs/acs/boards/" + p.Config.Name }

// A CheckpointResult tells what [Project.Checkpoint] did.
type CheckpointResult struct {
	Commit    string
	Events    int
	Unchanged bool
	Pushed    bool
}

// Checkpoint commits a snapshot of the log to [Project.CheckpointRef] in the
// git repository that contains the project root. Each checkpoint commit has
// the previous checkpoint as its parent. The commit does not change the index,
// the working tree or a branch. If push is `true`, Checkpoint also pushes
// the ref to the configured remote.
func (p *Project) Checkpoint(ctx context.Context, push bool) (CheckpointResult, error) {
	var res CheckpointResult
	if _, err := p.git(ctx, nil, "rev-parse", "--git-dir"); err != nil {
		return res, fmt.Errorf("the project root is not in a git repository: %w", err)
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
	res.Events = bytes.Count(snapshot, []byte("\n"))

	blob, err := p.git(ctx, snapshot, "hash-object", "-w", "--stdin")
	if err != nil {
		return res, err
	}
	tree, err := p.git(ctx, []byte("100644 blob "+blob+"\t"+LogFile+"\n"), "mktree")
	if err != nil {
		return res, err
	}
	ref := p.CheckpointRef()
	old, _ := p.git(ctx, nil, "rev-parse", "-q", "--verify", ref+"^{commit}")
	if old != "" {
		oldTree, err := p.git(ctx, nil, "rev-parse", old+"^{tree}")
		if err != nil {
			return res, err
		}
		if oldTree == tree {
			res.Commit, res.Unchanged = old, true
		}
	}
	if !res.Unchanged {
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
		if _, err := p.git(pctx, nil, "push", "--quiet", p.Config.RemoteName(), ref+":"+ref); err != nil {
			return res, fmt.Errorf("the checkpoint %s is local, but the push failed: %w", short(res.Commit), err)
		}
		res.Pushed = true
	}
	return res, nil
}

// A RestoreResult tells what [Project.Restore] did.
type RestoreResult struct {
	Events     int
	LocalAhead bool
}

// Restore fetches the checkpoint ref from the remote and writes its log to
// the project root. It writes only if the local log is missing, or if the
// local log is a prefix of the fetched log. If the local log has events that
// the fetched log does not have, Restore changes nothing. If the two logs
// are different in a shared event, Restore returns an error.
func (p *Project) Restore(ctx context.Context) (RestoreResult, error) {
	var res RestoreResult
	ref := p.CheckpointRef()
	tmp := "refs/acs/fetched/" + p.Config.Name
	fctx, cancel := context.WithTimeout(ctx, pushTimeout)
	defer cancel()
	if _, err := p.git(fctx, nil, "fetch", "--quiet", p.Config.RemoteName(), "+"+ref+":"+tmp); err != nil {
		return res, err
	}
	defer p.git(ctx, nil, "update-ref", "-d", tmp)
	fetched, err := p.gitBytes(ctx, nil, "cat-file", "blob", tmp+":"+LogFile)
	if err != nil {
		return res, err
	}
	commit, err := p.git(ctx, nil, "rev-parse", tmp)
	if err != nil {
		return res, err
	}
	err = p.Log.Replace(func(current []byte) ([]byte, error) {
		switch {
		case bytes.HasPrefix(fetched, current):
			res.Events = bytes.Count(fetched, []byte("\n"))
			return fetched, nil
		case bytes.HasPrefix(current, fetched):
			res.LocalAhead = true
			res.Events = bytes.Count(current, []byte("\n"))
			return current, nil
		}
		return nil, errors.New("the local log and the checkpoint differ in a shared event; they belong to two different histories")
	})
	if err != nil {
		return res, err
	}
	if !res.LocalAhead {
		if _, err := p.git(ctx, nil, "update-ref", ref, commit); err != nil {
			return res, err
		}
	}
	return res, p.Render()
}

func (p *Project) git(ctx context.Context, stdin []byte, args ...string) (string, error) {
	out, err := p.gitBytes(ctx, stdin, args...)
	return strings.TrimSpace(string(out)), err
}

func (p *Project) gitBytes(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", p.Root}, args...)...)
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
