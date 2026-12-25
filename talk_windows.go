package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// ---- playing sound ----

var (
	waveOpen    = winmm.NewProc("waveOutOpen")
	wavePrepare = winmm.NewProc("waveOutPrepareHeader")
	waveWrite   = winmm.NewProc("waveOutWrite")
	waveFree    = winmm.NewProc("waveOutUnprepareHeader")
	waveReset   = winmm.NewProc("waveOutReset")
	waveClose   = winmm.NewProc("waveOutClose")
)

type waveFormat struct {
	tag, channels   uint16
	rate, bytesRate uint32
	align, bits, cb uint16
}
type waveHeader struct {
	data         uintptr
	length, used uint32
	user         uintptr
	flags, loops uint32
	next, res    uintptr
}

type wave struct {
	h   uintptr
	hdr *waveHeader
	buf []int16 // kept here so it stays alive while Windows plays it
}

func (w *wave) play(s []int16, rate int) error {
	w.stop()
	if len(s) == 0 {
		return errors.New("nothing to play")
	}
	f := waveFormat{1, 1, uint32(rate), uint32(rate * 2), 2, 16, 0}
	if r, _, _ := waveOpen.Call(uintptr(unsafe.Pointer(&w.h)), 0xFFFFFFFF, uintptr(unsafe.Pointer(&f)), 0, 0, 0); r != 0 {
		w.h = 0
		return fmt.Errorf("no sound device (%d)", r)
	}
	w.buf = s
	w.hdr = &waveHeader{data: uintptr(unsafe.Pointer(&s[0])), length: uint32(len(s) * 2)}
	wavePrepare.Call(w.h, uintptr(unsafe.Pointer(w.hdr)), unsafe.Sizeof(*w.hdr))
	if r, _, _ := waveWrite.Call(w.h, uintptr(unsafe.Pointer(w.hdr)), unsafe.Sizeof(*w.hdr)); r != 0 {
		w.stop()
		return fmt.Errorf("couldn't play sound (%d)", r)
	}
	return nil
}
func (w *wave) busy() bool { return w.hdr != nil && atomic.LoadUint32(&w.hdr.flags)&1 == 0 }
func (w *wave) stop() {
	if w.h == 0 {
		return
	}
	waveReset.Call(w.h)
	if w.hdr != nil {
		waveFree.Call(w.h, uintptr(unsafe.Pointer(w.hdr)), unsafe.Sizeof(*w.hdr))
	}
	waveClose.Call(w.h)
	w.h, w.hdr, w.buf = 0, nil, nil
}

// ---- our voices, with Windows' own as the fallback ----

type job struct {
	m    Msg
	c    Config
	stop bool
}
type talker struct {
	a       *App
	win     *sapi
	c       chan job
	playing atomic.Bool
	mu      sync.Mutex
	packs   map[string]*pack
	getting atomic.Bool
}

func newTalker(a *App) *talker {
	t := &talker{a: a, win: newSapi(), c: make(chan job, 16), packs: map[string]*pack{}}
	go t.run()
	return t
}
func (t *talker) Start(m Msg, c Config) {
	t.playing.Store(true)
	select {
	case t.c <- job{m: m, c: c}:
	default:
		t.playing.Store(false)
	}
}
func (t *talker) Stop() {
	select {
	case t.c <- job{stop: true}:
	default:
	}
}
func (t *talker) Busy() bool { return t.playing.Load() || t.win.Busy() }

func (t *talker) run() {
	w := &wave{}
	for {
		var j job
		if w.busy() || t.playing.Load() {
			select {
			case j = <-t.c:
			case <-time.After(15 * time.Millisecond):
				if !w.busy() && len(t.c) == 0 {
					w.stop()
					t.playing.Store(false)
				}
				continue
			}
		} else {
			j = <-t.c
		}
		w.stop()
		if t.win.Busy() {
			t.win.Stop()
		}
		if j.stop {
			if len(t.c) == 0 {
				t.playing.Store(false)
			}
			continue
		}
		name := j.c.EngineerVoice
		if j.m.Who == "spotter" {
			name = j.c.SpotterVoice
		}
		if ourVoice(name) {
			t.mu.Lock()
			p := t.packs[name]
			t.mu.Unlock()
			if cs := p.resolve(j.m.Units); cs != nil {
				s, err := p.render(cs, j.c.Volume, j.c.RadioSound)
				if err == nil {
					err = w.play(s, p.Rate)
				}
				if err == nil {
					t.playing.Store(true)
					continue
				}
				log.Print("voice ", name, ": ", err)
			}
			name = "" // not downloaded yet
		}
		rate := j.c.Rate
		if j.m.Who == "spotter" {
			rate += 2
		}
		t.win.say(j.m.words(), name, rate, j.c.Volume)
		t.playing.Store(false)
	}
}

// fetchVoices opens the chosen voices, downloading any that are missing or out of date.
func (t *talker) fetchVoices() {
	if !t.getting.CompareAndSwap(false, true) {
		return
	}
	defer t.getting.Store(false)
	a := t.a
	dir := filepath.Join(a.store.dir, "voices")
	os.MkdirAll(dir, 0o755)
	a.mu.Lock()
	c := a.conf
	a.mu.Unlock()
	ver := voicesVersion()
	var sums map[string]string
	for _, name := range []string{c.EngineerVoice, c.SpotterVoice} {
		if !ourVoice(name) {
			continue
		}
		file := filepath.Join(dir, name+"-"+ver+".pbv")
		if t.use(name, file) == nil {
			continue
		}
		if old, _ := filepath.Glob(filepath.Join(dir, name+"-*.pbv")); len(old) > 0 {
			t.use(name, newest(old)) // last version's recording covers most lines meanwhile
		}
		if repo == "" {
			continue
		}
		tell := func(s string, d float64) { a.mu.Lock(); a.say(s, d); a.mu.Unlock() }
		tell("Downloading "+name+"'s voice...", 60)
		err := func() error {
			base := "https://github.com/" + repo + "/releases/download/voices-" + ver + "/"
			if sums == nil {
				tmp := filepath.Join(dir, "voices.json")
				defer os.Remove(tmp)
				if err := fetchFile(base+"voices.json", tmp); err != nil {
					return err
				}
				b, err := os.ReadFile(tmp)
				if err != nil {
					return err
				}
				if err := json.Unmarshal(b, &sums); err != nil {
					return err
				}
			}
			tmp := file + ".part"
			defer os.Remove(tmp)
			if err := fetchFile(base+name+".pbv", tmp); err != nil {
				return err
			}
			b, err := os.ReadFile(tmp)
			if err != nil {
				return err
			}
			if h := sha256.Sum256(b); hex.EncodeToString(h[:]) != sums[name] {
				return errors.New("the download was damaged")
			}
			if err := os.Rename(tmp, file); err != nil {
				return err
			}
			return t.use(name, file)
		}()
		if err != nil {
			log.Print("voice ", name, ": ", err)
			tell("Couldn't get "+name+"'s voice, using a Windows one for now", 8)
			continue
		}
		tell(name+" is ready", 4)
		if old, _ := filepath.Glob(filepath.Join(dir, name+"-*.pbv")); true {
			for _, f := range old {
				if f != file {
					os.Remove(f)
				}
			}
		}
	}
}

// newest picks the file changed last. The names are fingerprints, so their order means nothing.
func newest(files []string) (best string) {
	var at time.Time
	for _, f := range files {
		if i, err := os.Stat(f); err == nil && (best == "" || i.ModTime().After(at)) {
			best, at = f, i.ModTime()
		}
	}
	return best
}

func (t *talker) use(name, file string) error {
	p, err := openPack(file)
	if err != nil {
		return err
	}
	t.mu.Lock()
	t.packs[name] = p // an old one may still be playing, so it's left for the garbage collector to close
	t.mu.Unlock()
	return nil
}
