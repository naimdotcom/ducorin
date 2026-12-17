package speech

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const Version = "whistle-cactus-4.2.2"

type FileSpec struct {
	Name        string
	URL         string
	Size        int64
	SHA256      string
	ContentType string
}

type Status struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
	SizeBytes int64  `json:"sizeBytes"`
}

var DefaultFiles = []FileSpec{
	{
		Name:        "cactus.js",
		URL:         "https://huggingface.co/Cactus-Compute/cactus/resolve/7a7cdaecce37d83bea9060a1b8be81daba02c00c/releases/4.2.2/wasm/cactus.js",
		Size:        62319,
		SHA256:      "5c86183d227d5a4a82f7cc80079fff3d85543841c7086a357953218a4a7f0912",
		ContentType: "text/javascript",
	},
	{
		Name:        "cactus.wasm",
		URL:         "https://huggingface.co/Cactus-Compute/cactus/resolve/7a7cdaecce37d83bea9060a1b8be81daba02c00c/releases/4.2.2/wasm/cactus.wasm",
		Size:        1409412,
		SHA256:      "97e7cd983709da956bd9a9baf53ca452d4c82c78a128ca04ec5676310e554b39",
		ContentType: "application/wasm",
	},
	{
		Name:        "whistle.cact",
		URL:         "https://huggingface.co/Cactus-Compute/whistle/resolve/88cb00eeb8928ddbcd410b491584f938ba030b07/whistle.cact",
		Size:        16919407,
		SHA256:      "b6e02f048568ac5d01a2042556c658061e699acbc0aa2a1439f52f3d461dffeb",
		ContentType: "application/octet-stream",
	},
}

type Manager struct {
	rootDir string
	version string
	files   []FileSpec
	client  *http.Client
	mu      sync.Mutex
}

func New(rootDir string) *Manager {
	return NewWithConfig(rootDir, Version, DefaultFiles, &http.Client{Timeout: 5 * time.Minute})
}

func NewWithConfig(rootDir, version string, files []FileSpec, client *http.Client) *Manager {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	copied := make([]FileSpec, len(files))
	copy(copied, files)
	return &Manager{
		rootDir: rootDir,
		version: version,
		files:   copied,
		client:  client,
	}
}

func (m *Manager) versionDir() string {
	return filepath.Join(m.rootDir, m.version)
}

func (m *Manager) totalSize() int64 {
	var total int64
	for _, spec := range m.files {
		total += spec.Size
	}
	return total
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusLocked()
}

func (m *Manager) statusLocked() Status {
	installed := len(m.files) > 0
	dir := m.versionDir()
	for _, spec := range m.files {
		path := filepath.Join(dir, spec.Name)
		if !verifyAndClean(path, spec) {
			installed = false
		}
	}
	return Status{
		Installed: installed,
		Version:   m.version,
		SizeBytes: m.totalSize(),
	}
}

func (m *Manager) Install(ctx context.Context) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	dir := m.versionDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Status{}, fmt.Errorf("create speech directory: %w", err)
	}

	for _, spec := range m.files {
		dest := filepath.Join(dir, spec.Name)
		if verifyAndClean(dest, spec) {
			continue
		}
		if err := m.downloadFile(ctx, dir, dest, spec); err != nil {
			return Status{}, err
		}
	}

	return m.statusLocked(), nil
}

func (m *Manager) OpenFile(version, name string) (FileSpec, *os.File, time.Time, bool) {
	if version != m.version {
		return FileSpec{}, nil, time.Time{}, false
	}
	var matched *FileSpec
	for i := range m.files {
		if m.files[i].Name == name {
			matched = &m.files[i]
			break
		}
	}
	if matched == nil {
		return FileSpec{}, nil, time.Time{}, false
	}

	path := filepath.Join(m.versionDir(), matched.Name)
	if !verifyAndClean(path, *matched) {
		return FileSpec{}, nil, time.Time{}, false
	}
	file, err := os.Open(path)
	if err != nil {
		return FileSpec{}, nil, time.Time{}, false
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return FileSpec{}, nil, time.Time{}, false
	}
	return *matched, file, info.ModTime(), true
}

func (m *Manager) downloadFile(ctx context.Context, dir, dest string, spec FileSpec) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, spec.URL, nil)
	if err != nil {
		return fmt.Errorf("download %s: %w", spec.Name, err)
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", spec.Name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", spec.Name, resp.StatusCode)
	}

	tmp, err := os.CreateTemp(dir, spec.Name+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file for %s: %w", spec.Name, err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		tmp.Close()
		if cleanupTmp {
			os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, spec.Size+1)
	written, err := io.Copy(io.MultiWriter(tmp, hasher), limited)
	if err != nil {
		return fmt.Errorf("download %s: %w", spec.Name, err)
	}
	if written != spec.Size {
		return fmt.Errorf("verify %s: expected %d bytes, got %d", spec.Name, spec.Size, written)
	}
	sum := hex.EncodeToString(hasher.Sum(nil))
	if sum != spec.SHA256 {
		return fmt.Errorf("verify %s: sha256 mismatch", spec.Name)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", spec.Name, err)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		return fmt.Errorf("save %s: %w", spec.Name, err)
	}
	cleanupTmp = false
	return nil
}

// verifyAndClean checks exact size and SHA-256, removing any corrupt file on disk.
func verifyAndClean(path string, spec FileSpec) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if info.Size() != spec.Size {
		os.Remove(path)
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return false
	}
	if hex.EncodeToString(hasher.Sum(nil)) != spec.SHA256 {
		os.Remove(path)
		return false
	}
	return true
}

var ErrUnavailable = errors.New("speech manager unavailable")
