package main

import "testing"

// A car comes alongside every few seconds. Count what the spotter says in each situation.
func spotCalls(set func(*Frame, float64), always bool) int {
	sp := &fakeSpeaker{}
	cfg := defaults()
	cfg.SpotAlways, cfg.Engineer = always, false
	r := &Radio{sp: sp, cfg: func() Config { return cfg }}
	e := newEngineer(r, r.cfg, &Store{})
	n, seen := 0, 0
	for now := 0.02; now < 30; now += 0.02 {
		f := newFrame("t")
		f.SessionKey, f.Driving, f.Race, f.Green, f.Speed, f.TrackLen = "x", true, true, true, 50, 4000
		f.HasSides = true
		if int(now)%6 < 3 {
			f.Left = 1
		}
		set(f, now)
		sp.now = now
		e.tick(f, now)
		for ; seen < r.seq; seen++ {
			if r.log[len(r.log)-(r.seq-seen)].Who == "spotter" {
				n++
			}
		}
	}
	return n
}

func TestSpotterOnlyInRaces(t *testing.T) {
	for _, c := range []struct {
		n      string
		set    func(*Frame, float64)
		always bool
		talks  bool
	}{
		{"race", func(f *Frame, _ float64) {}, false, true},
		{"safety car", func(f *Frame, _ float64) { f.Green, f.FCY = false, true }, false, true},
		{"after the leader finishes", func(f *Frame, _ float64) { f.Green, f.Checkered = false, true }, false, true},
		{"qualifying", func(f *Frame, _ float64) { f.Race = false }, false, false},
		{"qualifying, switched on", func(f *Frame, _ float64) { f.Race = false }, true, true},
		{"formation lap", func(f *Frame, _ float64) { f.Formation, f.Green = true, false }, false, false},
		{"formation lap, switched on", func(f *Frame, _ float64) { f.Formation, f.Green = true, false }, true, false},
		{"pit lane", func(f *Frame, _ float64) { f.InPit = true }, true, false},
		{"pit limiter on", func(f *Frame, _ float64) { f.Limiter = true }, true, false},
	} {
		if n := spotCalls(c.set, c.always); (n > 0) != c.talks {
			t.Errorf("%s: %d calls", c.n, n)
		}
	}
}

func TestFormationLapDetected(t *testing.T) {
	for phase, want := range map[byte]bool{0: true, 3: true, 4: true, 5: false, 6: false, 8: false} {
		for _, ses := range []int{10, 5} {
			b := make(buf, lmuAll.size())
			in := lmuAll.at["info"]
			b.i32(in+lmuInfo.at["num"], 1)
			b.i32(in+lmuInfo.at["session"], ses)
			b[in+lmuInfo.at["phase"]] = phase
			b[lmuAll.at["active"]], b[lmuAll.at["active"]+2] = 1, 1
			f := (&lmu{}).parse(b, nil, 1)
			if f == nil || f.Formation != (want && ses == 10) {
				t.Errorf("phase %d session %d: %v", phase, ses, f)
			}
		}
	}
}
