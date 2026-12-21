package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseAcceptsAValidTheme(t *testing.T) {
	theme, err := Parse([]byte(`{"format":1,"id":"sea","name":" Sea ","base":"dark","colors":{"background":"#0b1a24","accent":" rgb(80 200 220) "}}`))
	if err != nil {
		t.Fatal(err)
	}
	if theme.Name != "Sea" || theme.Colors["accent"] != "rgb(80 200 220)" {
		t.Fatalf("theme not cleaned up: %+v", theme)
	}
}

func TestParseRejectsBadThemes(t *testing.T) {
	cases := map[string]string{
		"wrong format":    `{"format":2,"id":"sea","name":"Sea","base":"dark","colors":{"accent":"#fff"}}`,
		"bad id":          `{"format":1,"id":"Sea Theme","name":"Sea","base":"dark","colors":{"accent":"#fff"}}`,
		"no name":         `{"format":1,"id":"sea","name":"","base":"dark","colors":{"accent":"#fff"}}`,
		"bad base":        `{"format":1,"id":"sea","name":"Sea","base":"dim","colors":{"accent":"#fff"}}`,
		"no colors":       `{"format":1,"id":"sea","name":"Sea","base":"dark","colors":{}}`,
		"css injection":   `{"format":1,"id":"sea","name":"Sea","base":"dark","colors":{"accent":"red; background: url(x)"}}`,
		"url value":       `{"format":1,"id":"sea","name":"Sea","base":"dark","colors":{"accent":"url(https://x)"}}`,
		"bad color name":  `{"format":1,"id":"sea","name":"Sea","base":"dark","colors":{"--accent":"#fff"}}`,
		"unknown field":   `{"format":1,"id":"sea","name":"Sea","base":"dark","colors":{"accent":"#fff"},"extra":1}`,
		"not json at all": `theme`,
	}
	for name, data := range cases {
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestLoadReportsProblemsAndClashes(t *testing.T) {
	folder := t.TempDir()
	write := func(name, data string) {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.json", `{"format":1,"id":"sea","name":"Sea","base":"dark","colors":{"accent":"#fff"}}`)
	write("b.json", `{"format":1,"id":"sea","name":"Sea again","base":"light","colors":{"accent":"#000"}}`)
	write("c.json", `{"format":1}`)
	write("notes.txt", `ignored`)

	entries, err := Load(folder)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("want 3 entries, got %+v", entries)
	}
	if entries[0].Theme == nil || entries[0].Theme.Name != "Sea" {
		t.Errorf("first file should win: %+v", entries[0])
	}
	if entries[1].Theme != nil || !strings.Contains(entries[1].Problem, "a.json") {
		t.Errorf("clash should name the first file: %+v", entries[1])
	}
	if entries[2].Problem == "" {
		t.Errorf("broken file should report a problem: %+v", entries[2])
	}
}

func TestLoadMissingFolderIsEmpty(t *testing.T) {
	entries, err := Load(filepath.Join(t.TempDir(), "missing"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("want no themes and no error, got %v %v", entries, err)
	}
}
