package server

import (
	"log"
	"net/http"
	"strings"
	"time"
)

const slowRequestThreshold = 200 * time.Millisecond

// longLivedPaths stay open by design: the live stream, and the hook that waits for the user's answer.
var longLivedPaths = map[string]bool{
	"/api/events": true,
	hookPath:      true,
}

// logSlowRequests writes API calls that took longer than slowRequestThreshold to the log.
func logSlowRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		next.ServeHTTP(writer, request)
		elapsed := time.Since(started)
		if elapsed >= slowRequestThreshold && strings.HasPrefix(request.URL.Path, "/api/") && !longLivedPaths[request.URL.Path] {
			log.Printf("slow request: %s %s took %s", request.Method, request.URL.Path, elapsed.Round(time.Millisecond))
		}
	})
}
