package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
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

// The sound card calls should fail cleanly on a machine without one.
func TestWave(t *testing.T) {
	w := &wave{}
	err := w.play(make([]int16, 1600), 16000)
	t.Log("play:", err)
	if err == nil {
		w.stop()
	}
	if w.busy() {
		t.Error("still busy after stopping")
	}
}

func TestVoices(t *testing.T) { t.Log(voices()) }

// Setting and reading back proves the speech calls land where they should, even without a sound card.
func TestSpeechControls(t *testing.T) {
	runtime.LockOSThread()
	coInit.Call(0, 0)
	v, hr := newVoice()
	if hr != 0 || v == nil {
		t.Fatalf("no voice: 0x%x", hr)
	}
	for _, r := range []int32{-5, 0, 7} {
		v.call(vSetRate, uintptr(r))
		var got int32
		v.call(vSetRate+1, uintptr(unsafe.Pointer(&got)))
		if got != r {
			t.Errorf("speed %d read back as %d", r, got)
		}
	}
	for _, r := range []uint16{0, 50, 100} {
		v.call(vSetVolume, uintptr(r))
		var got uint16
		v.call(vSetVolume+1, uintptr(unsafe.Pointer(&got)))
		if got != r {
			t.Errorf("volume %d read back as %d", r, got)
		}
	}
	if r := v.call(vWaitDone, 0); r != 0 {
		t.Errorf("idle voice reports busy: 0x%x", r)
	}
}

func TestNewestVoiceFile(t *testing.T) {
	d := t.TempDir()
	a, b := filepath.Join(d, "Mack-b.pbv"), filepath.Join(d, "Mack-d.pbv")
	os.WriteFile(a, nil, 0o644)
	os.WriteFile(b, nil, 0o644)
	os.Chtimes(b, time.Now(), time.Now().Add(-time.Hour))
	if newest([]string{a, b}) != a {
		t.Error("picked the older voice")
	}
}
