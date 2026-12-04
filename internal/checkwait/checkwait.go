// Package checkwait is the contract of the file in which the command of a
// check reports how long it waited for its turn to run. The engine does not
// count that wait against the time limit of the check.
//
// The file holds the total wait until now, as one number of seconds.
package checkwait

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// Env names the environment variable that holds the path of the file.
const Env = "ACS_CHECK_WAIT_FILE"

// Max is the longest wait that a check can have. The engine stops a command
// that reports more.
const Max = 2 * time.Hour

// Read returns the wait that the file at path holds. A file that is not
// there, or does not hold a finite number of zero or more, holds no wait.
// For each wait longer than [Max], Read returns the same duration, one second
// longer than Max.
func Read(path string) time.Duration {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
	if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		return 0
	}
	if seconds > Max.Seconds() {
		return Max + time.Second
	}
	return time.Duration(seconds * float64(time.Second))
}

// Write replaces the file at path with the wait, in one step, so that a
// reader never sees a part of the number.
func Write(path string, wait time.Duration) error {
	next := path + ".next"
	if err := os.WriteFile(next, fmt.Appendf(nil, "%.1f\n", wait.Seconds()), 0o600); err != nil {
		return err
	}
	return os.Rename(next, path)
}
