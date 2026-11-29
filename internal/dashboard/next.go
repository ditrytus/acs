package dashboard

import (
	"embed"
	"encoding/json"
	"net/http"
)

// nextEmbed holds the files of the new page: its shell, its modules, their
// vendored libraries and the icons. The server also keeps the old page until
// the new page replaces it.
//
//go:embed next
var nextEmbed embed.FS

var nextFS = mustSub(nextEmbed, "next")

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

// handleNextManifest serves the web app manifest of the new page. The server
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
