package board

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// refuseRemote makes the remote refuse every push.
func refuseRemote(t *testing.T, remote string) {
	t.Helper()
	hook := filepath.Join(remote, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho refused >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// slowRemote makes the remote take delay to answer each push.
func slowRemote(t *testing.T, remote, delay string) {
	t.Helper()
	hook := filepath.Join(remote, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nsleep "+delay+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// grow adds an event to the log, so that the next checkpoint is a new commit.
func grow(t *testing.T, p *Project, title string) {
	t.Helper()
	if _, err := p.CreateTask(human, NewTask{Title: title, Type: "feature"}); err != nil {
		t.Fatal(err)
	}
}

func TestPushCheckpointRecordsASuccessfulPush(t *testing.T) {
	t.Parallel()
	p, _ := gitProject(t)
	ctx := context.Background()
	res, err := p.Checkpoint(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if behind, err := p.RemoteBehind(ctx); err != nil || !behind {
		t.Fatalf("RemoteBehind before any push = %v, %v; want true, nil", behind, err)
	}
	if _, err := p.PushCheckpoint(ctx); err != nil {
		t.Fatal(err)
	}
	rec, ok, err := p.ReadPushRecord()
	if err != nil || !ok {
		t.Fatalf("ReadPushRecord = %v, %v, %v", rec, ok, err)
	}
	if rec.Commit != res.Commit || rec.Error != "" || rec.Ended.IsZero() {
		t.Errorf("record after a push = %+v, want commit %s, no error, an end time", rec, res.Commit)
	}
	if behind, _ := p.RemoteBehind(ctx); behind {
		t.Error("RemoteBehind after the push = true, want false")
	}
}

func TestPushCheckpointRecordsAFailedPushOnOneLine(t *testing.T) {
	t.Parallel()
	p, remote := gitProject(t)
	ctx := context.Background()
	refuseRemote(t, remote)
	if _, err := p.Checkpoint(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err := p.PushCheckpoint(ctx); err == nil {
		t.Fatal("PushCheckpoint to a remote that refuses = nil error")
	}
	rec, ok, err := p.ReadPushRecord()
	if err != nil || !ok {
		t.Fatalf("ReadPushRecord = %v, %v", ok, err)
	}
	if !strings.Contains(rec.Error, "refused") || strings.Contains(rec.Error, "\n") {
		t.Errorf("record error = %q, want one line that says refused", rec.Error)
	}
}

func TestPushCheckpointLeavesTheRecordOfANewerCheckpoint(t *testing.T) {
	t.Parallel()
	p, _ := gitProject(t)
	ctx := context.Background()
	first, err := p.Checkpoint(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	grow(t, p, "later")
	second, err := p.Checkpoint(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	// A command announced the second checkpoint while a push that holds the
	// first still runs: the record names the second, with no end.
	if err := p.writePushRecord(PushRecord{Commit: second.Commit, Started: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	git(t, p.Root, "update-ref", p.CheckpointRef(), first.Commit)
	if _, err := p.PushCheckpoint(ctx); err != nil {
		t.Fatal(err)
	}
	rec, _, _ := p.ReadPushRecord()
	if rec.Commit != second.Commit || !rec.Ended.IsZero() {
		t.Errorf("record = %+v, want the second checkpoint still open: an older push changes nothing", rec)
	}
}

func TestPushCheckpointClosesAnOlderRecordThatNoPushWillClose(t *testing.T) {
	t.Parallel()
	p, remote := gitProject(t)
	ctx := context.Background()
	older, err := p.Checkpoint(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	grow(t, p, "newer")
	if _, err := p.Checkpoint(ctx, false); err != nil {
		t.Fatal(err)
	}
	refuseRemote(t, remote)
	// The record names the older checkpoint with no end, as after a command
	// whose process was replaced by a push of the newer one.
	if err := p.writePushRecord(PushRecord{Commit: older.Commit, Started: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.PushCheckpoint(ctx); err == nil {
		t.Fatal("PushCheckpoint to a remote that refuses = nil error")
	}
	rec, _, _ := p.ReadPushRecord()
	if rec.Ended.IsZero() || rec.Error == "" {
		t.Errorf("record = %+v, want it closed with the error of the push", rec)
	}
}

func TestPushesAtOnceLeaveTheRemoteAtTheNewestCheckpoint(t *testing.T) {
	t.Parallel()
	p, remote := gitProject(t)
	ctx := context.Background()
	slowRemote(t, remote, "1")
	if _, err := p.Checkpoint(ctx, false); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	start := func() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := p.PushCheckpoint(ctx); err != nil {
				t.Errorf("PushCheckpoint = %v", err)
			}
		}()
	}
	start()
	time.Sleep(300 * time.Millisecond)
	grow(t, p, "newer")
	newest, err := p.Checkpoint(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	start()
	wg.Wait()
	if got := git(t, remote, "rev-parse", p.CheckpointRef()); got != newest.Commit {
		t.Errorf("remote ref = %s, want the newest checkpoint %s", got, newest.Commit)
	}
}

func TestPushRecordRunsForADeadlineOnly(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	rec := PushRecord{Commit: "abc", Started: now}
	if !rec.Running(now) {
		t.Error("a record with no end that started now is not running")
	}
	if rec.Running(now.Add(pushDeadline)) {
		t.Error("a record with no end that started a whole deadline ago is still running")
	}
	rec.Ended = now
	if rec.Running(now) {
		t.Error("a record with an end is running")
	}
}

func TestPushFilesAreIgnoredByGit(t *testing.T) {
	t.Parallel()
	p, _ := gitProject(t)
	if ignored, names := p.PushFilesIgnored(context.Background()); !ignored {
		t.Errorf("PushFilesIgnored = false, want the entries %v written by init", names)
	}
	if err := os.WriteFile(filepath.Join(p.Root, ".gitignore"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if ignored, _ := p.PushFilesIgnored(context.Background()); ignored {
		t.Error("PushFilesIgnored = true with an empty .gitignore")
	}
}

func TestPushEnvDropsTheAgentSession(t *testing.T) {
	t.Parallel()
	got := pushEnv([]string{"PATH=/bin", "ACS_AGENT=developer", "ACS_TASK=T-1", "ACS_PROMPT_FILE=f", "ACS_PROMPT_HASH=h", "ACS_BACKEND=none", "HOME=/h"})
	want := []string{"PATH=/bin", "ACS_BACKEND=none", "HOME=/h"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("pushEnv = %v, want %v", got, want)
	}
}

// This test replaces PushStarter, a package variable, so it is not parallel.
func TestStartPushWritesTheRecordAndStartsTheProcess(t *testing.T) {
	p, _ := gitProject(t)
	ctx := context.Background()
	res, err := p.Checkpoint(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	started := 0
	old := PushStarter
	PushStarter = func(*Project) error { started++; return nil }
	t.Cleanup(func() { PushStarter = old })
	if err := p.StartPush(ctx); err != nil {
		t.Fatal(err)
	}
	rec, ok, _ := p.ReadPushRecord()
	if started != 1 || !ok || rec.Commit != res.Commit || !rec.Ended.IsZero() {
		t.Errorf("started = %d, record = %+v (%v), want one start and an open record for %s", started, rec, ok, res.Commit)
	}
}
