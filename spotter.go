package main

import "math"

type side struct {
	n, raw int     // confirmed count, and what the last frame showed
	since  float64 // when raw last changed
	metres float64
}

type Spotter struct {
	l, r      side
	saidStill float64
	stills    int
	active    bool
}

const (
	overlapIn, overlapOut = 4.7, 5.4 // metres nose to tail: about one car length
	latMin, latMax        = 1.1, 6.0
)

func (s *Spotter) tick(f *Frame, now float64, say func(id string)) {
	on := f.Driving && !f.InPit && f.Speed > 11
	if !on {
		if s.active {
			*s = Spotter{}
		}
		return
	}
	s.active = true
	l, rr := f.Left, f.Right
	if !f.HasSides {
		l, rr = 0, 0
		for _, c := range f.Cars {
			if c.Player || !c.HasXY || c.InPit {
				continue
			}
			ax, lim := math.Abs(c.X), overlapIn
			if (c.X < 0 && s.l.n > 0) || (c.X > 0 && s.r.n > 0) {
				lim = overlapOut
			}
			if ax < latMin || ax > latMax || math.Abs(c.Z) > lim {
				continue
			}
			if c.Speed >= 0 && math.Abs(c.Speed-f.Speed) > 25 { // gone before the call would finish
				continue
			}
			if c.X < 0 {
				l++
			} else {
				rr++
			}
		}
	}
	pl, pr := s.l.n, s.r.n
	settle := func(x *side, raw int) {
		if raw != x.raw {
			x.raw, x.since = raw, now
		}
		wait := 0.06
		if raw < x.n {
			wait = 0.3 // be slower to say clear than to say car
		}
		if x.raw != x.n && now-x.since >= wait {
			x.n = x.raw
		}
	}
	settle(&s.l, l)
	settle(&s.r, rr)
	nl, nr := s.l.n, s.r.n
	call := func(id string) {
		say(id)
		s.saidStill = now
		s.stills++
	}
	if nl == pl && nr == pr {
		if (nl > 0 || nr > 0) && now-s.saidStill > 3.5+2.5*float64(min(s.stills, 4)) {
			switch {
			case nl > 0 && nr > 0:
				call("stillWide")
			case nl > 0:
				call("stillL")
			default:
				call("stillR")
			}
		}
		return
	}
	s.stills = -1
	switch {
	case nl > 0 && nr > 0 && (pl == 0 || pr == 0):
		call("wide")
	case nl == 0 && nr == 0:
		if pl > 0 && pr > 0 {
			call("clear")
		} else if pl > 0 {
			call("clearL")
		} else {
			call("clearR")
		}
	case pl > 0 && pr > 0 && nr == 0:
		call("clearRL")
	case pl > 0 && pr > 0 && nl == 0:
		call("clearLR")
	case nl > 1 && nl > pl:
		call("left2")
	case nr > 1 && nr > pr:
		call("right2")
	case nl > 0 && pl == 0:
		call("left")
	case nr > 0 && pr == 0:
		call("right")
	}
}
