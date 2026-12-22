package main

import (
	"strings"
	"testing"
)

// Practice laps where the sim's flag behaves in different ways. Only a real deletion may be mentioned.
func TestDeletedLaps(t *testing.T) {
	run := func(valid func(lap int, pct float64) bool) (del, wont int) {
		sp := &fakeSpeaker{}
		cfg := defaults()
		r := &Radio{sp: sp, cfg: func() Config { return cfg }}
		e := newEngineer(r, r.cfg, &Store{})
		d := newDemo()
		seen := 0
		for i := 0; i < 50*420; i++ {
			f := d.step(0.02)
			f.Race, f.LapsLeft, f.White = false, -1, false
			f.LapValid = valid(f.Lap, f.Pct)
			sp.now = d.t
			e.tick(f, d.t)
			for ; seen < r.seq; seen++ {
				switch m := r.log[len(r.log)-(r.seq-seen)]; m.Key {
				case "invalid":
					del++
				case "lap":
					if strings.Contains(m.Text, "won't count") || strings.Contains(m.Text, "been deleted") {
						wont++
					}
				}
			}
		}
		return
	}
	if d, w := run(func(int, float64) bool { return true }); d+w != 0 {
		t.Errorf("all laps counted, but it said deleted %d, won't count %d", d, w)
	}
	if d, w := run(func(l int, p float64) bool { return l > 0 }); d+w != 0 {
		t.Errorf("out lap: deleted %d, won't count %d", d, w)
	}
	if d, w := run(func(l int, p float64) bool { return p < 0.5 || p > 0.505 }); d+w != 0 {
		t.Errorf("flicker: deleted %d, won't count %d", d, w)
	}
	if d, w := run(func(l int, p float64) bool { return l != 3 || p < 0.4 }); d != 1 || w != 1 {
		t.Errorf("lap 4 really deleted: deleted %d, won't count %d, want 1 and 1", d, w)
	}
}

func TestLMUCountsLap(t *testing.T) {
	for _, c := range []struct {
		flag, count byte
		valid       bool
	}{{0, 2, true}, {1, 2, true}, {1, 1, false}, {1, 0, false}, {0, 1, true}} {
		b := make(buf, lmuAll.size())
		b.i32(lmuAll.at["info"]+lmuInfo.at["num"], 1)
		b[lmuAll.at["active"]], b[lmuAll.at["active"]+2] = 1, 1
		b[lmuAll.at["tel"]+lmuTel.at["lapInvalid"]] = c.flag
		b[lmuAll.at["veh"]+lmuVeh.at["countLap"]] = c.count
		if f := (&lmu{}).parse(b, nil, 1); f == nil || f.LapValid != c.valid {
			t.Errorf("flag %d, count %d: got %v", c.flag, c.count, f)
		}
	}
}
