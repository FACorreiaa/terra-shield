package llm

import (
	"net/http"
	"strconv"
	"time"
)

// TooLongToWait reports whether a response asks the client to wait longer
// than max before retrying (Retry-After in seconds, or Retry-After-Ms), or
// gives the wait in a form other than a number (an HTTP date). The SDKs
// would wait it out; with the user watching, failing over is faster.
func TooLongToWait(h http.Header, maxWait time.Duration) bool {
	for header, unit := range map[string]time.Duration{"Retry-After": time.Second, "Retry-After-Ms": time.Millisecond} {
		v := h.Get(header)
		if v == "" {
			continue
		}
		if n, err := strconv.ParseFloat(v, 64); err != nil || n*float64(unit) > float64(maxWait) {
			return true
		}
	}
	return false
}
