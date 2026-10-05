package board

import (
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/ditrytus/acs/internal/harness"
)

// maxAncestors bounds the walk up the process tree, so a loop in the table
// cannot hold it.
const maxAncestors = 32

// processAncestors returns the processes above this one, nearest first.
func (p *Project) processAncestors() ([]harness.Process, error) {
	if p.ancestorsFunc != nil {
		return p.ancestorsFunc()
	}
	return osProcessAncestors(os.Getppid())
}

// osProcessAncestors walks up the process tree from pid with ps, which
// reports the parent and the command line on every platform that acs runs on.
func osProcessAncestors(pid int) ([]harness.Process, error) {
	var out []harness.Process
	for range maxAncestors {
		if pid <= 1 {
			break
		}
		raw, err := exec.Command("ps", "-o", "ppid=,args=", "-p", strconv.Itoa(pid)).Output()
		if err != nil {
			if _, isExit := err.(*exec.ExitError); isExit {
				break
			}
			return out, err
		}
		line := strings.TrimSpace(string(raw))
		ppidText, args, _ := strings.Cut(line, " ")
		out = append(out, harness.Process{PID: pid, Args: strings.TrimSpace(args)})
		ppid, err := strconv.Atoi(ppidText)
		if err != nil {
			break
		}
		pid = ppid
	}
	return out, nil
}
