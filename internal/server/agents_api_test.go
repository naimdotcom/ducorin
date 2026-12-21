package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ducorin/internal/agent"
)

type manifestOnlyAgent struct{ agent.Agent }

func (manifestOnlyAgent) Manifest() agent.Manifest { return agent.Claude() }

func TestAgentsListLeavesOutCommandAndEnvironment(t *testing.T) {
	mux := http.NewServeMux()
	(&agentsAPI{agent: manifestOnlyAgent{}}).register(mux)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/agents", nil))

	body := recorder.Body.String()
	for _, want := range []string{`"id":"claude"`, `"modes"`, `"default":true`} {
		if !strings.Contains(body, want) {
			t.Errorf("response lacks %s: %s", want, body)
		}
	}
	for _, private := range []string{`"command":{`, `"environment"`, "CLAUDECODE"} {
		if strings.Contains(body, private) {
			t.Errorf("response exposes %s", private)
		}
	}
}
