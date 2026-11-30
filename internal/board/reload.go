package board

import (
	"os"
	"time"
)

// A Reloader loads the project of a long-running command again when one of
// its [Project.SourceFiles] changes. It is not safe for concurrent use.
type Reloader struct {
	sigs    map[string]fileSig
	lastErr string
}

// A fileSig is the size and modification time of a source file, or the zero
// value for a file that cannot be read.
type fileSig struct {
	size    int64
	modTime time.Time
}

func statSig(path string) fileSig {
	info, err := os.Stat(path)
	if err != nil {
		return fileSig{}
	}
	return fileSig{size: info.Size(), modTime: info.ModTime()}
}

func sourceSigs(p *Project) map[string]fileSig {
	sigs := map[string]fileSig{}
	for _, path := range p.SourceFiles() {
		sigs[path] = statSig(path)
	}
	return sigs
}

// NewReloader returns a [Reloader] that compares the source files of p with
// their state now.
func NewReloader(p *Project) *Reloader {
	return &Reloader{sigs: sourceSigs(p)}
}

// Reload returns the project loaded again from the root of p, or p itself if
// no source file changed or the load failed. A failed load is tried again at
// the next call, and its error is returned only when its text is new.
func (r *Reloader) Reload(p *Project) (*Project, error) {
	if !r.changed() {
		return p, nil
	}
	next, err := Load(p.Root)
	if err != nil {
		if err.Error() == r.lastErr {
			return p, nil
		}
		r.lastErr = err.Error()
		return p, err
	}
	r.lastErr = ""
	r.sigs = sourceSigs(next)
	return next, nil
}

func (r *Reloader) changed() bool {
	for path, sig := range r.sigs {
		if statSig(path) != sig {
			return true
		}
	}
	return false
}
