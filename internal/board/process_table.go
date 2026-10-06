package board

import (
	"os/exec"
	"strconv"
	"strings"

	"github.com/ditrytus/acs/internal/harness"
)

// processTable lists the running processes of the current user.
func (p *Project) processTable() ([]harness.Process, error) {
	if p.processTableFunc != nil {
		return p.processTableFunc()
	}
	return osProcessTable()
}

// osProcessTable lists the processes of the current user with ps, which
// reports the pid and the command line on darwin and linux. -x includes the
// processes that have no controlling terminal.
func osProcessTable() ([]harness.Process, error) {
	raw, err := exec.Command("ps", "-x", "-o", "pid=,args=").Output()
	if err != nil {
		return nil, err
	}
	var out []harness.Process
	for line := range strings.SplitSeq(string(raw), "\n") {
		pidText, args, _ := strings.Cut(strings.TrimSpace(line), " ")
		pid, err := strconv.Atoi(pidText)
		if err != nil {
			continue
		}
		out = append(out, harness.Process{PID: pid, Args: strings.TrimSpace(args)})
	}
	return out, nil
}
