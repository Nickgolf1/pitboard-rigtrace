package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// A copy of Pitboard can carry the owner's Rig Trace Lite on the end of its own file:
// the program itself, its SHA-256, its length, then this marker. It is never changed, only unpacked.
const bundleMark = "PBRIGTR1"

func bundle(app, lite []byte) []byte {
	h := sha256.Sum256(lite)
	o := append(append(append([]byte{}, app...), lite...), h[:]...)
	o = binary.LittleEndian.AppendUint64(o, uint64(len(lite)))
	return append(o, bundleMark...)
}

// readBundle returns the program carried by the file at path, or nil when there isn't one.
func readBundle(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	end, err := f.Seek(0, io.SeekEnd)
	if err != nil || end < 48 {
		return nil, err
	}
	var t [48]byte
	if _, err := f.ReadAt(t[:], end-48); err != nil {
		return nil, err
	}
	if string(t[40:]) != bundleMark {
		return nil, nil
	}
	n := binary.LittleEndian.Uint64(t[32:40])
	if n == 0 || n > 64<<20 || int64(n) > end-48 {
		return nil, errors.New("the built-in Rig Trace is damaged")
	}
	b := make([]byte, n)
	if _, err := f.ReadAt(b, end-48-int64(n)); err != nil {
		return nil, err
	}
	if h := sha256.Sum256(b); !bytes.Equal(h[:], t[:32]) {
		return nil, errors.New("the built-in Rig Trace is damaged")
	}
	return b, nil
}

// unpackLite writes the built-in Rig Trace Lite into dir, if exe carries one, and returns where it is.
// A copy that is already there and identical is left alone, because it may be running.
func unpackLite(exe, dir string) (string, error) {
	out := filepath.Join(dir, "RigTrace-Lite.exe")
	b, err := readBundle(exe)
	if b == nil {
		if _, e := os.Stat(out); e == nil { // unpacked by an earlier version
			return out, err
		}
		return "", err
	}
	if have, e := os.ReadFile(out); e == nil && bytes.Equal(have, b) {
		return out, nil
	}
	if err := os.WriteFile(out+".new", b, 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(out+".new", out); err != nil {
		os.Remove(out + ".new")
		return "", err
	}
	return out, nil
}

// isLite tells Rig Trace Lite from the full Rig Trace by its file name.
func isLite(path string) bool {
	n := strings.ToLower(path[strings.LastIndexAny(path, `/\`)+1:])
	return strings.HasSuffix(n, ".exe") && !strings.HasPrefix(n, "pitboard") && strings.Contains(n, "lite") &&
		strings.Contains(strings.NewReplacer(" ", "", "-", "", "_", "").Replace(n), "rigtrace")
}
