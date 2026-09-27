//go:build darwin

package board

import (
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// processStartTimeLayout matches `ps -o lstart=`'s fixed text output, for
// example "Fri Sep 26 15:43:00 2026".
const processStartTimeLayout = "Mon Jan  2 15:04:05 2006"

// osProcessStartTime asks ps for the start time the kernel recorded for
// pid. Darwin has no /proc; reading a kinfo_proc through sysctl needs
// either cgo or hand-rolled struct offsets that break across OS releases,
// while ps already does that translation, on every Mac this binary runs
// on. ok is false, with no error, once ps reports no such process.
func osProcessStartTime(pid int) (time.Time, bool, error) {
	out, err := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		if _, isExit := err.(*exec.ExitError); isExit {
			return time.Time{}, false, nil
		}
		return time.Time{}, false, err
	}
	line := strings.TrimSpace(string(out))
	if line == "" {
		return time.Time{}, false, nil
	}
	t, err := time.ParseInLocation(processStartTimeLayout, line, time.Local)
	if err != nil {
		return time.Time{}, false, err
	}
	return t, true, nil
}
