package httpapi

import (
	"net/http"
	"regexp"
	"strings"
)

// maxBody is far above anything the game sends.
const maxBody = 1 << 20

var secretField = regexp.MustCompile(`(?i)("[^"]*(?:token|secret|psk|password|session_key|steam_?ticket)[^"]*"\s*:\s*")[^"]*`)

// mask hides the values of secret JSON fields before a text goes to the log.
func mask(s string) string { return secretField.ReplaceAllString(s, "${1}***") }

// logBody: only lobby, matchmaking, name and message calls are worth logging; everything else may be a login.
func logBody(p string) bool {
	return strings.HasPrefix(p, "/v1/matchmaking") || strings.HasPrefix(p, "/v1/gameSession") ||
		strings.HasPrefix(p, "/v1/nickname/") || strings.HasPrefix(p, "/v1/messaging/") || strings.HasPrefix(p, "/v2/relationship/")
}

// safeURI is the request path; query values are kept only for the calls of logBody.
func safeURI(r *http.Request) string {
	if r.URL.RawQuery == "" || logBody(r.URL.Path) {
		return r.URL.RequestURI()
	}
	return r.URL.EscapedPath() + "?(query not logged)"
}
