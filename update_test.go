package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdate(t *testing.T) {
	repo, version = "me/app", "0.2.9"
	defer func() { repo, version = "", "0.0.0" }()
	good := []byte("MZ new program")
	h := sha256.Sum256(good)
	sum := hex.EncodeToString(h[:])
	for _, c := range []struct {
		n, ver, sum string
		body        []byte
		fail        string
		want        string
		err         bool
	}{
		{"newer", "0.2.10", sum, good, "", "0.2.10", false},
		{"same", "0.2.9", sum, good, "", "", false},
		{"older", "0.1.99", sum, good, "", "", false},
		{"odd version", "../../x", sum, good, "", "", false},
		{"damaged", "0.3.0", sum, []byte("MZ half"), "", "", true},
		{"offline", "0.3.0", sum, good, "version.json", "", true},
		{"cut off", "0.3.0", sum, good, "Pitboard.exe", "", true},
	} {
		dir := t.TempDir()
		exe := filepath.Join(dir, "Pitboard for Rig Trace.exe")
		os.WriteFile(exe, []byte("MZ old"), 0o644)
		fetch := func(u, f string) error {
			if !strings.HasPrefix(u, "https://github.com/me/app/releases/") {
				t.Fatal(u)
			}
			if c.fail != "" && strings.Contains(u, c.fail) {
				return errors.New("no connection")
			}
			if strings.Contains(u, "version.json") {
				return os.WriteFile(f, []byte(`{"version":"`+c.ver+`","sha256":"`+c.sum+`"}`), 0o644)
			}
			return os.WriteFile(f, c.body, 0o644)
		}
		got, err := update(exe, dir, fetch)
		if got != c.want || (err != nil) != c.err {
			t.Errorf("%s: %q %v", c.n, got, err)
		}
		b, _ := os.ReadFile(exe)
		if (string(b) == string(good)) != (c.want != "") {
			t.Errorf("%s: program is now %q", c.n, b)
		}
		if _, e := os.Stat(exe + ".new"); e == nil {
			t.Errorf("%s: left a partial download behind", c.n)
		}
		if c.want != "" { // the same release again must do nothing
			if again, _ := update(exe, dir, fetch); again != "" {
				t.Errorf("installed twice")
			}
		}
	}
}
