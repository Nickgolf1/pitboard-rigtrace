package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Both are set when the app is built. An empty repo turns updating off.
var (
	version = "0.0.0"
	repo    = "" // owner/name on GitHub
)

type release struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

func parseVersion(s string) (v [3]int, ok bool) {
	p := strings.Split(s, ".")
	if len(p) != 3 {
		return v, false
	}
	for i, x := range p {
		n, err := strconv.Atoi(x)
		if err != nil || n < 0 || x != strconv.Itoa(n) {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func newer(a, b string) bool {
	x, ok1 := parseVersion(a)
	y, ok2 := parseVersion(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// update checks for a newer release and, if there is one, swaps it in for the file at exe.
// The running copy is only renamed, so nothing changes until the app next starts.
// It returns the version installed, or "" when already up to date.
func update(exe, dataDir string, fetch func(url, file string) error) (string, error) {
	if repo == "" {
		return "", errors.New("this copy has no update address")
	}
	base := "https://github.com/" + repo + "/releases/"
	info := filepath.Join(dataDir, "update.json")
	defer os.Remove(info)
	if err := fetch(fmt.Sprintf("%slatest/download/version.json?t=%d", base, time.Now().Unix()), info); err != nil {
		return "", err
	}
	b, err := os.ReadFile(info)
	if err != nil {
		return "", err
	}
	var r release
	if err := json.Unmarshal(b, &r); err != nil {
		return "", err
	}
	if !newer(r.Version, version) {
		return "", nil
	}
	// never install the same release twice, so a bad one can't restart the app in a loop
	mark := filepath.Join(dataDir, "installed.txt")
	if b, _ := os.ReadFile(mark); string(b) == r.Version {
		return "", nil
	}
	tmp, old := exe+".new", exe+".old"
	defer os.Remove(tmp)
	if err := fetch(base+"download/v"+r.Version+"/Pitboard.exe", tmp); err != nil {
		return "", err
	}
	if b, err = os.ReadFile(tmp); err != nil {
		return "", err
	}
	if h := sha256.Sum256(b); !strings.EqualFold(hex.EncodeToString(h[:]), r.SHA256) || len(b) < 2 || string(b[:2]) != "MZ" {
		return "", errors.New("the download was damaged")
	}
	if lite, _ := readBundle(exe); lite != nil { // carry the built-in Rig Trace Lite over to the new version
		if err := os.WriteFile(tmp, bundle(b, lite), 0o755); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(mark, []byte(r.Version), 0o644); err != nil {
		return "", err
	}
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(mark)
		return "", err
	}
	if err := os.Rename(tmp, exe); err != nil {
		os.Rename(old, exe) // put the working copy back
		os.Remove(mark)
		return "", err
	}
	return r.Version, nil
}
