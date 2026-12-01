package board

import (
	"os"
	"time"
)

// A FileSig is the size and modification time of a file, or the zero value
// for a file that cannot be read. Two values that differ show a change.
type FileSig struct {
	size    int64
	modTime time.Time
}

// StatSig returns the [FileSig] of the file at path.
func StatSig(path string) FileSig {
	info, err := os.Stat(path)
	if err != nil {
		return FileSig{}
	}
	return FileSig{size: info.Size(), modTime: info.ModTime()}
}

// A Reloader loads the project of a long-running command again when one of
// its [Project.SourceFiles] changes. The zero value loads it at the first
// call. A Reloader is not safe for concurrent use.
type Reloader struct {
	sigs    map[string]FileSig
	lastErr string
	// load overrides [Load], for a test.
	load func(root string) (*Project, error)
}

func sourceSigs(p *Project) map[string]FileSig {
	sigs := map[string]FileSig{}
	for _, path := range p.SourceFiles() {
		sigs[path] = StatSig(path)
	}
	return sigs
}

// NewReloader returns a [Reloader] that compares the source files of p with
// their state now. It does not see a change made between the load of p and
// this call: use the zero value where that matters.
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
	load := r.load
	if load == nil {
		load = Load
	}
	// Before the load, so that a change made during it shows at the next call.
	before := sourceSigs(p)
	next, err := load(p.Root)
	if err != nil {
		if err.Error() == r.lastErr {
			return p, nil
		}
		r.lastErr = err.Error()
		return p, err
	}
	r.lastErr = ""
	// A file that p did not have gets the zero value, so the next call loads
	// once more.
	r.sigs = map[string]FileSig{}
	for _, path := range next.SourceFiles() {
		r.sigs[path] = before[path]
	}
	return next, nil
}

func (r *Reloader) changed() bool {
	if r.sigs == nil {
		return true
	}
	for path, sig := range r.sigs {
		if StatSig(path) != sig {
			return true
		}
	}
	return false
}
