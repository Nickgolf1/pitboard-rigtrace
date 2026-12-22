package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBundle(t *testing.T) {
	dir, data := t.TempDir(), t.TempDir()
	exe := filepath.Join(dir, "Pitboard.exe")
	lite := bytes.Repeat([]byte("MZ lite "), 5000)
	os.WriteFile(exe, bundle([]byte("MZ app"), lite), 0o755)
	p, err := unpackLite(exe, data)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, lite) || !isLite(p) {
		t.Error("unpacked copy is different")
	}
	// an update keeps it
	repo, version = "me/app", "0.1.0"
	defer func() { repo, version = "", "0.0.0" }()
	fresh := []byte("MZ newer app")
	h := sha256.Sum256(fresh)
	if v, err := update(exe, data, func(u, f string) error {
		if strings.Contains(u, "version.json") {
			return os.WriteFile(f, []byte(`{"version":"0.2.0","sha256":"`+hex.EncodeToString(h[:])+`"}`), 0o644)
		}
		return os.WriteFile(f, fresh, 0o644)
	}); v != "0.2.0" || err != nil {
		t.Fatal(v, err)
	}
	if b, err := readBundle(exe); !bytes.Equal(b, lite) || err != nil {
		t.Error("the update lost Rig Trace Lite")
	}
	if b, _ := os.ReadFile(exe); !bytes.HasPrefix(b, fresh) {
		t.Error("the update didn't take")
	}
	// damaged or plain files
	b, _ := os.ReadFile(exe)
	b[len(fresh)+10] ^= 1
	os.WriteFile(exe, b, 0o755)
	if _, err := readBundle(exe); err == nil {
		t.Error("damage not noticed")
	}
	os.WriteFile(exe, bytes.Repeat([]byte("MZ"), 100), 0o755)
	if p, err := unpackLite(exe, t.TempDir()); p != "" || err != nil {
		t.Error("plain copy:", p, err)
	}
}

func TestIsLite(t *testing.T) {
	for n, want := range map[string]bool{`C:\x\RigTrace-Lite.exe`: true, `c45a6432-RigTrace-Lite.exe`: true, "Rig Trace Lite (1).exe": true, "RigTrace.exe": false, `C:\RigTrace Lite\RigTrace.exe`: false,
		"RigTrace-Setup.exe": false, "Pitboard for Rig Trace.exe": false, "RigTrace-Lite.zip": false} {
		if isLite(n) != want {
			t.Errorf("%s: %v", n, !want)
		}
	}
}
