package main

import (
	"fmt"
	"testing"
)

type fakeSpeaker struct{ now, until float64 }

func (s *fakeSpeaker) Start(t, _ string, _, _ int) { s.until = s.now + 0.35 + float64(len(t))*0.055 }
func (s *fakeSpeaker) Stop()                       { s.until = 0 }
func (s *fakeSpeaker) Busy() bool                  { return s.now < s.until }

// TestDemoRace drives the whole demo race on a fake clock and prints the radio.
func TestDemoRace(t *testing.T) {
	sp := &fakeSpeaker{}
	cfg := defaults()
	r := &Radio{sp: sp, cfg: func() Config { return cfg }}
	e := newEngineer(r, r.cfg, &Store{})
	d := newDemo()
	asks := map[int]string{170: "how's my fuel", 200: "gap", 230: "where am I losing time", 260: "should I pit", 280: "tyres", 300: "best lap", 320: "how long left", 340: "what position", 360: "blah"}
	seen, count := 0, map[string]int{}
	for i := 0; i < 50*860; i++ {
		f := d.step(0.02)
		sp.now = d.t
		e.tick(f, d.t)
		if i%50 == 0 {
			if q := asks[i/50]; q != "" {
				e.ask(q, d.t)
			}
			strip(e, r, "", d.t, 480, 1, true)
			if e.coach.Ref != nil && len(e.coach.Corners) != 7 {
				t.Fatalf("lap %d: %d corners, want 7", f.Lap, len(e.coach.Corners))
			}
		}
		for ; seen < r.seq; seen++ {
			m := r.log[len(r.log)-(r.seq-seen)]
			count[m.Text]++
			fmt.Printf("%6.1f L%-2d %-8s %s\n", d.t, f.Lap, m.Who, m.Text)
		}
	}
	for _, w := range []string{"Car left", "Car right", "Last lap. Bring it home."} {
		if count[w] == 0 {
			t.Errorf("never heard %q", w)
		}
	}
	if e.coach.Ref == nil || len(e.coach.Corners) != 7 {
		t.Errorf("corners = %d, want 7", len(e.coach.Corners))
	}
	fmt.Println("best", e.coach.Ref.Time, "ideal", e.coach.Ideal, "sim best", e.pf.BestLap)
}
