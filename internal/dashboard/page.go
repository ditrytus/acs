package dashboard

import _ "embed"

// indexHTML is the placeholder page `GET /` serves, until a later step adds
// the real dashboard page. It says the API is running and lists its
// endpoints, so a human who opens the URL before the real page exists sees
// something useful rather than a blank page.
//
//go:embed index.html
var indexHTML []byte
