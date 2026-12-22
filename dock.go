package main

type rect struct{ L, T, R, B int32 }

func (r rect) w() int { return int(r.R - r.L) }
func (r rect) h() int { return int(r.B - r.T) }

const dockGap = 8 // a small gap, at normal size

// place works out where the strip goes: same width as Rig Trace, just underneath it, always on screen.
func place(rig, screen rect, above bool) (r rect, scale float64) {
	// Rig Trace is 480 x 190 by default. Its wide shape is shorter, so go by whichever side is smaller.
	scale = max(0.75, min(3, min(float64(rig.w())/480, float64(rig.h())/150)))
	h := int32(stripH*scale + 0.5)
	gap := int32(dockGap*scale + 0.5)
	r = rect{rig.L, rig.B + gap, rig.R, rig.B + gap + h}
	up := rect{rig.L, rig.T - gap - h, rig.R, rig.T - gap}
	if (above && up.T >= screen.T) || r.B > screen.B {
		r = up
	}
	if r.T < screen.T { // no room on either side: lie over the bottom edge
		r.T, r.B = rig.B-h, rig.B
	}
	return r, scale
}

// onScreen nudges a window back so all of it is on the given screen, for when a monitor has been unplugged.
func onScreen(r, screen rect) rect {
	fit := func(a, b, lo, hi int32) (int32, int32) {
		size := b - a
		a = max(lo, min(a, hi-size))
		return a, a + size
	}
	r.L, r.R = fit(r.L, r.R, screen.L, screen.R)
	r.T, r.B = fit(r.T, r.B, screen.T, screen.B)
	return r
}
