package dashboard

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/url"
)

// nextEmbed holds the files of the page: its shell, its modules, their
// vendored libraries and the icons, all plain files with no build step (D23).
//
//go:embed next
var nextEmbed embed.FS

var nextFS = mustSub(nextEmbed, "next")

func mustSub(f embed.FS, dir string) fs.FS {
	sub, err := fs.Sub(f, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

// handleRoot sends the browser from the root address to the page. A browser
// keeps the fragment of a link such as /#task=ID across the redirect; a link
// that names the task in its query (?select=ID) gets that fragment here.
func handleRoot(w http.ResponseWriter, r *http.Request) {
	target := "/next/"
	if id := r.URL.Query().Get("select"); id != "" {
		target += "#task=" + url.QueryEscape(id)
	}
	http.Redirect(w, r, target, http.StatusFound)
}

type webManifest struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	Display         string         `json:"display"`
	BackgroundColor string         `json:"background_color"`
	ThemeColor      string         `json:"theme_color"`
	Icons           []manifestIcon `json:"icons"`
}

type manifestIcon struct {
	Src   string `json:"src"`
	Sizes string `json:"sizes"`
	Type  string `json:"type"`
}

// handleNextManifest serves the web app manifest of the page. The server
// makes it, because the installed app has the name of the project.
func (s *Server) handleNextManifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	_ = json.NewEncoder(w).Encode(webManifest{
		ID:              "/next/",
		Name:            s.hub.project().Config.Name,
		StartURL:        "/next/",
		Scope:           "/next/",
		Display:         "standalone",
		BackgroundColor: "#ffffff",
		ThemeColor:      "#ffffff",
		Icons: []manifestIcon{
			{Src: "/next/icon-192.png", Sizes: "192x192", Type: "image/png"},
			{Src: "/next/icon-512.png", Sizes: "512x512", Type: "image/png"},
		},
	})
}
