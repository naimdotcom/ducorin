package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"
	"time"
)

// Vite puts a hash of the content in every name under assets/, so a new build always has new names.
const hashedAssetsFolder = "assets/"

var compressibleExtensions = map[string]bool{".js": true, ".css": true, ".html": true, ".svg": true, ".json": true}

type staticFile struct {
	etag string
	// gzipped is nil when the file does not shrink enough to be worth it.
	gzipped []byte
}

// spaHandler serves the embedded UI with cache headers and gzip, and falls back to index.html so
// client-side routes load. Files are hashed and compressed once here, not on every request.
func spaHandler(ui fs.FS) http.Handler {
	files := map[string]staticFile{}
	fs.WalkDir(ui, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(ui, name)
		if err != nil {
			log.Printf("read embedded %s: %v", name, err)
			return nil
		}
		sum := sha256.Sum256(content)
		file := staticFile{etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
		if compressibleExtensions[path.Ext(name)] {
			file.gzipped = gzipIfSmaller(content)
		}
		files[name] = file
		return nil
	})
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		name := strings.TrimPrefix(path.Clean(request.URL.Path), "/")
		file, ok := files[name]
		if !ok {
			name = "index.html"
			file = files[name]
		}
		serveStatic(writer, request, ui, name, file)
	})
}

// buildID names this build of the UI: index.html lists the hashed asset names, so it changes with every build.
func buildID(ui fs.FS) string {
	content, err := fs.ReadFile(ui, "index.html")
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:8])
}

func serveStatic(writer http.ResponseWriter, request *http.Request, ui fs.FS, name string, file staticFile) {
	header := writer.Header()
	if strings.HasPrefix(name, hashedAssetsFolder) {
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		// The browser keeps its copy but asks each time; an unchanged file costs a 304 with no body.
		header.Set("Cache-Control", "no-cache")
	}
	if file.gzipped != nil {
		header.Add("Vary", "Accept-Encoding")
	}
	if file.gzipped != nil && strings.Contains(request.Header.Get("Accept-Encoding"), "gzip") {
		header.Set("Content-Encoding", "gzip")
		header.Set("ETag", strings.TrimSuffix(file.etag, `"`)+`-gzip"`)
		http.ServeContent(writer, request, name, time.Time{}, bytes.NewReader(file.gzipped))
		return
	}
	opened, err := ui.Open(name)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	defer opened.Close()
	seeker, ok := opened.(io.ReadSeeker)
	if !ok {
		http.Error(writer, "cannot serve "+name, http.StatusInternalServerError)
		return
	}
	header.Set("ETag", file.etag)
	http.ServeContent(writer, request, name, time.Time{}, seeker)
}

func gzipIfSmaller(content []byte) []byte {
	var compressed bytes.Buffer
	compressor, _ := gzip.NewWriterLevel(&compressed, gzip.BestCompression)
	compressor.Write(content)
	compressor.Close()
	if compressed.Len() >= len(content)*9/10 {
		return nil
	}
	return compressed.Bytes()
}
