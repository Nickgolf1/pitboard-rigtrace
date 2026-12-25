package main

import (
	"fmt"
	"strings"
)

// Colours taken from Rig Trace so the strip reads as part of it.
const (
	cPanel  = 0x101319
	cLine   = 0x202633
	cDim    = 0x7C8796
	cText   = 0xB5BFCF
	cBright = 0xF2F5F9
	cGreen  = 0x19D890
	cRed    = 0xFF4D5E
	cYellow = 0xFFD43B
	cBlue   = 0x4AA8FF
)

const (
	left = iota
	centre
	right
)

// op is one thing to draw. The whole strip is a short list of these, redrawn only when the list changes.
type op struct {
	X, Y, W, H int
	Color      uint32
	Text       string // empty means a filled rectangle
	Size       int
	Bold       bool
	Align      int
}

const stripH = 62 // at normal size

func lapStr3(t float64) string {
	if t <= 0 {
		return "-"
	}
	n := int(t*1000 + 0.5)
	return fmt.Sprintf("%d:%02d.%03d", n/60000, n/1000%60, n%1000)
}

func strip(e *Engineer, r *Radio, hint string, now float64, w int, k float64, live bool) []op {
	px := func(v float64) int { return int(v*k + 0.5) }
	h, top := px(stripH), px(38)
	o := []op{{0, 0, w, h, cPanel, "", 0, false, 0}, {0, top, w, 1, cLine, "", 0, false, 0}}
	f := &e.pf
	live = live && e.have
	if live {
		type cell struct {
			label, val string
			col        uint32
		}
		cs := []cell{{"POS", "-", cBright}, {"LAP", fmt.Sprint(f.Lap + 1), cBright}, {"AHEAD", "-", cBright}, {"BEHIND", "-", cBright}, {"FUEL", fmt.Sprintf("%.0f L", f.Fuel), cBright}}
		p := f.ClassPos
		if p < 1 {
			p = f.Pos
		}
		if p > 0 {
			cs[0].val = fmt.Sprintf("P%d", p)
		}
		if f.LapsLeft >= 0 && f.LapsLeft+f.Lap > 0 {
			t := f.LapsLeft + f.Lap
			cs[1].val = fmt.Sprintf("%d/%d", min(f.Lap+1, t), t)
		}
		if e.gapA > 0 {
			cs[2].val = fmt.Sprintf("+%.1f", e.gapA)
			if e.trendA < -0.15 {
				cs[2].col = cGreen
			}
		}
		if e.gapB > 0 {
			cs[3].val = fmt.Sprintf("-%.1f", e.gapB)
			if e.trendB < -0.15 || e.gapB < 1 {
				cs[3].col = cYellow
			}
		}
		if s := e.fuel(f); s.Known {
			cs[4].val = fmt.Sprintf("%.1f laps", s.Laps)
			if s.Energy {
				cs[4].label = "ENERGY"
			}
			if s.Laps < 2 {
				cs[4].col = cRed
			} else if f.Race && s.Need >= 0 && s.Short > 0 {
				cs[4].col = cYellow
			}
		}
		in := px(18)
		cw := (w - 2*in) / len(cs)
		for i, c := range cs {
			x := in + i*cw
			o = append(o, op{x, px(4), cw, px(12), cDim, c.label, px(10), false, centre}, op{x, px(15), cw, px(21), c.col, c.val, px(17), true, centre})
		}
		if c := flagColor(f, e.aw.yel); c != 0 {
			o = append(o, op{0, 0, w, px(3), c, "", 0, false, 0})
		}
	}
	// bottom line: what was just said, otherwise lap times and the corner costing the most
	txt, dotCol, col := "Waiting for iRacing, LMU or AC EVO", uint32(cLine), uint32(cDim)
	r.mu.Lock()
	var m *Msg
	for i := len(r.log) - 1; i >= 0 && m == nil; i-- {
		if r.log[i].Who != "you" {
			x := r.log[i]
			m = &x
		}
	}
	talking := r.cur != nil
	r.mu.Unlock()
	switch {
	case hint != "":
		txt, dotCol, col = hint, cBlue, cBright
	case m != nil && (talking || now-m.At < 6):
		txt, dotCol, col = m.Text, cGreen, cBright
		if m.Who == "spotter" {
			dotCol = cRed
		}
	case live:
		txt = "Last " + lapStr3(f.LastLap) + "    Best " + lapStr3(f.BestLap)
		if c := e.coach; c != nil && c.Last != nil && c.Last != c.Ref {
			if b := c.worst(); b != nil {
				txt += fmt.Sprintf("    Corner %d +%.2f", b.Num, b.Loss)
			}
		}
		if strings.HasPrefix(txt, "Last -    Best -") {
			txt = "Lap times appear after your first lap"
		}
	}
	if !live { // nothing to show yet: just the message, centred
		return []op{{0, 0, w, h, cPanel, "", 0, false, 0}, {px(20), 0, w - px(40), h, col, txt, px(13), false, centre}}
	}
	size := 13.0
	if len(txt) > 64 {
		size = 11
	}
	bh := h - top
	o = append(o, op{px(20), top + (bh-px(6))/2, px(6), px(6), dotCol, "", 0, false, 0}, op{px(33), top, w - px(53), bh, col, txt, px(size), false, left})
	if e.sp.l.n > 0 {
		o = append(o, op{0, 0, px(13), h, cRed, "", 0, false, 0})
	}
	if e.sp.r.n > 0 {
		o = append(o, op{w - px(13), 0, px(13), h, cRed, "", 0, false, 0})
	}
	return o
}

func flagColor(f *Frame, yellow bool) uint32 { // yellow is only for trouble that matters to us
	switch {
	case f.Red:
		return cRed
	case yellow, f.FCY:
		return cYellow
	case f.Blue:
		return cBlue
	case f.Checkered, f.White, f.Black, f.Repair:
		return cBright
	}
	return 0
}
