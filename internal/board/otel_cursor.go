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

// OtelPIDFile is the file, relative to [PromptDir], where a following
// `acs otel` records its process ID, so that `acs up` finds an exporter that
// was started by hand, with no -C flag.
const OtelPIDFile = "otel.pid"

func (p *Project) otelPIDPath() string {
	return filepath.Join(p.Root, PromptDir, OtelPIDFile)
}

// WriteOtelPID records pid as the process of the following exporter.
func (p *Project) WriteOtelPID(pid int) error {
	if err := os.MkdirAll(filepath.Join(p.Root, PromptDir), 0o755); err != nil {
		return err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return err
	}
	return os.WriteFile(p.otelPIDPath(), []byte(strconv.Itoa(pid)+"\n"), 0o644)
}

// RemoveOtelPID removes the record of the following exporter, if it is the
// record of pid.
func (p *Project) RemoveOtelPID(pid int) {
	if p.readOtelPID() == pid {
		_ = os.Remove(p.otelPIDPath())
	}
}

func (p *Project) readOtelPID() int {
	data, err := os.ReadFile(p.otelPIDPath())
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return pid
}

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
