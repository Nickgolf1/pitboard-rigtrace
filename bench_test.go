package main

import "testing"

// One telemetry update: read LMU-sized memory, then run spotter, engineer, coach and radio.
func BenchmarkUpdate(b *testing.B) {
	sp := &fakeSpeaker{}
	cfg := defaults()
	r := &Radio{sp: sp, cfg: func() Config { return cfg }}
	e := newEngineer(r, r.cfg, &Store{})
	d := newDemo()
	src, dst := make([]byte, lmuAll.size()), make([]byte, lmuAll.size())
	for b.Loop() {
		copy(dst, src)
		f := d.step(0.02)
		sp.now = d.t
		e.tick(f, d.t)
	}
}
