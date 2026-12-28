package achievements

import (
	"bytes"
	"encoding/json"
)

type reply struct {
	Error string  `json:"error,omitempty"`
	List  []State `json:"list,omitempty"`
}

// parseReply reads the JSON last line of the helper's stdout, trimming whitespace from both ends first so the
// last-newline index and the slice it is used on come from the same bytes.
func parseReply(b []byte, r *reply) error {
	t := bytes.TrimSpace(b)
	if i := bytes.LastIndexByte(t, '\n'); i >= 0 {
		t = t[i+1:]
	}
	return json.Unmarshal(t, r)
}
