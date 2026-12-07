package board

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPushCheckpointRecordsSuccessAndFailure(t *testing.T) {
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

func TestPushCheckpointRecordsAFailedPush(t *testing.T) {
	t.Parallel()
	p, remote := gitProject(t)
	ctx := context.Background()
	hook := filepath.Join(remote, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho refused >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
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

func TestPushRecordRunningWindow(t *testing.T) {
	t.Parallel()
	p, _ := gitProject(t)
	if err := p.writePushRecord(PushRecord{Commit: "abc", Started: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	rec, _, _ := p.ReadPushRecord()
	if !rec.Running(time.Now().UTC()) {
		t.Error("a record with no end that started now is not running")
	}
	if rec.Running(time.Now().UTC().Add(pushTimeout + pushRunningSlack + 1)) {
		t.Error("a record with no end that started long ago is still running")
	}
	if ignored, _ := p.PushFilesIgnored(context.Background()); !ignored {
		t.Error("PushFilesIgnored = false after a record was written, want the files ignored")
	}
}
