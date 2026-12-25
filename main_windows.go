// Pitboard for Rig Trace: a spotter, race engineer and lap coach that lives on the Rig Trace overlay.
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	gdi     = syscall.NewLazyDLL("gdi32.dll")
	shell   = syscall.NewLazyDLL("shell32.dll")
	procs   = map[string]*syscall.LazyProc{}
	ownName = "PitboardForRigTrace"
)

const (
	rigClass = "RigTraceOnlyWindow"
	rigTray  = 0x8005 // what Rig Trace Lite's own tray icon sends it when clicked
)

// call runs a Windows function. UI thread only. The directive matters: it keeps anything pointed to
// by an argument in one place, and alive, until Windows has finished with it.
//
//go:uintptrescapes
func call(d *syscall.LazyDLL, n string, a ...uintptr) uintptr {
	p := procs[n]
	if p == nil {
		p = d.NewProc(n)
		procs[n] = p
	}
	r, _, _ := p.Call(a...)
	return r
}

type point struct{ X, Y int32 }
type message struct {
	hwnd           uintptr
	msg            uint32
	wparam, lparam uintptr
	time           uint32
	pt             point
	_              uint32
}
type wndClass struct {
	style                    uint32
	proc                     uintptr
	extra, wndExtra          int32
	inst, icon, cursor, back uintptr
	menu, name               *uint16
}
type monitorInfo struct {
	size       uint32
	full, work rect
	flags      uint32
}
type notifyIcon struct {
	size             uint32
	hwnd             uintptr
	id, flags, msg   uint32
	icon             uintptr
	tip              [128]uint16
	state, stateMask uint32
	info             [256]uint16
	version          uint32
	title            [64]uint16
	infoFlags        uint32
	guid             [16]byte
	balloon          uintptr
}
type paintStruct struct {
	hdc             uintptr
	erase           int32
	rc              rect
	restore, update int32
	_               [32]byte
}

type ui struct {
	a          *App
	hwnd, rig  uintptr
	inst       uintptr
	taskbar    uint32
	ops        []op
	pos        rect
	scale      float64
	shown      bool
	through    bool
	alpha      byte
	fonts      map[[2]int]uintptr
	rigSeen    bool
	toldFull   bool
	rigGone    time.Time
	lastRig    rect
	drag       bool
	free       bool      // not locked to Rig Trace
	placing    time.Time // until then the strip stays visible so it can be dragged
	rigNew     bool      // just attached: put Rig Trace back where it was
	rigShown   bool
	rigStill   time.Time // when Rig Trace last moved
	rigWas     rect
	rigHeld    bool      // shown by us, so hide it again afterwards
	rigIcon    bool      // its tray icon has been taken away, as ours covers both
	greet      time.Time // until then both overlays show, so it's clear the app has opened
	lastBusy   time.Time
	dragAt     point
	dragFrom   rect
	tick       int
	rigPath    string
	talk       *talker
	voiceNames []string
	updating   atomic.Bool
	restart    atomic.Bool // start the new version once this one has closed
}

var u *ui

// findRig finds the Rig Trace Lite window. The full Rig Trace may use the same kind of window,
// so it goes by the program each one belongs to. other is true when only a different one is open.
func findRig() (lite uintptr, other bool) {
	for h, i := uintptr(0), 0; i < 20; i++ {
		h = call(u32, "FindWindowExW", 0, h, uintptr(unsafe.Pointer(wstr(rigClass))), 0)
		if h == 0 {
			break
		}
		var pid uint32
		call(u32, "GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&pid)))
		p := call(k32, "OpenProcess", 0x1000, 0, uintptr(pid))
		if p == 0 {
			other = true
			continue
		}
		var buf [1024]uint16
		n := uint32(len(buf))
		ok := call(k32, "QueryFullProcessImageNameW", p, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
		syscall.CloseHandle(syscall.Handle(p))
		if ok != 0 && isLite(syscall.UTF16ToString(buf[:n])) {
			return h, false
		}
		other = true
	}
	return 0, other
}

// rigFile is the Rig Trace Lite to start: the built-in one, or one in the same folder. Never the full version.
func rigFile(data string) string {
	me, err := os.Executable()
	if err != nil {
		return ""
	}
	p, err := unpackLite(me, data)
	if err != nil {
		log.Print("built-in Rig Trace Lite: ", err)
	}
	if p != "" {
		return p
	}
	es, _ := os.ReadDir(filepath.Dir(me))
	for _, e := range es {
		if isLite(e.Name()) {
			return filepath.Join(filepath.Dir(me), e.Name())
		}
	}
	return ""
}

func main() {
	runtime.LockOSThread()
	debug.SetGCPercent(50)
	call(u32, "SetProcessDPIAware")
	if h := call(u32, "FindWindowW", uintptr(unsafe.Pointer(wstr(ownName))), 0); h != 0 {
		return // already running
	}
	st := newStore()
	if f, err := os.Create(filepath.Join(st.dir, "log.txt")); err == nil {
		log.SetOutput(f)
		defer f.Close()
	}
	a := &App{store: st, conf: st.config(), quit: make(chan struct{}), start: time.Now()}
	a.open = func(n string, h int) memory {
		if m := openShm(n, h); m != nil {
			return m
		}
		return nil
	}
	tk := newTalker(a)
	a.radio = &Radio{sp: tk, cfg: a.config}
	a.eng = newEngineer(a.radio, a.config, st)
	a.eng.beep = beep
	if slices.Contains(os.Args[1:], "-demo") {
		a.demo = newDemo()
	}
	u = &ui{a: a, talk: tk, fonts: map[[2]int]uintptr{}, scale: 1, rigPath: rigFile(st.dir), voiceNames: voices()}
	if h, _ := findRig(); h == 0 {
		if u.rigPath != "" {
			if err := exec.Command(u.rigPath).Start(); err != nil {
				log.Print("starting Rig Trace: ", err)
				a.say("Couldn't start Rig Trace Lite. Start it yourself and I'll attach", 15)
			}
		} else {
			a.say("Put me in the same folder as Rig Trace Lite, or start it and I'll attach", 15)
		}
	}
	go tk.fetchVoices()
	go a.loop()
	go a.input(pressed, startMic, stopMic)
	u.run()
	a.stop()
	a.radio.sp.Stop()
	stopMic()
	time.Sleep(120 * time.Millisecond)
	if u.restart.Load() {
		if exe, err := os.Executable(); err == nil {
			if err := exec.Command(exe).Start(); err != nil {
				log.Print("restarting: ", err)
			}
		}
	}
}

const (
	wmDestroy, wmPaint, wmClose, wmTimer    = 0x02, 0x0F, 0x10, 0x113
	wmMouseMove, wmLDown, wmLUp, wmRUp      = 0x200, 0x201, 0x202, 0x205
	wmErase, wmTray, wmContext              = 0x14, 0x8001, 0x7B
	exLayered, exTopmost, exTool, exNoFocus = 0x80000, 0x8, 0x80, 0x08000000
	exThrough                               = 0x20
	gwlEx                                   = ^uintptr(19) // -20
	minusOne                                = ^uintptr(0)
)

func (x *ui) run() {
	x.inst = call(k32, "GetModuleHandleW", 0)
	name := wstr(ownName)
	wc := wndClass{proc: syscall.NewCallback(wndProc), inst: x.inst, name: name, cursor: call(u32, "LoadCursorW", 0, 32512), icon: call(u32, "LoadIconW", x.inst, 1)}
	call(u32, "RegisterClassW", uintptr(unsafe.Pointer(&wc)))
	x.hwnd = call(u32, "CreateWindowExW", exLayered|exTopmost|exTool|exNoFocus, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0x80000000, 0, 0, 480, stripH, 0, 0, x.inst, 0)
	runtime.KeepAlive(name)
	if x.hwnd == 0 {
		log.Print("couldn't create the strip window")
		return
	}
	x.taskbar = uint32(call(u32, "RegisterWindowMessageW", uintptr(unsafe.Pointer(wstr("TaskbarCreated")))))
	x.tray(0)
	if call(u32, "RegisterHotKey", x.hwnd, 1, 1|2|0x4000, 'H') == 0 {
		log.Print("Ctrl+Alt+H is used by another program")
	}
	call(u32, "SetTimer", x.hwnd, 1, 33, 0)
	if x.a.conf.AutoUpdate && repo != "" {
		go x.checkUpdate(false)
	}
	var m message
	for int32(call(u32, "GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		call(u32, "TranslateMessage", uintptr(unsafe.Pointer(&m)))
		call(u32, "DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
}

func (x *ui) tray(action uintptr) {
	n := notifyIcon{hwnd: x.hwnd, id: 1, flags: 1 | 2 | 4, msg: wmTray, icon: call(u32, "LoadIconW", x.inst, 1)}
	n.size = uint32(unsafe.Sizeof(n))
	t, _ := syscall.UTF16FromString("Rig Trace Lite and Pitboard")
	copy(n.tip[:], t)
	call(shell, "Shell_NotifyIconW", action, uintptr(unsafe.Pointer(&n)))
}

func wndProc(h, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case wmPaint:
		u.paint()
		return 0
	case wmErase:
		return 1
	case wmTimer:
		u.follow()
		return 0
	case wmRUp:
		u.menu()
		return 0
	case wmTray:
		if l == wmRUp || l == wmLUp {
			u.menu()
		}
		return 0
	case wmLDown:
		if u.free { // a locked strip moves with Rig Trace instead
			call(u32, "GetCursorPos", uintptr(unsafe.Pointer(&u.dragAt)))
			u.drag, u.dragFrom = true, u.pos
			call(u32, "SetCapture", h)
		}
		return 0
	case wmMouseMove:
		if u.drag {
			var p point
			call(u32, "GetCursorPos", uintptr(unsafe.Pointer(&p)))
			dx, dy := p.X-u.dragAt.X, p.Y-u.dragAt.Y
			u.move(rect{u.dragFrom.L + dx, u.dragFrom.T + dy, u.dragFrom.R + dx, u.dragFrom.B + dy}, u.scale)
		}
		return 0
	case wmLUp:
		if u.drag {
			u.drag = false
			call(u32, "ReleaseCapture")
			u.a.change(func(c *Config) { c.X, c.Y = int(u.pos.L), int(u.pos.T) })
		}
		return 0
	case 0x312: // Ctrl+Alt+H
		u.a.change(func(c *Config) { c.HideStrip = !c.HideStrip })
		return 0
	case wmClose:
		call(u32, "DestroyWindow", h)
		return 0
	case wmDestroy:
		u.releaseRig()
		u.tray(2)
		call(u32, "PostQuitMessage", 0)
		return 0
	case u.taskbarMsg():
		u.tray(0)
		u.rigIcon = false // Rig Trace adds its icon again now too
		return 0
	}
	return call(u32, "DefWindowProcW", h, m, w, l)
}
func (x *ui) taskbarMsg() uint32 {
	if x.taskbar == 0 {
		return 0xFFFFFFFF
	}
	return x.taskbar
}

func (x *ui) screenFor(r rect) rect {
	mi := monitorInfo{}
	mi.size = uint32(unsafe.Sizeof(mi))
	m := call(u32, "MonitorFromRect", uintptr(unsafe.Pointer(&r)), 2)
	call(u32, "GetMonitorInfoW", m, uintptr(unsafe.Pointer(&mi)))
	return mi.full
}

func (x *ui) move(r rect, scale float64) {
	if r == x.pos && scale == x.scale {
		return
	}
	resized := r.w() != x.pos.w() || r.h() != x.pos.h()
	x.pos, x.scale = r, scale
	call(u32, "SetWindowPos", x.hwnd, minusOne, uintptr(r.L), uintptr(r.T), uintptr(r.w()), uintptr(r.h()), 0x10)
	if resized {
		c := uintptr(10*scale + 0.5)
		call(u32, "SetWindowRgn", x.hwnd, call(gdi, "CreateRoundRectRgn", 0, 0, uintptr(r.w()+1), uintptr(r.h()+1), c, c), 1)
		x.ops = nil
	}
}

// follow runs about 30 times a second: it copies Rig Trace's position, size, opacity, lock and visibility.
func (x *ui) follow() {
	x.tick++
	a := x.a
	a.mu.Lock()
	c, demoOn, live := a.conf, a.demo != nil, a.live
	driving := live && a.eng.pf.Driving
	hint := a.hint
	if a.now() > a.hintUntil {
		hint = ""
	}
	a.mu.Unlock()
	if x.rig != 0 && call(u32, "IsWindow", x.rig) == 0 {
		x.rig, x.rigGone = 0, time.Now()
	}
	if x.rig == 0 && x.tick%10 == 1 {
		h, other := findRig()
		if x.rig = h; h != 0 {
			if !x.rigSeen {
				x.greet = time.Now().Add(8 * time.Second)
				if hint == "" {
					hint = "Ready. We'll be here when you drive"
					a.mu.Lock()
					a.say(hint, 8)
					a.mu.Unlock()
				}
			}
			x.rigSeen, x.rigNew, x.rigShown, x.rigHeld, x.rigIcon = true, true, false, false, false
		} else if other && !x.rigSeen && x.tick > 200 && !x.toldFull {
			x.toldFull = true
			a.mu.Lock()
			a.say("The full Rig Trace is open. Close it, then start me again for Lite", 15)
			a.mu.Unlock()
		}
	}
	if x.rig == 0 && x.rigSeen && time.Since(x.rigGone) > 3*time.Second { // Rig Trace was closed, so close too
		call(u32, "DestroyWindow", x.hwnd)
		return
	}
	alpha, through, want := byte(222), false, !c.HideStrip
	rigVisible := x.rig != 0 && call(u32, "IsWindowVisible", x.rig) != 0
	if x.rig != 0 {
		rigVisible = x.showRig(rigVisible, demoOn || time.Now().Before(x.greet), driving)
		if !x.rigIcon && x.tick%30 == 0 {
			x.rigIcon = x.dropRigIcon()
		}
	}
	if driving || hint != "" || rigVisible {
		x.lastBusy = time.Now()
	}
	if c.HideIdle && time.Since(x.lastBusy) > 3*time.Second {
		want = false
	}
	x.free = x.rig == 0 || c.Dock == "free"
	if x.rig != 0 {
		var r rect
		call(u32, "GetWindowRect", x.rig, uintptr(unsafe.Pointer(&r)))
		visible := rigVisible
		r = x.rememberRig(r, visible, c)
		if r.w() > 50 && r.h() > 30 && r.L > -30000 {
			x.lastRig = r
		}
		if x.lastRig.w() > 0 {
			p, s := place(x.lastRig, x.screenFor(x.lastRig), c.Dock == "above")
			if x.free { // same size, but where it was dragged to
				if c.X != 0 || c.Y != 0 {
					p = rect{int32(c.X), int32(c.Y), int32(c.X + p.w()), int32(c.Y + p.h())}
					p = onScreen(p, x.screenFor(p))
				}
			}
			if !x.drag {
				x.move(p, s)
			}
		}
		var key, fl uint32
		if call(u32, "GetLayeredWindowAttributes", x.rig, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&alpha)), uintptr(unsafe.Pointer(&fl))) == 0 || fl&2 == 0 || alpha < 40 {
			alpha = 222
		}
		through = call(u32, "GetWindowLongPtrW", x.rig, gwlEx)&exThrough != 0
		want = want && (visible || demoOn || hint != "") && x.lastRig.w() > 0
	} else if !x.drag {
		l, t := int32(c.X), int32(c.Y)
		if l == 0 && t == 0 {
			sw, sh := int32(call(u32, "GetSystemMetrics", 0)), int32(call(u32, "GetSystemMetrics", 1))
			l, t = sw/2-240, sh*3/4
		}
		p := rect{l, t, l + 480, t + stripH}
		x.move(onScreen(p, x.screenFor(p)), 1)
	}
	if x.drag || time.Now().Before(x.placing) { // being put in place
		want, through = !c.HideStrip, false
	} else if x.free && !driving {
		through = false
	}
	if alpha != x.alpha {
		x.alpha = alpha
		call(u32, "SetLayeredWindowAttributes", x.hwnd, 0, uintptr(alpha), 2)
	}
	if through != x.through {
		x.through = through
		ex := uintptr(exLayered | exTopmost | exTool | exNoFocus)
		if through {
			ex |= exThrough
		}
		call(u32, "SetWindowLongPtrW", x.hwnd, gwlEx, ex)
	}
	if want != x.shown {
		x.shown = want
		if want {
			call(u32, "ShowWindow", x.hwnd, 4)
		} else {
			call(u32, "ShowWindow", x.hwnd, 0)
		}
	}
	if x.tick%90 == 0 && want { // games can push themselves above other windows
		call(u32, "SetWindowPos", x.hwnd, minusOne, 0, 0, 0, 0, 0x13)
	}
	if !want || x.tick%3 != 0 {
		return
	}
	a.mu.Lock()
	ops := strip(a.eng, a.radio, hint, a.now(), x.pos.w(), x.scale, live)
	a.mu.Unlock()
	if !slices.Equal(ops, x.ops) { // only redraw when something changed
		x.ops = ops
		call(u32, "InvalidateRect", x.hwnd, 0, 0)
	}
}

// showRig keeps Rig Trace on screen during the demo and just after opening, then hides it again
// if it was us who showed it. Returns whether it's visible now.
func (x *ui) showRig(visible, hold, driving bool) bool {
	switch {
	case hold && !visible && (!x.rigHeld || x.tick%30 == 0):
		x.rigHeld = true
		call(u32, "ShowWindow", x.rig, 8) // without taking the keyboard from anything
		return true
	case !hold && x.rigHeld:
		x.rigHeld = false
		if visible && !driving {
			call(u32, "ShowWindow", x.rig, 0)
			return false
		}
	}
	return visible
}

// dropRigIcon takes away Rig Trace's tray icon. Its menu is in ours instead.
func (x *ui) dropRigIcon() bool {
	n := notifyIcon{hwnd: x.rig, id: 1}
	n.size = uint32(unsafe.Sizeof(n))
	return call(shell, "Shell_NotifyIconW", 2, uintptr(unsafe.Pointer(&n))) != 0
}

// releaseRig leaves Rig Trace as it was, for when it carries on without us.
func (x *ui) releaseRig() {
	if x.rig == 0 || call(u32, "IsWindow", x.rig) == 0 {
		return
	}
	if x.rigHeld {
		call(u32, "ShowWindow", x.rig, 0)
	}
	if x.rigIcon { // it puts its icon back when told the taskbar is new
		call(u32, "PostMessageW", x.rig, uintptr(x.taskbar), 0, 0)
	}
}

// rigMenu opens Rig Trace's own menu, the way clicking its icon would.
func (x *ui) rigMenu() {
	var pid uint32
	call(u32, "GetWindowThreadProcessId", x.rig, uintptr(unsafe.Pointer(&pid)))
	call(u32, "AllowSetForegroundWindow", uintptr(pid))
	call(u32, "PostMessageW", x.rig, rigTray, 1, wmRUp)
}

// rememberRig puts Rig Trace back where it was last time, then keeps note of where it's moved to.
func (x *ui) rememberRig(r rect, visible bool, c Config) rect {
	if x.rigNew || (visible && !x.rigShown) { // on attaching, and again when it first appears, as it may place itself then
		x.rigNew, x.rigShown = false, visible
		if c.RigSaved {
			to := rect{int32(c.RigX), int32(c.RigY), int32(c.RigX + r.w()), int32(c.RigY + r.h())}
			to = onScreen(to, x.screenFor(to))
			if to != r {
				call(u32, "SetWindowPos", x.rig, 0, uintptr(to.L), uintptr(to.T), 0, 0, 0x1|0x4|0x10)
				r = to
			}
		}
		x.rigWas, x.rigStill = r, time.Now()
		return r
	}
	if r != x.rigWas {
		x.rigWas, x.rigStill = r, time.Now()
	}
	if visible && r.L > -30000 && time.Since(x.rigStill) > time.Second && (!c.RigSaved || c.RigX != int(r.L) || c.RigY != int(r.T)) {
		x.a.change(func(c *Config) { c.RigX, c.RigY, c.RigSaved = int(r.L), int(r.T), true })
	}
	return r
}

func rgb(c uint32) uintptr { return uintptr(c>>16&255 | c&0xFF00 | c&255<<16) }

func (x *ui) font(size int, bold bool) uintptr {
	w := 400
	if bold {
		w = 600
	}
	k := [2]int{size, w}
	if x.fonts[k] == 0 {
		if len(x.fonts) > 24 { // after lots of resizing
			for _, f := range x.fonts {
				call(gdi, "DeleteObject", f)
			}
			clear(x.fonts)
		}
		x.fonts[k] = call(gdi, "CreateFontW", uintptr(-size), 0, 0, 0, uintptr(w), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wstr("Segoe UI"))))
	}
	return x.fonts[k]
}

func (x *ui) paint() {
	var ps paintStruct
	dc := call(u32, "BeginPaint", x.hwnd, uintptr(unsafe.Pointer(&ps)))
	w, h := uintptr(x.pos.w()), uintptr(x.pos.h())
	mem := call(gdi, "CreateCompatibleDC", dc)
	bmp := call(gdi, "CreateCompatibleBitmap", dc, w, h)
	oldB := call(gdi, "SelectObject", mem, bmp)
	call(gdi, "SetBkMode", mem, 1)
	oldF := uintptr(0)
	for i := range x.ops {
		o := &x.ops[i]
		r := rect{int32(o.X), int32(o.Y), int32(o.X + o.W), int32(o.Y + o.H)}
		if o.Text == "" {
			b := call(gdi, "CreateSolidBrush", rgb(o.Color))
			call(u32, "FillRect", mem, uintptr(unsafe.Pointer(&r)), b)
			call(gdi, "DeleteObject", b)
			continue
		}
		f := call(gdi, "SelectObject", mem, x.font(o.Size, o.Bold))
		if oldF == 0 {
			oldF = f
		}
		call(gdi, "SetTextColor", mem, rgb(o.Color))
		t := wstr(o.Text)
		call(u32, "DrawTextW", mem, uintptr(unsafe.Pointer(t)), minusOne, uintptr(unsafe.Pointer(&r)), uintptr(o.Align)|0x4|0x20|0x800|0x8000)
		runtime.KeepAlive(t)
	}
	call(gdi, "BitBlt", dc, 0, 0, w, h, mem, 0, 0, 0xCC0020)
	if oldF != 0 {
		call(gdi, "SelectObject", mem, oldF)
	}
	call(gdi, "SelectObject", mem, oldB)
	call(gdi, "DeleteObject", bmp)
	call(gdi, "DeleteDC", mem)
	call(u32, "EndPaint", x.hwnd, uintptr(unsafe.Pointer(&ps)))
}

// ---- right-click menu ----

type menuBuilder struct{ act []func() }

func (b *menuBuilder) item(m uintptr, t string, on bool, f func()) {
	b.act = append(b.act, f)
	fl := uintptr(0)
	if on {
		fl = 8
	}
	p := wstr(t)
	call(u32, "AppendMenuW", m, fl, uintptr(len(b.act)), uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}
func (b *menuBuilder) sub(m uintptr, t string) uintptr {
	s := call(u32, "CreatePopupMenu")
	p := wstr(t)
	call(u32, "AppendMenuW", m, 0x10, s, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	return s
}
func (b *menuBuilder) line(m uintptr) { call(u32, "AppendMenuW", m, 0x800, 0, 0) }

func talkName(b string) string {
	var x, y int
	if n, _ := fmt.Sscanf(b, "joy:%d:%d", &x, &y); n == 2 {
		return fmt.Sprintf("wheel button %d", y+1)
	}
	if n, _ := fmt.Sscanf(b, "key:%d", &x); n == 1 {
		switch {
		case x >= 112 && x <= 135:
			return fmt.Sprintf("F%d", x-111)
		case x >= 48 && x <= 90:
			return string(rune(x))
		}
		return fmt.Sprintf("key %d", x)
	}
	return "not set"
}

func (x *ui) menu() {
	a := x.a
	a.mu.Lock()
	c, demoOn := a.conf, a.demo != nil
	a.mu.Unlock()
	b := &menuBuilder{}
	root := call(u32, "CreatePopupMenu")
	flip := func(m uintptr, t string, on bool, f func(*Config)) { b.item(m, t, on, func() { a.change(f) }) }
	if x.rig != 0 {
		b.item(root, "Rig Trace Lite settings...", false, x.rigMenu)
		b.line(root)
	}
	ask := b.sub(root, "Ask the engineer")
	for _, q := range [][2]string{{"Fuel", "how's my fuel"}, {"Gaps", "what's the gap"}, {"Should I pit?", "should I pit"}, {"Where am I losing time?", "where am I losing time"}, {"Tyres", "how are my tyres"},
		{"Best lap", "what's my best lap"}, {"Time left", "how long left"}, {"Weather", "how's the weather"}, {"Say again", "say again"}} {
		b.item(ask, q[0], false, func() { a.mu.Lock(); a.eng.ask(q[1], a.now()); a.mu.Unlock() })
	}
	b.line(root)
	sm := b.sub(root, "Spotter")
	flip(sm, "On", c.Spotter, func(c *Config) { c.Spotter = !c.Spotter })
	flip(sm, "Also in practice and qualifying", c.SpotAlways, func(c *Config) { c.SpotAlways = !c.SpotAlways })
	flip(root, "Race engineer", c.Engineer, func(c *Config) { c.Engineer = !c.Engineer })
	co := b.sub(root, "Lap coach")
	flip(co, "Corner tips in practice", c.Coach, func(c *Config) { c.Coach = !c.Coach })
	flip(co, "Corner tips in races", c.CoachInRace, func(c *Config) { c.CoachInRace = !c.CoachInRace })
	flip(co, "Beep before my best lap's braking points", c.BrakeBeep, func(c *Config) { c.BrakeBeep = !c.BrakeBeep })
	for _, v := range []float64{0.4, 0.6, 0.8, 1.0} {
		flip(co, fmt.Sprintf("Beep %.1f s early", v), c.BrakeLead == v, func(c *Config) { c.BrakeLead = v })
	}
	ch := b.sub(root, "What the engineer says")
	flip(ch, "Only talk on the straights", c.QuietInCorners, func(c *Config) { c.QuietInCorners = !c.QuietInCorners })
	flip(ch, "Lap times in races", c.LapTimes, func(c *Config) { c.LapTimes = !c.LapTimes })
	flip(ch, "Qualifying help: gaps and clear track", c.QualiHelp, func(c *Config) { c.QualiHelp = !c.QualiHelp })
	b.line(ch)
	for _, n := range []int{1, 2, 3, 5, 0} {
		t := fmt.Sprintf("Gaps every %d laps", n)
		if n == 0 {
			t = "No gap updates"
		} else if n == 1 {
			t = "Gaps every lap"
		}
		flip(ch, t, c.GapEvery == n, func(c *Config) { c.GapEvery = n })
	}
	re := b.sub(ch, "Fuel and tyre reports")
	for _, n := range []int{1, 2, 4, 6, 10, 0} {
		t := fmt.Sprintf("Every %d laps", n)
		if n == 0 {
			t = "Only when it matters"
		} else if n == 1 {
			t = "Every lap"
		}
		flip(re, t, c.ReportEvery == n, func(c *Config) { c.ReportEvery = n })
	}
	pl := b.sub(ch, "Time lost in a pit stop")
	flip(pl, "Learn it from real stops", c.AutoPit, func(c *Config) { c.AutoPit = !c.AutoPit })
	b.line(pl)
	for _, v := range []float64{20, 25, 30, 35, 45, 60, 80} {
		flip(pl, fmt.Sprintf("%.0f seconds", v), c.PitLoss == v, func(c *Config) { c.PitLoss = v })
	}
	sw := b.sub(root, "Swearing")
	for i, t := range []string{"Off", "Some", "Lots"} {
		flip(sw, t, c.Swear == i, func(c *Config) { c.Swear = i })
	}
	vo := b.sub(root, "Voices")
	pick := func(t string, spotter bool, cur string, set func(*Config, string)) {
		m := b.sub(vo, t)
		choose := func(label, name string) {
			b.item(m, label, cur == name, func() {
				a.change(func(c *Config) { set(c, name) })
				go x.talk.fetchVoices()
			})
		}
		for _, r := range recipes() {
			if r.Spotter == spotter {
				choose(r.Name+" ("+r.About+")", r.Name)
			}
		}
		b.line(m)
		for _, v := range x.voiceNames {
			choose("Windows: "+strings.TrimSuffix(strings.TrimPrefix(v, "Microsoft "), " Desktop"), v)
		}
	}
	pick("Engineer", false, c.EngineerVoice, func(c *Config, v string) { c.EngineerVoice = v })
	pick("Spotter", true, c.SpotterVoice, func(c *Config, v string) { c.SpotterVoice = v })
	flip(vo, "Radio sound", c.RadioSound, func(c *Config) { c.RadioSound = !c.RadioSound })
	vl := b.sub(vo, "Volume")
	for _, v := range []int{25, 50, 75, 100} {
		flip(vl, fmt.Sprintf("%d%%", v), c.Volume == v, func(c *Config) { c.Volume = v })
	}
	sp := b.sub(vo, "Speed (Windows voices)")
	for i, t := range []string{"Slow", "Normal", "Quick", "Very quick"} {
		v := []int{-1, 1, 3, 5}[i]
		flip(sp, t, c.Rate == v, func(c *Config) { c.Rate = v })
	}
	b.item(vo, "Test the voices", false, func() {
		a.mu.Lock()
		n := a.now()
		a.eng.call(n, pUrgent, "test", 20, "test")
		a.radio.say(n, "spotter", pUrgent, "spot", 20, a.eng.script.pick(spotLines, "left", 0))
		a.mu.Unlock()
	})
	mi := b.sub(root, "Talk to the engineer")
	flip(mi, "Listen to my microphone", c.Mic, func(c *Config) { c.Mic = !c.Mic })
	b.item(mi, "Set push to talk ("+talkName(c.Talk)+")", false, func() {
		a.mu.Lock()
		a.say("Press a wheel button or key...", 8)
		a.mu.Unlock()
		go func() {
			got := learnButton(8 * time.Second)
			if got != "" {
				a.change(func(c *Config) { c.Talk, c.Mic = got, true }) // no use without the microphone
			}
			a.mu.Lock()
			if got == "" {
				a.say("Didn't see a button. Try again", 5)
			} else {
				a.say("Hold "+talkName(got)+" and ask, like \"how's my fuel\"", 8)
			}
			a.mu.Unlock()
		}()
	})
	flip(mi, "No button, say \"engineer\" first", c.Talk == "", func(c *Config) { c.Talk = "" })
	b.line(root)
	ps := b.sub(root, "Strip position")
	flip(ps, "Locked under Rig Trace", c.Dock == "under", func(c *Config) { c.Dock = "under" })
	flip(ps, "Locked above Rig Trace", c.Dock == "above", func(c *Config) { c.Dock = "above" })
	b.item(ps, "Unlocked, drag it anywhere", c.Dock == "free", func() {
		a.change(func(c *Config) {
			if c.Dock != "free" { // start from where it is now
				c.Dock, c.X, c.Y = "free", int(x.pos.L), int(x.pos.T)
			}
		})
		x.placing = time.Now().Add(20 * time.Second)
		a.mu.Lock()
		a.say("Drag me where you want me", 20)
		a.mu.Unlock()
	})
	flip(root, "Hide strip, voices only    Ctrl+Alt+H", c.HideStrip, func(c *Config) { c.HideStrip = !c.HideStrip })
	flip(root, "Hide strip when not driving", c.HideIdle, func(c *Config) { c.HideIdle = !c.HideIdle })
	b.item(root, "Demo race", demoOn, a.toggleDemo)
	up := b.sub(root, "Updates (version "+version+")")
	flip(up, "Update automatically", c.AutoUpdate, func(c *Config) { c.AutoUpdate = !c.AutoUpdate })
	b.item(up, "Check now", false, func() { go x.checkUpdate(true) })
	b.line(root)
	rig := x.rig
	if rig != 0 {
		b.item(root, "Exit", false, func() {
			call(u32, "PostMessageW", rig, wmClose, 0, 0)
			call(u32, "DestroyWindow", x.hwnd)
		})
	}
	b.item(root, "Exit Pitboard only", false, func() { call(u32, "DestroyWindow", x.hwnd) })
	var p point
	call(u32, "GetCursorPos", uintptr(unsafe.Pointer(&p)))
	call(u32, "SetForegroundWindow", x.hwnd)
	n := int(call(u32, "TrackPopupMenu", root, 0x100|0x2, uintptr(p.X), uintptr(p.Y), 0, x.hwnd, 0))
	call(u32, "PostMessageW", x.hwnd, 0, 0, 0)
	call(u32, "DestroyMenu", root)
	if n > 0 && n <= len(b.act) {
		b.act[n-1]()
	}
}
