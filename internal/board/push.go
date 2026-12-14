package board

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	// PushFile is the file in the project root that holds the result of the
	// last push of a checkpoint. Git ignores it.
	PushFile = "BOARD.push"
	// pushTempPrefix starts the name of the file that a writer fills before it
	// renames the file to [PushFile].
	pushTempPrefix = "BOARD.push.tmp-"
	// pushLockFile is the file whose lock lets one push of a checkpoint run at a
	// time on a project.
	pushLockFile = "BOARD.push.lock"

	// pushLockWait is how long a push waits for the push that runs before it.
	pushLockWait = pushTimeout
	// remoteProbeTimeout bounds each read of the remote's checkpoint ref.
	remoteProbeTimeout = 10 * time.Second
	// pushDeadline bounds a whole push: the wait for the lock, the push, and
	// the read of the remote ref after a failure.
	pushDeadline = pushLockWait + pushTimeout + remoteProbeTimeout
)

// pushIgnored lists what git must ignore for the result of a push.
var pushIgnored = []string{PushFile, pushLockFile, pushTempPrefix + "*"}

// A PushRecord is the content of [PushFile]: the last push of a checkpoint
// that started.
type PushRecord struct {
	// Commit is the checkpoint commit that the push sends.
	Commit  string    `json:"commit"`
	Started time.Time `json:"started"`
	// Ended is the zero time while the push runs.
	Ended time.Time `json:"ended"`
	// Error is empty when the push succeeded.
	Error string `json:"error,omitempty"`
}

// Running reports whether the push has no end and started less than
// [pushDeadline] before now: a push that started earlier has ended or died.
func (r PushRecord) Running(now time.Time) bool {
	return r.Ended.IsZero() && now.Sub(r.Started) < pushDeadline
}

// ReadPushRecord returns the record of the last push. ok is false when the
// project has none.
func (p *Project) ReadPushRecord() (rec PushRecord, ok bool, err error) {
	data, err := os.ReadFile(filepath.Join(p.Root, PushFile))
	if errors.Is(err, os.ErrNotExist) {
		return rec, false, nil
	}
	if err != nil {
		return rec, false, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return rec, false, fmt.Errorf("%s is not a push record: %w", PushFile, err)
	}
	return rec, true, nil
}

func (p *Project) writePushRecord(rec PushRecord) error {
	// A .gitignore that cannot be written must not stop the push: acs check
	// warns when git does not ignore the files.
	_ = ensureIgnored(p.Root, pushIgnored...)
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return writeFileAtomicPrefix(p.Root, pushTempPrefix, filepath.Join(p.Root, PushFile), append(data, '\n'))
}

// PushCheckpoint pushes [Project.CheckpointRef] to the configured remote and
// records the result in [PushFile]. It returns the commit that it pushed. The
// whole call ends within [pushDeadline].
//
// Pushes of one project run one at a time: a push that waits for another
// pushes the ref as it is when its turn comes, so the remote ends at the newest
// checkpoint, and a push that has nothing new to send is quick. Two pushes at
// once to the same ref would let the later one fail on the lock of the remote
// ref.
//
// [Project.StartPush] writes the record before its process starts. The record
// then names the commit that the last [Project.StartPush] sent. A push writes
// its end to the record when the record has no end and names the commit that
// the push sent, or an older commit of the same history. An older push that
// ends later finds a newer commit in the record and changes nothing.
//
// A development build on a board that is not a fixture returns [ErrLiveBoard]
// and changes nothing ([Project.checkLiveBoard]).
func (p *Project) PushCheckpoint(ctx context.Context) (string, error) {
	if err := p.checkLiveBoard(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, pushDeadline)
	defer cancel()
	ref := p.CheckpointRef()
	unlock, lerr := p.lockPush(ctx)
	commit := p.LocalCheckpoint(ctx)
	if commit == "" {
		if lerr == nil {
			unlock()
		}
		return "", fmt.Errorf("there is no checkpoint %s to push", ref)
	}
	started := time.Now().UTC()
	rec := PushRecord{Commit: commit, Started: started}
	if lerr == nil {
		defer unlock()
		if cur, ok, _ := p.ReadPushRecord(); !ok || !cur.Running(started) || cur.Commit != commit && !p.isAncestor(ctx, commit, cur.Commit) {
			if err := p.writePushRecord(rec); err != nil {
				return commit, err
			}
		}
	}
	perr := lerr
	if lerr == nil {
		pctx, pcancel := context.WithTimeout(ctx, pushTimeout)
		defer pcancel()
		// The push is for a side ref, not for code, so the hooks of the
		// repository do not apply to it.
		_, perr = p.git(pctx, nil, "push", "--quiet", "--no-verify", p.Config.RemoteName(), ref+":"+ref)
	}
	if perr != nil && p.remoteHas(ctx, commit) {
		perr = nil
	}
	rec.Ended = time.Now().UTC()
	if perr != nil {
		rec.Error = strings.Join(strings.Fields(perr.Error()), " ")
	}
	if cur, ok, err := p.ReadPushRecord(); err == nil && ok && cur.Ended.IsZero() && (cur.Commit == commit || p.isAncestor(ctx, cur.Commit, commit)) {
		rec.Started = cur.Started
		rec.Commit = commit
		if err := p.writePushRecord(rec); err != nil && perr == nil {
			return commit, err
		}
	}
	if perr != nil {
		return commit, fmt.Errorf("the checkpoint %s is local, but the push failed: %w", short(commit), perr)
	}
	return commit, nil
}

// lockPush waits for the lock of the pushes of the project, for at most
// [pushLockWait] and until ctx ends. It returns the function that releases the
// lock.
func (p *Project) lockPush(ctx context.Context) (func(), error) {
	f, err := os.OpenFile(filepath.Join(p.Root, pushLockFile), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(pushLockWait)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { _ = f.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) || time.Now().After(deadline) || ctx.Err() != nil {
			_ = f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) {
				err = fmt.Errorf("waited %s for another push of a checkpoint", pushLockWait)
			}
			return nil, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// remoteHas reports whether the remote's checkpoint ref is commit or a
// descendant of it: a push of an older commit that lost the race to a newer
// push has nothing left to send.
func (p *Project) remoteHas(ctx context.Context, commit string) bool {
	remote, err := p.RemoteCheckpoint(ctx)
	if err != nil || remote == "" {
		return false
	}
	return remote == commit || p.isAncestor(ctx, commit, remote)
}

// RemoteCheckpoint returns the commit that the remote's checkpoint ref has,
// or "" when the remote has no such ref. The read ends within
// [remoteProbeTimeout].
func (p *Project) RemoteCheckpoint(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, remoteProbeTimeout)
	defer cancel()
	out, err := p.git(ctx, nil, "ls-remote", p.Config.RemoteName(), p.CheckpointRef())
	if err != nil {
		return "", err
	}
	f := strings.Fields(out)
	if len(f) == 0 {
		return "", nil
	}
	return f[0], nil
}

// LocalCheckpoint returns the commit of the local checkpoint ref, or "".
func (p *Project) LocalCheckpoint(ctx context.Context) string {
	c, _ := p.git(ctx, nil, "rev-parse", "-q", "--verify", p.CheckpointRef()+"^{commit}")
	return c
}

// RemoteBehind reports whether the remote's checkpoint ref is an ancestor of
// the local one, or is missing while the local one exists.
func (p *Project) RemoteBehind(ctx context.Context) (bool, error) {
	local := p.LocalCheckpoint(ctx)
	if local == "" {
		return false, nil
	}
	remote, err := p.RemoteCheckpoint(ctx)
	if err != nil {
		return false, err
	}
	if remote == "" {
		return true, nil
	}
	return remote != local && p.isAncestor(ctx, remote, local), nil
}

// pushEnv returns environ without the variables that name the agent session
// that ran the command: ACS_AGENT, ACS_TASK, ACS_PROMPT_FILE and
// ACS_PROMPT_HASH.
func pushEnv(environ []string) []string {
	var env []string
	for _, kv := range environ {
		switch name, _, _ := strings.Cut(kv, "="); name {
		case "ACS_AGENT", "ACS_TASK", "ACS_PROMPT_FILE", "ACS_PROMPT_HASH":
		default:
			env = append(env, kv)
		}
	}
	return env
}

// PushStarter starts the process of a push of the checkpoint of p, and
// returns without waiting for it. The default runs `acs checkpoint
// --push-only` as an acs binary of its own. It removes the variables of
// [pushEnv] from the environment of the process, so that the process does not
// take the stale-prompt and version notices of the agent that ran the
// command. A test replaces it.
var PushStarter = func(p *Project) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "-C", p.Root, "checkpoint", "--push-only")
	cmd.Dir = p.Root
	cmd.Env = pushEnv(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// StartPush writes the record of a push of the local checkpoint, and starts
// the process of the push with [PushStarter]. It does not wait for the push.
func (p *Project) StartPush(ctx context.Context) error {
	commit := p.LocalCheckpoint(ctx)
	if commit == "" {
		return nil
	}
	now := time.Now().UTC()
	if cur, ok, _ := p.ReadPushRecord(); !ok || !cur.Running(now) || cur.Commit == commit || !p.isAncestor(ctx, commit, cur.Commit) {
		if err := p.writePushRecord(PushRecord{Commit: commit, Started: now}); err != nil {
			return err
		}
	}
	return PushStarter(p)
}

// PushFilesIgnored reports whether git ignores the files of the pushes, and
// the names that .gitignore must hold if it does not. It reports true when
// the project root is not in a git repository.
func (p *Project) PushFilesIgnored(ctx context.Context) (bool, []string) {
	if _, err := p.git(ctx, nil, "rev-parse", "--git-dir"); err != nil {
		return true, nil
	}
	for _, name := range []string{PushFile, pushLockFile} {
		if _, err := p.git(ctx, nil, "check-ignore", "-q", name); err != nil {
			return false, pushIgnored
		}
	}
	return true, nil
}
