package dashboard

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"time"
)

// iconPath is the address of the icon of the page.
const iconPath = "/next/icon"

// emojiIcon is the picture of an emoji: the emoji centred on a rounded ground
// that is visible on a light and on a dark tab bar. The browser draws the
// emoji with the font of the system.
const emojiIcon = `<svg xmlns="http://www.w3.org/2000/svg" width="512" height="512" viewBox="0 0 512 512">
<rect x="8" y="8" width="496" height="496" rx="112" fill="#eceef2" stroke="#8b93a1" stroke-width="16"/>
<text x="256" y="268" font-size="336" text-anchor="middle" dominant-baseline="central" font-family="Apple Color Emoji, Segoe UI Emoji, Noto Color Emoji, sans-serif">%s</text>
</svg>
`

// iconEmoji returns the emoji of the project as acs.yaml has it now, "" for a
// project with none. The browser can ask for an icon before any read that
// loads a changed acs.yaml, so this loads it.
func (s *Server) iconEmoji() string {
	// A board that gives no answer keeps the last project that loaded.
	_, _ = s.state()
	return s.hub.project().Config.Emoji
}

// handleNextIcon serves the icon of the page: a picture of the emoji of the
// project, or icon-192.png for a project with no emoji. The browser keeps the
// answer and asks each time if it changed.
func (s *Server) handleNextIcon(w http.ResponseWriter, r *http.Request) {
	var body []byte
	contentType := "image/svg+xml"
	if emoji := s.iconEmoji(); emoji != "" {
		body = fmt.Appendf(nil, emojiIcon, emoji)
	} else {
		var err error
		if body, err = fs.ReadFile(nextFS, "icon-192.png"); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		contentType = "image/png"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(body)))
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

// manifestIcons returns the icons of the installed app.
func (s *Server) manifestIcons() []manifestIcon {
	if s.iconEmoji() != "" {
		return []manifestIcon{{Src: iconPath, Sizes: "any", Type: "image/svg+xml"}}
	}
	return []manifestIcon{
		{Src: "/next/icon-192.png", Sizes: "192x192", Type: "image/png"},
		{Src: "/next/icon-512.png", Sizes: "512x512", Type: "image/png"},
	}
}
