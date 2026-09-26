//go:build linux

package board

import (
	"errors"
	"os"
	"strconv"
	"time"
)

// osProcessStartTime reads the start time the kernel recorded for pid from
// the mtime of its /proc/PID entry. procfs creates that entry the instant
// the process starts and never touches it again, so its mtime is the
// process's start time, with no need to convert /proc/PID/stat's own
// clock-tick start-time field, which would need sysconf(_SC_CLK_TCK) — not
// available from Go without cgo. ok is false, with no error, once
// /proc/PID is gone.
func osProcessStartTime(pid int) (time.Time, bool, error) {
	info, err := os.Stat("/proc/" + strconv.Itoa(pid))
	if errors.Is(err, os.ErrNotExist) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return info.ModTime(), true, nil
}
