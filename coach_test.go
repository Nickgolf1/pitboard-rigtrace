package main

import (
	"math"
	"strings"
	"testing"
)

// Two laps of a one-corner track; the second brakes 20 m early.
func TestCoachFindsEarlyBraking(t *testing.T) {
	c := newCoach(2000)
	now := 0.0
	run := func(brakeAt float64) {
		v := 50.0
		for d := 0.0; d < 2000; {
			f := newFrame("t")
			f.Driving, f.Pct = true, d/2000
			switch {
			case d > brakeAt && d < 1010 && v > 25:
				f.Brake, v = 0.9, math.Max(25, v-15*0.02)
			case d < 1010 && d > brakeAt:
			default:
				f.Throttle, v = 1, math.Min(70, v+8*0.02)
			}
			f.Speed = v
			if c.tick(f, now) {
				if c.Ref == nil {
					c.setRef(c.Last)
				} else {
					c.analyse()
				}
			}
			d += v * 0.02
			now += 0.02
		}
	}
	for _, b := range []float64{860, 860, 840, 860} {
		run(b)
	}
	if len(c.Corners) != 1 {
		t.Fatalf("%d corners", len(c.Corners))
	}
	k := c.Corners[0]
	t.Logf("%+v tip %q", k, c.tip())
	if k.Loss < 0.07 || math.Abs(k.BrakeEarly-20) > 6 || !strings.Contains(c.tip(), "early") {
		t.Errorf("wrong diagnosis")
	}
}
