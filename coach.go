package main

import (
	"fmt"
	"math"
)

// Trace is one lap sampled by distance. Slots are about 5 m apart.
type Trace struct {
	Time  float64   `json:"time"`
	T     []float32 `json:"t"`
	V     []float32 `json:"v"`
	B     []float32 `json:"b"`
	G     []float32 `json:"g"`
	valid bool
}
type Corner struct {
	Num          int     `json:"num"`
	Start        int     `json:"start"`
	Apex         int     `json:"apex"`
	End          int     `json:"end"`
	Loss         float64 `json:"loss"`
	RefV         float64 `json:"refV"`
	V            float64 `json:"v"`
	BrakeEarly   float64 `json:"brakeEarly"`   // metres, positive = braked earlier than the reference
	ThrottleLate float64 `json:"throttleLate"` // metres
	Why          string  `json:"why"`
}

type Coach struct {
	n          int
	step       float64
	cur        *Trace
	startT     float64
	prevP      float64
	prevT      float64
	prevF      Frame
	pend       *Trace // finished lap waiting for the sim to confirm its time
	Last, Ref  *Trace
	Prev       *Trace // the best lap before the current one
	Corners    []Corner
	bestSeg    []float64
	Ideal      float64
	refIsSaved bool
}

func newCoach(trackLen float64) *Coach {
	if trackLen < 300 {
		trackLen = 4000
	}
	n := int(math.Max(150, math.Min(5000, trackLen/5)))
	return &Coach{n: n, step: trackLen / float64(n), prevP: -1}
}

func (c *Coach) blank() *Trace {
	return &Trace{T: make([]float32, c.n+1), V: make([]float32, c.n+1), B: make([]float32, c.n+1), G: make([]float32, c.n+1), valid: true}
}

// tick records the lap. It returns true when a full clean lap has just been completed.
func (c *Coach) tick(f *Frame, now float64) bool {
	done := false
	p := f.Pct
	if c.prevP >= 0 && f.Driving {
		d := p - c.prevP
		switch {
		case d < -0.5 && c.prevP > 0.9 && p < 0.1: // start/finish line
			frac := (1 - c.prevP) / (1 - c.prevP + p + 1e-9)
			cross := c.prevT + (now-c.prevT)*frac
			if c.cur != nil {
				c.fill(f, now, 1+p)
				c.cur.Time = cross - c.startT
				if c.cur.valid && c.cur.Time > 15 {
					c.Last, done = c.cur, true
				}
			}
			c.cur, c.startT = c.blank(), cross
			c.prevP, c.prevT = 0, cross
			c.fill(f, now, p)
		case d < -0.002 && d > -0.5 || d > 0.05 || now-c.prevT > 1: // rewind, reset or tow
			c.cur = nil
		case c.cur != nil:
			c.fill(f, now, p)
		}
	}
	if c.cur != nil && (f.InPit || !f.LapValid) {
		c.cur.valid = false
	}
	if !f.Driving {
		c.cur, p = nil, -1
	}
	c.prevP, c.prevT, c.prevF = p, now, *f
	return done
}

func (c *Coach) fill(f *Frame, now, p float64) {
	if p <= c.prevP {
		return
	}
	for i := int(math.Ceil(c.prevP * float64(c.n))); i <= int(p*float64(c.n)) && i <= c.n; i++ {
		k := (float64(i)/float64(c.n) - c.prevP) / (p - c.prevP)
		mix := func(a, b float64) float32 { return float32(a + (b-a)*k) }
		c.cur.T[i] = float32(c.prevT + (now-c.prevT)*k - c.startT)
		c.cur.V[i], c.cur.B[i], c.cur.G[i] = mix(c.prevF.Speed, f.Speed), mix(c.prevF.Brake, f.Brake), mix(c.prevF.Throttle, f.Throttle)
	}
}

func (c *Coach) setRef(t *Trace) { c.Ref = t; c.findCorners() }

// findCorners picks the slow points of the reference lap and splits the lap at the fast points between them.
func (c *Coach) findCorners() {
	c.Corners, c.bestSeg = nil, nil
	v := c.Ref.V
	const drop = 4.5 // m/s of speed change needed to count as a corner
	var mins, maxs []int
	hi, lo, dir := 0, 0, 1 // look for a fast point first, so accelerating over the line is never a corner
	for i := range v {
		if v[i] > v[hi] {
			hi = i
		}
		if v[i] < v[lo] {
			lo = i
		}
		if dir < 0 && v[i] > v[lo]+drop {
			if lo > 0 && v[hi]-v[lo] > drop {
				mins, maxs = append(mins, lo), append(maxs, hi)
			}
			hi, dir = i, 1
		} else if dir > 0 && v[i] < v[hi]-drop {
			lo, dir = i, -1
		}
	}
	for i, m := range mins {
		s, e := maxs[i], c.n
		if i == 0 {
			s = 0
		}
		if i+1 < len(mins) {
			e = maxs[i+1]
		}
		c.Corners = append(c.Corners, Corner{Num: i + 1, Start: s, Apex: m, End: e, RefV: float64(v[m]) * 3.6})
	}
	c.bestSeg = make([]float64, len(c.Corners))
	for i, k := range c.Corners {
		c.bestSeg[i] = float64(c.Ref.T[k.End] - c.Ref.T[k.Start])
	}
	c.sumIdeal()
}
func (c *Coach) sumIdeal() {
	c.Ideal = 0
	for _, b := range c.bestSeg {
		c.Ideal += b
	}
}

func (c *Coach) marks(t *Trace, k Corner) (brake, vmin, thr float64) {
	brake, vmin, thr = -1, 1e9, -1
	apex := k.Start
	for i := k.Start; i <= k.End; i++ {
		if float64(t.V[i]) < vmin {
			vmin, apex = float64(t.V[i]), i
		}
	}
	for i := k.Start; i <= apex; i++ {
		if t.B[i] > 0.12 {
			brake = float64(i)
			break
		}
	}
	for i := apex; i <= k.End; i++ {
		if t.G[i] > 0.6 {
			thr = float64(i)
			break
		}
	}
	return brake * c.step, vmin * 3.6, thr * c.step
}

// analyse compares the last lap with the reference, corner by corner.
func (c *Coach) analyse() {
	if c.Ref == nil || c.Last == nil {
		return
	}
	for i := range c.Corners {
		k := &c.Corners[i]
		seg := float64(c.Last.T[k.End] - c.Last.T[k.Start])
		k.Loss = seg - float64(c.Ref.T[k.End]-c.Ref.T[k.Start])
		if seg > 0.2 && seg < c.bestSeg[i] {
			c.bestSeg[i] = seg
		}
		rb, rv, rt := c.marks(c.Ref, *k)
		lb, lv, lt := c.marks(c.Last, *k)
		k.V, k.RefV, k.BrakeEarly, k.ThrottleLate = lv, rv, 0, 0
		if rb > 0 && lb > 0 {
			k.BrakeEarly = rb - lb
		}
		if rt > 0 && lt > 0 {
			k.ThrottleLate = lt - rt
		}
		dv := rv - lv
		switch {
		case k.Loss < 0.03:
			k.Why = ""
		case k.BrakeEarly < -5 && (dv > 3 || k.ThrottleLate > 8):
			k.Why = fmt.Sprintf("You braked %.0f metres late and it cost you the exit", -k.BrakeEarly)
		case k.BrakeEarly > 6:
			k.Why = fmt.Sprintf("You braked %.0f metres early", k.BrakeEarly)
		case dv > 3:
			k.Why = fmt.Sprintf("You were %.0f kph down at the apex", dv)
		case k.ThrottleLate > 8:
			k.Why = fmt.Sprintf("You were %.0f metres late on the power", k.ThrottleLate)
		default:
			k.Why = "It's a little everywhere, nothing big"
		}
	}
	c.sumIdeal()
}

func (c *Coach) worst() *Corner {
	var w *Corner
	for i := range c.Corners {
		if w == nil || c.Corners[i].Loss > w.Loss {
			w = &c.Corners[i]
		}
	}
	if w == nil || w.Loss < 0.07 {
		return nil
	}
	return w
}
func (c *Coach) tip() string {
	if c.Ref == nil {
		return "I need one clean lap before I can compare corners."
	}
	if c.Last == nil {
		return "I need a clean lap from you to compare with your best."
	}
	if c.Last == c.Ref {
		t := "That was your best lap."
		if c.Ideal > 15 && c.Ideal < c.Ref.Time-0.05 {
			t += " Your best corners together would make a " + lapStr(c.Ideal) + "."
		}
		return t
	}
	w := c.worst()
	if w == nil {
		return "No single corner is hurting you. That lap was close to your best everywhere."
	}
	return fmt.Sprintf("Biggest loss is corner %d, %s. %s.", w.Num, secs(w.Loss), w.Why)
}

// brakeSoon reports whether a reference braking point will be reached within lead seconds.
func (c *Coach) brakeSoon(p, speed, lead float64) int {
	if c.Ref == nil || speed < 20 {
		return -1
	}
	at := int(p*float64(c.n) + speed*lead/c.step)
	if at < 1 || at > c.n {
		return -1
	}
	if c.Ref.B[at] > 0.15 && c.Ref.B[at-1] <= 0.15 {
		return at
	}
	return -1
}
