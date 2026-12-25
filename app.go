package main

import (
	"fmt"
	"log"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

type source interface {
	name() string
	mapping() string
	extra() []string
	sizeHint() int
	parse(main []byte, extra [][]byte, now float64) *Frame
}

// memory is one shared memory block, always opened read-only.
type memory interface {
	read() []byte
	close()
}

type App struct {
	mu        sync.Mutex
	conf      Config
	store     *Store
	radio     *Radio
	eng       *Engineer
	demo      *demo
	live      bool
	hint      string
	hintUntil float64
	talkAt    float64
	quit      chan struct{}
	once      sync.Once
	start     time.Time
	open      func(string, int) memory
}

func (a *App) now() float64   { return time.Since(a.start).Seconds() }
func (a *App) config() Config { return a.conf } // callers hold a.mu
func (a *App) stop()          { a.once.Do(func() { close(a.quit) }) }
func (a *App) say(t string, secs float64) {
	a.hint, a.hintUntil = t, a.now()+secs
}

// change edits the settings and saves them.
func (a *App) change(f func(*Config)) {
	a.mu.Lock()
	f(&a.conf)
	a.conf.tidy()
	c := a.conf
	a.mu.Unlock()
	a.store.write("settings.json", c)
}

func (a *App) toggleDemo() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.demo == nil {
		a.demo = newDemo()
	} else {
		a.demo = nil
	}
	b := a.eng.beep
	a.eng = newEngineer(a.radio, a.config, a.store)
	a.eng.beep = b
}

// link follows one sim and only counts it as live while its data keeps changing.
type link struct {
	src                   source
	maps                  []memory
	stamp, changed, retry float64
	frame                 *Frame
}

func (l *link) close() {
	for _, m := range l.maps {
		m.close()
	}
	l.maps, l.frame = nil, nil
}
func (l *link) poll(now float64, open func(string, int) memory) {
	if l.maps == nil {
		if now < l.retry {
			return
		}
		l.retry = now + 2
		for _, n := range append([]string{l.src.mapping()}, l.src.extra()...) {
			m := open(n, l.src.sizeHint())
			if m == nil {
				l.close()
				return
			}
			l.maps = append(l.maps, m)
		}
		l.changed, l.stamp = now, -1
	}
	var ex [][]byte
	for _, m := range l.maps[1:] {
		ex = append(ex, m.read())
	}
	if f := l.src.parse(l.maps[0].read(), ex, now); f != nil && f.Stamp != l.stamp {
		l.stamp, l.changed, l.frame = f.Stamp, now, f
	}
	if now-l.changed > 1.5 {
		l.frame = nil // paused, in a menu, or closed
	}
	if now-l.changed > 10 { // let go, so a closed game can clean up
		l.close()
		l.retry = now + 2
	}
}

func (a *App) loop() {
	links := []*link{{src: &iracing{}}, {src: &lmu{}}, {src: &evo{}}}
	var cur *link
	last := a.now()
	for {
		wait := 250 * time.Millisecond // nothing running: barely wake up
		if a.live {
			wait = 20 * time.Millisecond
		}
		select {
		case <-a.quit:
			return
		case <-time.After(wait):
		}
		now := a.now()
		a.guard(func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.demo != nil {
				a.live = true
				a.eng.tick(a.demo.step(min(0.05, now-last)), now)
				return
			}
			if cur != nil {
				cur.poll(now, a.open)
				if cur.frame == nil {
					cur = nil
				}
			}
			if cur == nil {
				for _, l := range links {
					if l.poll(now, a.open); l.frame != nil {
						cur = l
						break
					}
				}
			}
			if a.live = cur != nil; a.live {
				f := *cur.frame
				f.Cars = append([]Car(nil), f.Cars...)
				a.eng.tick(&f, now)
			} else {
				a.radio.tick(now, 99, 99)
			}
		})
		last = now
	}
}

// guard keeps one bad reading from taking the app down.
func (a *App) guard(f func()) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("recovered: %v\n%s", r, debug.Stack())
			time.Sleep(200 * time.Millisecond)
		}
	}()
	f()
}

// phrases the microphone listens for
var phrases = []string{"how's my fuel", "fuel", "what's the gap", "gap ahead", "gap behind", "who's behind", "what position am I in", "position",
	"last lap time", "what's my best lap", "how are my tyres", "tyres", "any damage", "damage report", "how long left", "laps remaining",
	"should I pit", "pit strategy", "should I undercut", "do I need to save fuel", "where am I losing time", "how's the weather", "track temperature", "radio check", "say again", "repeat that",
	"keep quiet", "be quiet", "keep me informed", "talk to me"}

// input handles push to talk and what the microphone hears.
func (a *App) input(pressed func(string) bool, start func([]string, chan string), stop func()) {
	heard := make(chan string, 8)
	running := false
	for {
		wait := 400 * time.Millisecond
		if running {
			wait = 30 * time.Millisecond
		}
		select {
		case <-a.quit:
			return
		case line := <-heard:
			a.mu.Lock()
			now := a.now()
			if st, ok := strings.CutPrefix(line, "!"); ok {
				if st == "listening" {
					a.say("Microphone is on", 4)
				} else {
					running, a.conf.Mic = false, false
					a.say("Microphone: "+st, 12)
					log.Print("mic: ", st)
				}
			} else if conf, text, ok := strings.Cut(line, "|"); ok {
				var c int
				fmt.Sscan(conf, &c)
				q, named := strings.CutPrefix(text, "engineer ")
				if c >= 60 && ((a.conf.Talk == "" && named) || (a.conf.Talk != "" && now-a.talkAt < 4)) {
					a.eng.ask(q, now)
				}
			}
			a.mu.Unlock()
		case <-time.After(wait):
			a.mu.Lock()
			talk, want := a.conf.Talk, a.conf.Mic
			a.mu.Unlock()
			if want && talk != "" && pressed(talk) {
				a.mu.Lock()
				a.talkAt = a.now()
				a.say("Listening...", 0.6)
				a.mu.Unlock()
			}
			if want != running {
				if running = want; want {
					start(phrases, heard)
				} else {
					stop()
				}
			}
		}
	}
}
