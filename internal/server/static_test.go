package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testUI() fstest.MapFS {
	script := strings.Repeat("console.log('ducorin');\n", 200)
	return fstest.MapFS{
		"index.html":           {Data: []byte("<html>" + strings.Repeat("<p>x</p>", 200) + "</html>")},
		"assets/index-abc.js":  {Data: []byte(script)},
		"icon-192.png":         {Data: []byte{0x89, 'P', 'N', 'G'}},
		"assets/sub/other.css": {Data: []byte("body{}")},
	}
}

func get(handler http.Handler, path string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestStaticHashedAssetsAreImmutableAndGzipped(t *testing.T) {
	ui := testUI()
	response := get(spaHandler(ui), "/assets/index-abc.js", map[string]string{"Accept-Encoding": "gzip, br"})
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	if got := response.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q", got)
	}
	if response.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("not gzipped")
	}
	if !strings.HasPrefix(response.Header().Get("Content-Type"), "text/javascript") {
		t.Errorf("Content-Type = %q", response.Header().Get("Content-Type"))
	}
	reader, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	decoded, _ := io.ReadAll(reader)
	if !bytes.Equal(decoded, ui["assets/index-abc.js"].Data) {
		t.Errorf("gzipped body does not decode to the file")
	}
}

func TestStaticWithoutGzipSendsPlainFile(t *testing.T) {
	ui := testUI()
	response := get(spaHandler(ui), "/assets/index-abc.js", nil)
	if response.Header().Get("Content-Encoding") != "" {
		t.Errorf("gzipped although the browser did not ask")
	}
	if !bytes.Equal(response.Body.Bytes(), ui["assets/index-abc.js"].Data) {
		t.Errorf("body differs from the file")
	}
}

func TestStaticIndexRevalidatesWithETag(t *testing.T) {
	handler := spaHandler(testUI())
	first := get(handler, "/", nil)
	if first.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("Cache-Control = %q", first.Header().Get("Cache-Control"))
	}
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	second := get(handler, "/", map[string]string{"If-None-Match": etag})
	if second.Code != http.StatusNotModified {
		t.Errorf("status = %d, want 304", second.Code)
	}
	gzipped := get(handler, "/", map[string]string{"Accept-Encoding": "gzip"})
	if gzipped.Header().Get("ETag") == etag {
		t.Errorf("gzipped and plain copies share an ETag")
	}
}

func TestStaticUnknownPathsLoadIndex(t *testing.T) {
	handler := spaHandler(testUI())
	for _, path := range []string{"/projects/abc/chat/1", "/assets/", "/assets/sub"} {
		response := get(handler, path, nil)
		if response.Code != http.StatusOK || !strings.HasPrefix(response.Body.String(), "<html>") {
			t.Errorf("%s: status %d, body %.20q", path, response.Code, response.Body.String())
		}
		if response.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: index.html served as immutable", path)
		}
	}
}

func TestStaticImagesAreNotGzipped(t *testing.T) {
	response := get(spaHandler(testUI()), "/icon-192.png", map[string]string{"Accept-Encoding": "gzip"})
	if response.Header().Get("Content-Encoding") != "" {
		t.Errorf("png was gzipped")
	}
}
