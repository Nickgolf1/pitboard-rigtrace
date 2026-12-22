package main

import (
	"fmt"
	"slices"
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
	Text    string
	Units   []unit
	Who     string // spotter, engineer, you
	At      float64
	Key     string
	Prio    int
	Made    float64
	Expires float64
	Soft    bool // spotter reminder: waits its turn instead of interrupting
	again   bool
	frags   []frag
}

// length is roughly how long the message takes to say, in seconds.
func (m *Msg) length() float64 {
	n := 0
	for _, u := range m.Units {
		n += len(u.Full)
	}
	return 0.4 + float64(n)*0.056 + 0.15*float64(len(m.Units))
}

// words is the message as one string, for voices that read text.
func (m *Msg) words() string {
	var o []string
	for _, u := range m.Units {
		o = append(o, u.Full)
	}
	return strings.Join(o, " ")
}

type Speaker interface {
	Start(m Msg, c Config)
	Stop()
	Busy() bool
}

// Radio decides what gets said, in what order, when there's room for it, and what is no longer worth saying.
type Radio struct {
	mu     sync.Mutex
	q      []Msg
	cur    *Msg
	log    []Msg
	seq    int
	last   *Msg
	sp     Speaker
	cfg    func() Config
	freeAt float64
}

func (r *Radio) say(now float64, who string, prio int, key string, ttl float64, fs []frag) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := Msg{Text: show(fs), Units: units(fs), frags: fs, Who: who, Key: key, Prio: prio, Made: now, Expires: now + ttl}
	m.Soft = who == "spotter" && strings.HasPrefix(m.Text, "Still")
	keep := r.q[:0]
	for _, x := range r.q { // newer news replaces older news on the same subject
		if key == "" || x.Key != key {
			keep = append(keep, x)
		}
	}
	r.q = append(keep, m)
}

// drop forgets anything still waiting to be said on a subject.
func (r *Radio) drop(key string) {
	r.mu.Lock()
	r.q = slices.DeleteFunc(r.q, func(m Msg) bool { return m.Key == key })
	r.mu.Unlock()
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

// tick is called every frame. room is how many seconds of straight are left before the driver is busy,
// and most is the longest the track ever offers.
func (r *Radio) tick(now, room, most float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	keep := r.q[:0]
	for _, m := range r.q {
		if m.Expires >= now {
			keep = append(keep, m)
		}
	}
	r.q = keep
	busy := r.sp.Busy()
	if !busy && r.cur != nil {
		r.cur, r.freeAt = nil, now+0.4
	}
	best := -1
	for i := range r.q {
		m := &r.q[i]
		switch {
		case m.Prio == pSpotter:
		case m.Prio == pUrgent:
			if room <= 0 && now-m.Made < 1.5 { // let him get the braking done
				continue
			}
		// wait for a straight long enough to finish on, getting less fussy as the news gets older
		case room < min(m.length(), most*0.8)*max(0.35, 1-(now-m.Made)/20):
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
	if m.Who == "engineer" && m.Key != "answer" {
		r.last = &m
	}
	r.sp.Start(m, r.cfg())
}

func lapStr(t float64) string {
	if t <= 0 {
		return "-"
	}
	n := int(t*10 + 0.5)
	return fmt.Sprintf("%d:%02d.%d", n/600, n/10%60, n%10)
}
