package dashboard

import (
	"os"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/testenv"
)

func TestMain(m *testing.M) {
	testenv.ClearACS()
	board.PushStarter = func(*board.Project) error { return nil }
	os.Exit(testenv.RunWithStateHome(m.Run))
}
