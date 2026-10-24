package board

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// OtelCursorFile is the file, relative to [PromptDir], that holds the
// sequence of the last event whose spans `acs otel` exported.
const OtelCursorFile = "otel-cursor"

func (p *Project) otelCursorPath() string {
	return filepath.Join(p.Root, PromptDir, OtelCursorFile)
}

// ReadOtelCursor returns the sequence stored for the exporter, 0 when it has
// none yet.
func (p *Project) ReadOtelCursor() (int, error) {
	data, err := os.ReadFile(p.otelCursorPath())
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(data)))
}

// WriteOtelCursor stores seq as the exporter's cursor. It writes a temporary
// file and renames it into place, so that a reader never sees a partial one.
func (p *Project) WriteOtelCursor(seq int) error {
	dir := filepath.Join(p.Root, PromptDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, OtelCursorFile+".*")
	if err != nil {
		return err
	}
	_, werr := tmp.WriteString(strconv.Itoa(seq) + "\n")
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), p.otelCursorPath())
}

// ClearOtelCursor removes the exporter's cursor, so that the next run sends
// the whole history.
func (p *Project) ClearOtelCursor() error {
	err := os.Remove(p.otelCursorPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
