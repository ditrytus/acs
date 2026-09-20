package dashboard

import (
	"encoding/json"
	"io"
	"net/http"
)

// writeJSON writes v as indented JSON, the same rendering `acs show -o
// json` and `acs list -o json` use, with status as the HTTP status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// writeError writes {"error": "..."} with err's own message, the same text
// the CLI would print for the same refusal.
func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// decodeBody decodes r's JSON body into v. A missing or empty body leaves v
// at its zero value instead of failing: `acs ack ID` with no sequence
// number is a legitimate call, and its dashboard equivalent is a request
// with no body or an empty object.
func decodeBody(r *http.Request, v any) error {
	if r.Body == nil {
		return nil
	}
	if err := json.NewDecoder(r.Body).Decode(v); err != nil && err != io.EOF {
		return err
	}
	return nil
}
