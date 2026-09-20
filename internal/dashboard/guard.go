package dashboard

import (
	"mime"
	"net/http"
)

// guard wraps next with the dashboard's one silent defense against another
// web site acting through the human's browser (D23): a request that can
// change state must carry `Content-Type: application/json`, and if it names
// an Origin, that origin must be the server's own. A GET or a HEAD always
// passes, from any origin, with any Content-Type or none, since it cannot
// change state.
func guard(origin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}
			mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mt != "application/json" {
				http.Error(w, "acs dashboard: a request that changes state must carry Content-Type: application/json", http.StatusForbidden)
				return
			}
			if o := r.Header.Get("Origin"); o != "" && o != origin {
				http.Error(w, "acs dashboard: cross-origin request refused", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
