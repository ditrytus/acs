package dashboard

import (
	"embed"
	"io/fs"
)

// staticEmbed holds the dashboard's own page: index.html, style.css and
// app.js (plain ES modules, no build step — D23), embedded so the binary
// carries them with nothing to install alongside it.
//
//go:embed static
var staticEmbed embed.FS

// staticFS serves staticEmbed's static/ directory at the page's own root
// ("/index.html" as "/", "/app.js", "/style.css"): [fs.Sub] strips the
// "static/" prefix that [embed.FS] keeps, to match what [Server.routes]
// mounts it under.
var staticFS = mustSub(staticEmbed, "static")

func mustSub(f embed.FS, dir string) fs.FS {
	sub, err := fs.Sub(f, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
