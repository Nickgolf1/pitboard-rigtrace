package main

import (
	"fmt"
	"log"
	"os"
	"syscall"
	"unsafe"
)

var download = syscall.NewLazyDLL("urlmon.dll").NewProc("URLDownloadToFileW")

// fetchFile uses Windows' own downloader, which keeps this program small.
func fetchFile(url, file string) error {
	os.Remove(file)
	u, f := wstr(url), wstr(file)
	if r, _, _ := download.Call(0, uintptr(unsafe.Pointer(u)), uintptr(unsafe.Pointer(f)), 0, 0); r != 0 {
		return fmt.Errorf("download failed (0x%x)", uint32(r))
	}
	return nil
}

// checkUpdate runs in the background. asked is true when it came from the menu.
func (x *ui) checkUpdate(asked bool) {
	if !x.updating.CompareAndSwap(false, true) {
		return
	}
	defer x.updating.Store(false)
	a := x.a
	tell := func(t string, s float64) { a.mu.Lock(); a.say(t, s); a.mu.Unlock() }
	exe, err := os.Executable()
	v := ""
	if err == nil {
		os.Remove(exe + ".old") // left over from the last update
		if asked {
			tell("Checking for updates...", 10)
		}
		v, err = update(exe, a.store.dir, fetchFile)
	}
	switch {
	case err != nil:
		log.Print("update: ", err)
		if asked {
			tell("Couldn't update: "+err.Error(), 8)
		}
	case v != "":
		log.Print("installed ", v)
		a.mu.Lock()
		busy := a.live
		a.mu.Unlock()
		if busy { // never interrupt a session
			tell("Version "+v+" is ready. You'll get it next time you start", 8)
			return
		}
		x.restart.Store(true)
		postMsg.Call(x.hwnd, wmClose, 0, 0)
	case asked:
		tell("You're on the latest version, "+version, 5)
	}
}

var postMsg = u32.NewProc("PostMessageW")
