package dashboard

import (
	"os"
	"testing"

	"github.com/ditrytus/acs/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.RunWithStateHome(m.Run))
}
