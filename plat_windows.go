package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	k32         = syscall.NewLazyDLL("kernel32.dll")
	u32         = syscall.NewLazyDLL("user32.dll")
	ole         = syscall.NewLazyDLL("ole32.dll")
	winmm       = syscall.NewLazyDLL("winmm.dll")
	adv         = syscall.NewLazyDLL("advapi32.dll")
	openMapping = k32.NewProc("OpenFileMappingW")
	mapView     = k32.NewProc("MapViewOfFile")
	unmapView   = k32.NewProc("UnmapViewOfFile")
	virtQuery   = k32.NewProc("VirtualQuery")
	moveMem     = k32.NewProc("RtlMoveMemory")
	keyState    = u32.NewProc("GetAsyncKeyState")
	joyGet      = winmm.NewProc("joyGetPosEx")
	playSound   = winmm.NewProc("PlaySoundW")
	coInit      = ole.NewProc("CoInitializeEx")
	coCreate    = ole.NewProc("CoCreateInstance")
	regEnum     = adv.NewProc("RegEnumKeyExW")
)

func wstr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}

// ---- shared memory, always opened read-only ----

type shm struct {
	h, p uintptr
	buf  []byte
}

type memInfo struct {
	base, allocBase uintptr
	allocProt       uint32
	partition       uint16
	_               uint16
	size            uintptr
	state, prot, ty uint32
	_               uint32
}

func openShm(name string, hint int) *shm {
	h, _, _ := openMapping.Call(4, 0, uintptr(unsafe.Pointer(wstr(name))))
	if h == 0 {
		return nil
	}
	p, _, _ := mapView.Call(h, 4, 0, 0, 0)
	if p == 0 {
		syscall.CloseHandle(syscall.Handle(h))
		return nil
	}
	var mi memInfo
	virtQuery.Call(p, uintptr(unsafe.Pointer(&mi)), unsafe.Sizeof(mi))
	n := int(mi.size)
	if n <= 0 || n > 16<<20 {
		n = 4096
	}
	if hint > 0 && n > hint+4096 {
		n = hint + 4096
	}
	return &shm{h, p, make([]byte, n)}
}
func (s *shm) read() []byte {
	moveMem.Call(uintptr(unsafe.Pointer(&s.buf[0])), s.p, uintptr(len(s.buf)))
	return s.buf
}
func (s *shm) close() {
	unmapView.Call(s.p)
	syscall.CloseHandle(syscall.Handle(s.h))
}

// ---- voice: Windows' built-in speech (SAPI) ----

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

var (
	clsidVoice = guid{0x96749377, 0x3391, 0x11D2, [8]byte{0x9E, 0xE3, 0x00, 0xC0, 0x4F, 0x79, 0x73, 0x96}}
	iidVoice   = guid{0x6C44DF74, 0x72B9, 0x4992, [8]byte{0xA1, 0xEC, 0xEF, 0x99, 0x6E, 0x04, 0x22, 0xD4}}
)

type comObj struct{ vt *[40]uintptr }

const (
	vSpeak     = 20
	vSetRate   = 28
	vSetVolume = 30
	vWaitDone  = 32
)

//go:uintptrescapes
func (o *comObj) call(i int, a ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vt[i], append([]uintptr{uintptr(unsafe.Pointer(o))}, a...)...)
	return r
}

type sayCmd struct {
	text, voice  string
	rate, volume int
	stop         bool
}
type sapi struct {
	c    chan sayCmd
	busy atomic.Bool
}

func newSapi() *sapi {
	s := &sapi{c: make(chan sayCmd, 16)}
	go s.run()
	return s
}
func (s *sapi) say(t, v string, r, vol int) {
	s.busy.Store(true)
	select {
	case s.c <- sayCmd{t, v, r, vol, false}:
	default:
		s.busy.Store(false)
	}
}
func (s *sapi) Stop() {
	select {
	case s.c <- sayCmd{stop: true}:
	default:
	}
}
func (s *sapi) Busy() bool { return s.busy.Load() }

func (o *comObj) speak(text string, flags uintptr) uintptr {
	p := wstr(text)
	hr := o.call(vSpeak, uintptr(unsafe.Pointer(p)), flags, 0)
	runtime.KeepAlive(p)
	return hr
}

func newVoice() (v *comObj, hr uintptr) {
	hr, _, _ = coCreate.Call(uintptr(unsafe.Pointer(&clsidVoice)), 0, 23, uintptr(unsafe.Pointer(&iidVoice)), uintptr(unsafe.Pointer(&v)))
	return v, hr
}

func (s *sapi) run() {
	runtime.LockOSThread()
	coInit.Call(0, 0)
	v, hr := newVoice()
	if hr != 0 || v == nil {
		log.Printf("speech unavailable: 0x%x", hr)
		for range s.c {
			s.busy.Store(false)
		}
		return
	}
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	const async, purge, isXML, notXML = 1, 2, 8, 16
	for {
		var c sayCmd
		if s.busy.Load() {
			select {
			case c = <-s.c:
			case <-time.After(20 * time.Millisecond):
				if v.call(vWaitDone, 0) == 0 && len(s.c) == 0 {
					s.busy.Store(false)
				}
				continue
			}
		} else {
			c = <-s.c
		}
		if c.stop {
			v.speak("", async|purge|notXML)
			continue
		}
		v.call(vSetRate, uintptr(c.rate))
		v.call(vSetVolume, uintptr(c.volume))
		say := c.text
		flags := uintptr(async | purge | notXML)
		if c.voice != "" {
			say, flags = `<voice required="Name=`+esc.Replace(c.voice)+`">`+esc.Replace(c.text)+`</voice>`, async|purge|isXML
		}
		if hr := v.speak(say, flags); int32(hr) < 0 {
			// that voice may have been uninstalled: use the default one
			hr = v.speak(c.text, async|purge|notXML)
			if int32(hr) < 0 {
				log.Printf("speech failed: 0x%x", uint32(hr))
			}
		}
		s.busy.Store(true)
	}
}

func voices() []string {
	const root = `SOFTWARE\Microsoft\Speech\Voices\Tokens`
	var k syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, wstr(root), 0, syscall.KEY_READ, &k) != nil {
		return nil
	}
	defer syscall.RegCloseKey(k)
	var out []string
	for i := 0; i < 100; i++ {
		var nm [256]uint16
		n := uint32(len(nm))
		if r, _, _ := regEnum.Call(uintptr(k), uintptr(i), uintptr(unsafe.Pointer(&nm[0])), uintptr(unsafe.Pointer(&n)), 0, 0, 0, 0); r != 0 {
			break
		}
		var ak syscall.Handle
		if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, wstr(root+`\`+syscall.UTF16ToString(nm[:n])+`\Attributes`), 0, syscall.KEY_READ, &ak) != nil {
			continue
		}
		var val [256]uint16
		sz, ty := uint32(len(val)*2), uint32(0)
		if syscall.RegQueryValueEx(ak, wstr("Name"), nil, &ty, (*byte)(unsafe.Pointer(&val[0])), &sz) == nil {
			if s := syscall.UTF16ToString(val[:]); s != "" {
				out = append(out, s)
			}
		}
		syscall.RegCloseKey(ak)
	}
	return out
}

// ---- brake beep ----

var beepWav = func() []byte {
	const rate, n = 22050, 2600
	b := make([]byte, 44+n*2)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], 36+n*2)
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], rate)
	binary.LittleEndian.PutUint32(b[28:], rate*2)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], n*2)
	for i := 0; i < n; i++ {
		env := math.Min(1, math.Min(float64(i), float64(n-i))/200)
		binary.LittleEndian.PutUint16(b[44+i*2:], uint16(int16(9000*env*math.Sin(2*math.Pi*880*float64(i)/rate))))
	}
	return b
}()

func beep() { // from memory, without waiting, without a fallback sound
	playSound.Call(uintptr(unsafe.Pointer(&beepWav[0])), 0, 0x0004|0x0001|0x0002)
}

// ---- push to talk ----

type joyInfo struct {
	size, flags, x, y, z, r, u, v, buttons, num, pov, res1, res2 uint32
}

func joyButtons(id int) uint32 {
	j := joyInfo{flags: 0x80}
	j.size = uint32(unsafe.Sizeof(j))
	if r, _, _ := joyGet.Call(uintptr(id), uintptr(unsafe.Pointer(&j))); r != 0 {
		return 0
	}
	return j.buttons
}
func keyDown(vk int) bool { r, _, _ := keyState.Call(uintptr(vk)); return r&0x8000 != 0 }

func pressed(b string) bool {
	var x, y int
	if n, _ := fmt.Sscanf(b, "key:%d", &x); n == 1 {
		return keyDown(x)
	}
	if n, _ := fmt.Sscanf(b, "joy:%d:%d", &x, &y); n == 2 {
		return joyButtons(x)&(1<<uint(y)) != 0
	}
	return false
}

func learnButton(d time.Duration) string {
	var base [16]uint32
	for i := range base {
		base[i] = joyButtons(i)
	}
	held := map[int]bool{} // whatever was used to click the button doesn't count
	for vk := 0x08; vk < 0xFF; vk++ {
		held[vk] = keyDown(vk)
	}
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		for i := range base {
			now := joyButtons(i)
			if n := now &^ base[i]; n != 0 {
				for b := 0; b < 32; b++ {
					if n&(1<<uint(b)) != 0 {
						return fmt.Sprintf("joy:%d:%d", i, b)
					}
				}
			}
			base[i] = now
		}
		for vk := 0x08; vk < 0xFF; vk++ { // skips mouse buttons
			if !keyDown(vk) {
				held[vk] = false
			} else if !held[vk] {
				return fmt.Sprintf("key:%d", vk)
			}
		}
	}
	return ""
}

// ---- microphone: Windows' built-in offline recogniser, only started when switched on ----

var (
	micMu  sync.Mutex
	micCmd *exec.Cmd
)

func startMic(words []string, out chan string) {
	stopMic()
	q := make([]string, 0, len(words)*2)
	for _, w := range words {
		w = strings.ReplaceAll(w, "'", "''")
		q = append(q, "'"+w+"'", "'engineer "+w+"'")
	}
	script := `$ErrorActionPreference='Stop'
try {
Add-Type -AssemblyName System.Speech
$r = New-Object System.Speech.Recognition.SpeechRecognitionEngine
$c = New-Object System.Speech.Recognition.Choices
$c.Add([string[]]@(` + strings.Join(q, ",") + `))
$g = New-Object System.Speech.Recognition.GrammarBuilder
$g.Culture = $r.RecognizerInfo.Culture
$g.Append($c)
$r.LoadGrammar((New-Object System.Speech.Recognition.Grammar $g))
$r.SetInputToDefaultAudioDevice()
[Console]::WriteLine('!listening')
while (Get-Process -Id ` + fmt.Sprint(os.Getpid()) + ` -ErrorAction SilentlyContinue) {
  $x = $r.Recognize([TimeSpan]::FromSeconds(5))
  if ($x) { [Console]::WriteLine([string][int]($x.Confidence*100) + '|' + $x.Text) }
}
} catch { [Console]::WriteLine('!' + $_.Exception.Message.Split([char]10)[0].Trim()) }`
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	pipe, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		log.Print("mic: ", err)
		go func() { out <- "!couldn't start Windows speech recognition" }()
		return
	}
	micMu.Lock()
	micCmd = cmd
	micMu.Unlock()
	go func() {
		sc := bufio.NewScanner(pipe)
		for sc.Scan() {
			if t := strings.TrimSpace(sc.Text()); t != "" {
				out <- t
			}
		}
		cmd.Wait()
	}()
}
func stopMic() {
	micMu.Lock()
	defer micMu.Unlock()
	if micCmd != nil && micCmd.Process != nil {
		micCmd.Process.Kill()
	}
	micCmd = nil
}
