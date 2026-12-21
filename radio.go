package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
)

const (
	pSpotter = iota // interrupts everything
	pUrgent         // flags, damage, box calls, and answers to questions
	pNormal
	pChatter
)

type Msg struct {
	Text    string  `json:"text"`
	Who     string  `json:"who"` // spotter, engineer, you
	At      float64 `json:"at"`
	Key     string  `json:"-"`
	Prio    int     `json:"-"`
	Expires float64 `json:"-"`
	Soft    bool    `json:"-"` // spotter reminder: waits its turn instead of interrupting
	again   bool
}

type Speaker interface {
	Start(text, voice string, rate, volume int)
	Stop()
	Busy() bool
}

// Radio decides what gets said, in what order, and what is no longer worth saying.
type Radio struct {
	mu     sync.Mutex
	q      []Msg
	cur    *Msg
	log    []Msg
	seq    int
	last   string
	sp     Speaker
	cfg    func() Config
	freeAt float64
}

func (r *Radio) say(now float64, prio int, key string, ttl float64, format string, a ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := Msg{Text: fmt.Sprintf(format, a...), Who: "engineer", Key: key, Prio: prio, Expires: now + ttl}
	if prio == pSpotter {
		m.Who = "spotter"
	}
	m.Soft = prio == pSpotter && strings.HasPrefix(m.Text, "Still")
	keep := r.q[:0]
	for _, x := range r.q { // newer news replaces older news on the same subject
		if key == "" || x.Key != key {
			keep = append(keep, x)
		}
	}
	r.q = append(keep, m)
}

func (r *Radio) note(now float64, who, text string) {
	r.mu.Lock()
	r.push(Msg{Text: text, Who: who, At: now})
	r.mu.Unlock()
}
func (r *Radio) push(m Msg) {
	r.log = append(r.log, m)
	r.seq++
	if len(r.log) > 60 {
		r.log = r.log[len(r.log)-60:]
	}
}

// tick is called every frame. hold is true when the driver is busy: only urgent calls go out then.
func (r *Radio) tick(now float64, hold bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cfg := r.cfg()
	keep := r.q[:0]
	for _, m := range r.q {
		if m.Expires >= now {
			keep = append(keep, m)
		}
	}
	r.q = keep
	busy := r.sp.Busy()
	if !busy && r.cur != nil {
		r.cur, r.freeAt = nil, now+0.25
	}
	best := -1
	for i, m := range r.q {
		if hold && m.Prio >= pNormal {
			continue
		}
		if best < 0 || m.Prio < r.q[best].Prio {
			best = i
		}
	}
	if best < 0 {
		return
	}
	m := r.q[best]
	if busy {
		if m.Prio != pSpotter || m.Soft || r.cur == nil {
			return
		}
		if r.cur.Prio == pUrgent && !r.cur.again && r.cur.Expires > now+1 { // say it again, once, after the spotter
			c := *r.cur
			c.again = true
			r.q = append(r.q, c)
		}
		r.sp.Stop()
	} else if m.Prio != pSpotter && now < r.freeAt {
		return
	}
	r.q = append(r.q[:best], r.q[best+1:]...)
	m.At = now
	r.cur = &m
	r.push(m)
	if m.Who == "engineer" {
		r.last = m.Text
	}
	voice, rate := cfg.EngineerVoice, cfg.Rate
	if m.Who == "spotter" {
		voice, rate = cfg.SpotterVoice, cfg.Rate+2
	}
	r.sp.Start(spoken(m.Text), voice, rate, cfg.Volume)
}

var (
	reLap = regexp.MustCompile(`(\d+):(\d\d)\.(\d)`)
	rePos = regexp.MustCompile(`\bP(\d+)`)
	reDec = regexp.MustCompile(`(\d+)\.(\d+)`)
)

// spoken turns display text into something a voice reads naturally.
func spoken(s string) string {
	s = reLap.ReplaceAllStringFunc(s, func(x string) string {
		m := reLap.FindStringSubmatch(x)
		sec := m[2]
		if sec == "00" {
			sec = "dead"
		} else if sec[0] == '0' {
			sec = "oh " + sec[1:]
		}
		return m[1] + " " + sec + " point " + m[3]
	})
	s = rePos.ReplaceAllString(s, "P $1")
	return reDec.ReplaceAllString(s, "$1 point $2")
}

func lapStr(t float64) string {
	if t <= 0 {
		return "no time"
	}
	n := int(math.Round(t * 10))
	return fmt.Sprintf("%d:%02d.%d", n/600, n/10%60, n%10)
}

// secs says a gap the way a person would.
func secs(t float64) string {
	t = math.Abs(t)
	n := int(math.Round(t * 10))
	switch {
	case n == 0:
		return "under a tenth"
	case n == 1:
		return "a tenth"
	case n < 10:
		return numWord(n) + " tenths"
	}
	return fmt.Sprintf("%.1f seconds", t)
}
func numWord(n int) string {
	w := strings.Fields("zero one two three four five six seven eight nine ten")
	if n >= 0 && n < len(w) {
		return w[n]
	}
	return fmt.Sprint(n)
}
func plural(n int, s string) string {
	if n == 1 {
		return "1 " + s
	}
	return fmt.Sprintf("%d %ss", n, s)
}
