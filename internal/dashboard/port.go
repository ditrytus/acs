package dashboard

import (
	"fmt"
	"hash/fnv"
)

// PortRangeStart and PortRangeSize bound the ports [DefaultPort] derives:
// 7300 through 7999.
const (
	PortRangeStart = 7300
	PortRangeSize  = 700
)

// DefaultPort returns the port `acs dashboard` listens on when the caller
// gives none: a stable hash of the project name, into [PortRangeStart],
// [PortRangeStart]+[PortRangeSize]). The same name always gives the same
// port, so a human's browser bookmark and shell history keep working across
// runs; two different names can still collide, in which case `acs
// dashboard` names `--port` as the way out.
func DefaultPort(name string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return PortRangeStart + int(h.Sum32()%PortRangeSize)
}

// Address returns the URL of a dashboard that listens on port.
func Address(port int) string {
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}
