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
	// pushRunningSlack is how long after [pushTimeout] a push that has no end
	// time can still be at work.
	pushRunningSlack = 10 * time.Second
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

// Running reports whether the push has no end and can still be at work.
func (r PushRecord) Running(now time.Time) bool {
	return r.Ended.IsZero() && now.Sub(r.Started) < pushTimeout+pushRunningSlack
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
	if err := ensureIgnored(p.Root, pushIgnored...); err != nil {
		return err
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(p.Root, pushTempPrefix+"*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(append(data, '\n'))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o644)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(p.Root, PushFile))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// PushCheckpoint pushes [Project.CheckpointRef] to the configured remote and
// records the result in [PushFile]. It returns the commit that it pushed.
//
// Pushes of one project run one at a time: a push that waits for another
// pushes the ref as it is when its turn comes, so the remote ends at the newest
// checkpoint, and a push that has nothing new to send is quick. Two pushes at
// once to the same ref would let the later one fail on the lock of the remote
// ref.
//
// The record names the newest commit that a command announced. A push writes
// its end to the record only if the record still names the commit that the
// push sent and has no end. An older push that ends later changes nothing.
func (p *Project) PushCheckpoint(ctx context.Context) (string, error) {
	unlock, err := p.lockPush()
	if err != nil {
		return "", err
	}
	defer unlock()
	ref := p.CheckpointRef()
	commit := p.LocalCheckpoint(ctx)
	if commit == "" {
		return "", fmt.Errorf("there is no checkpoint %s to push", ref)
	}
	rec := PushRecord{Commit: commit, Started: time.Now().UTC()}
	if cur, ok, _ := p.ReadPushRecord(); !ok || !cur.Running(rec.Started) {
		if err := p.writePushRecord(rec); err != nil {
			return commit, err
		}
	}
	pctx, cancel := context.WithTimeout(ctx, pushTimeout)
	defer cancel()
	// The push is for a side ref, not for code, so the hooks of the
	// repository do not apply to it.
	_, perr := p.git(pctx, nil, "push", "--quiet", "--no-verify", p.Config.RemoteName(), ref+":"+ref)
	if perr != nil && p.remoteHas(ctx, commit) {
		perr = nil
	}
	rec.Ended = time.Now().UTC()
	if perr != nil {
		rec.Error = strings.Join(strings.Fields(perr.Error()), " ")
	}
	if cur, ok, err := p.ReadPushRecord(); err == nil && ok && cur.Commit == commit && cur.Ended.IsZero() {
		if err := p.writePushRecord(rec); err != nil && perr == nil {
			return commit, err
		}
	}
	if perr != nil {
		return commit, fmt.Errorf("the checkpoint %s is local, but the push failed: %w", short(commit), perr)
	}
	return commit, nil
}

// lockPush waits for the lock of the pushes of the project, and returns the
// function that releases it.
func (p *Project) lockPush() (func(), error) {
	f, err := os.OpenFile(filepath.Join(p.Root, pushLockFile), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = f.Close() }, nil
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
// or "" when the remote has no such ref.
func (p *Project) RemoteCheckpoint(ctx context.Context) (string, error) {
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

// StartPush starts the push of the local checkpoint as a process of its own
// and returns without waiting for it. The process is `acs checkpoint
// --push-only`; it writes its result to [PushFile]. A process that is not an
// acs binary, such as a test, starts nothing.
func (p *Project) StartPush(ctx context.Context) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if strings.HasSuffix(exe, ".test") {
		return nil
	}
	commit := p.LocalCheckpoint(ctx)
	if commit == "" {
		return nil
	}
	if err := p.writePushRecord(PushRecord{Commit: commit, Started: time.Now().UTC()}); err != nil {
		return err
	}
	cmd := exec.Command(exe, "-C", p.Root, "checkpoint", "--push-only")
	cmd.Dir = p.Root
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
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
