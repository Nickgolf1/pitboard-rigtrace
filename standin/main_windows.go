// A stand-in for the Rig Trace window, used only by the Windows check.
package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

//go:uintptrescapes
func call(d *syscall.LazyDLL, n string, a ...uintptr) uintptr {
	r, _, _ := d.NewProc(n).Call(a...)
	return r
}

func main() {
	runtime.LockOSThread()
	u, k, g := syscall.NewLazyDLL("user32.dll"), syscall.NewLazyDLL("kernel32.dll"), syscall.NewLazyDLL("gdi32.dll")
	inst := call(k, "GetModuleHandleW", 0)
	name, _ := syscall.UTF16PtrFromString("RigTraceOnlyWindow")
	wc := struct {
		style                    uint32
		proc                     uintptr
		extra, wndExtra          int32
		inst, icon, cursor, back uintptr
		menu, name               *uint16
	}{proc: syscall.NewCallback(func(h, m, w, l uintptr) uintptr {
		if m == 2 {
			call(u, "PostQuitMessage", 0)
			return 0
		}
		return call(u, "DefWindowProcW", h, m, w, l)
	}), inst: inst, back: call(g, "CreateSolidBrush", 0x191310), name: name}
	call(u, "RegisterClassW", uintptr(unsafe.Pointer(&wc)))
	h := call(u, "CreateWindowExW", 0xC0008, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0x80000000, 200, 150, 480, 190, 0, 0, inst, 0)
	call(u, "SetLayeredWindowAttributes", h, 0, 222, 2)
	call(u, "ShowWindow", h, 4)
	var m [48]byte
	for int32(call(u, "GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		call(u, "DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
}
