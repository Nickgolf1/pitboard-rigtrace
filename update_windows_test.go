package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Windows' own downloader has to cope with GitHub's redirects.
func TestFetchFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "x")
	if err := fetchFile("https://github.com/Nickgolf1/RigTrace-Releases/raw/main/README.md", f); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); !strings.Contains(string(b), "Rig Trace") {
		t.Errorf("got %q", b)
	}
	if err := fetchFile("https://github.com/Nickgolf1/RigTrace-Releases/raw/main/missing", f); err == nil {
		t.Error("a missing file should be an error")
	}
}

func TestVoices(t *testing.T) { t.Log(voices()) }
