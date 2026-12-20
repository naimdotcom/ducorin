package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPlainHTTPOverTailscaleIsRefusedWithoutCertificate(t *testing.T) {
	srv, _ := newTestServer(t, true)
	srv.mutex.Lock()
	srv.tailscaleHost = "100.64.0.1"
	srv.mutex.Unlock()

	request := httptest.NewRequest(http.MethodGet, "http://100.64.0.1:7878/", nil)
	request.RemoteAddr = "100.64.0.2:5000"
	recorder := httptest.NewRecorder()
	srv.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), "HTTPS") {
		t.Fatalf("status = %d, body = %q", recorder.Code, recorder.Body)
	}
	if url := srv.PhoneURL(); url != "" {
		t.Fatalf("phone URL without a certificate = %q", url)
	}
	if problem := srv.PhoneProblem(); !strings.Contains(problem, "HTTPS Certificates") {
		t.Fatalf("problem = %q", problem)
	}

	local := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7878/", nil)
	local.RemoteAddr = "127.0.0.1:5000"
	localRecorder := httptest.NewRecorder()
	srv.ServeHTTP(localRecorder, local)
	if localRecorder.Code != http.StatusOK {
		t.Fatalf("localhost status = %d", localRecorder.Code)
	}
}
