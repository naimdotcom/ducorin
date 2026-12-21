package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ducorin/internal/speech"
)

func TestSpeechEndpoints(t *testing.T) {
	payloads := map[string][]byte{
		"cactus.js":    []byte("function createCactus() { return {}; }"),
		"cactus.wasm":  []byte("wasm-bytes"),
		"whistle.cact": []byte("model-bytes"),
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cactus.js":
			w.Write(payloads["cactus.js"])
		case "/cactus.wasm":
			w.Write(payloads["cactus.wasm"])
		case "/whistle.cact":
			w.Write(payloads["whistle.cact"])
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	hashHex := func(data []byte) string {
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}

	mgr := speech.NewWithConfig(t.TempDir(), "v-test", []speech.FileSpec{
		{Name: "cactus.js", URL: upstream.URL + "/cactus.js", Size: int64(len(payloads["cactus.js"])), SHA256: hashHex(payloads["cactus.js"]), ContentType: "text/javascript"},
		{Name: "cactus.wasm", URL: upstream.URL + "/cactus.wasm", Size: int64(len(payloads["cactus.wasm"])), SHA256: hashHex(payloads["cactus.wasm"]), ContentType: "application/wasm"},
		{Name: "whistle.cact", URL: upstream.URL + "/whistle.cact", Size: int64(len(payloads["whistle.cact"])), SHA256: hashHex(payloads["whistle.cact"]), ContentType: "application/octet-stream"},
	}, upstream.Client())

	mux := http.NewServeMux()
	(&speechAPI{speech: mgr}).register(mux)

	// Status before install
	statusRec := httptest.NewRecorder()
	mux.ServeHTTP(statusRec, httptest.NewRequest(http.MethodGet, "/api/speech", nil))
	if statusRec.Code != http.StatusOK {
		t.Fatalf("GET /api/speech = %d", statusRec.Code)
	}
	var status speech.Status
	if err := json.Unmarshal(statusRec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Installed {
		t.Fatalf("expected installed=false before install")
	}

	// Install
	installRec := httptest.NewRecorder()
	mux.ServeHTTP(installRec, httptest.NewRequest(http.MethodPost, "/api/speech/install", nil))
	if installRec.Code != http.StatusOK {
		t.Fatalf("POST /api/speech/install = %d, body = %s", installRec.Code, installRec.Body.String())
	}
	if err := json.Unmarshal(installRec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Installed {
		t.Fatalf("expected installed=true after install")
	}

	// Serve known files with exact headers
	wantTypes := map[string]string{
		"cactus.js":    "text/javascript",
		"cactus.wasm":  "application/wasm",
		"whistle.cact": "application/octet-stream",
	}
	for name, wantType := range wantTypes {
		fileRec := httptest.NewRecorder()
		mux.ServeHTTP(fileRec, httptest.NewRequest(http.MethodGet, "/api/speech/files/v-test/"+name, nil))
		if fileRec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", name, fileRec.Code)
		}
		if got := fileRec.Header().Get("Content-Type"); got != wantType {
			t.Fatalf("Content-Type(%s) = %q, want %q", name, got, wantType)
		}
		if got := fileRec.Header().Get("Cache-Control"); got != "private, max-age=31536000, immutable" {
			t.Fatalf("Cache-Control(%s) = %q", name, got)
		}
	}

	// Unknown file name is 404
	unknownRec := httptest.NewRecorder()
	mux.ServeHTTP(unknownRec, httptest.NewRequest(http.MethodGet, "/api/speech/files/v-test/other.js", nil))
	if unknownRec.Code != http.StatusNotFound {
		t.Fatalf("GET unknown file = %d, want 404", unknownRec.Code)
	}
}
