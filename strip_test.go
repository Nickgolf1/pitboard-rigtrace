package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestPlace(t *testing.T) {
	scr := rect{0, 0, 2560, 1440}
	for _, c := range []struct {
		n     string
		rig   rect
		above bool
		top   int32
		k     float64
	}{
		{"below", rect{1000, 900, 1480, 1090}, false, 1098, 1},
		{"above", rect{1000, 900, 1480, 1090}, true, 830, 1},
		{"no room below", rect{1000, 1250, 1480, 1440}, false, 1180, 1},
		{"no room above", rect{1000, 0, 1480, 190}, true, 198, 1},
		{"wide", rect{0, 600, 640, 750}, false, 758, 1},
		{"large", rect{0, 600, 720, 885}, false, 897, 1.5},
	} {
		r, k := place(c.rig, scr, c.above)
		if r.T != c.top || k != c.k || r.L != c.rig.L || r.R != c.rig.R {
			t.Errorf("%s: %+v scale %v", c.n, r, k)
		}
	}
}

// Everything must stay inside the strip at every size Rig Trace offers. Also writes frames for a preview.
func TestStrip(t *testing.T) {
	sp := &fakeSpeaker{}
	cfg := defaults()
	r := &Radio{sp: sp, cfg: func() Config { return cfg }}
	e := newEngineer(r, r.cfg, &Store{})
	d := newDemo()
	shots := map[string][]op{"wait": strip(e, r, "", 0, 480, 1, false)}
	for i := 0; i < 50*700; i++ {
		f := d.step(0.02)
		sp.now = d.t
		e.tick(f, d.t)
		if i%10 != 0 {
			continue
		}
		for _, c := range [][2]float64{{480, 1}, {640, 1}, {720, 1.5}, {300, .75}} {
			w, h := int(c[0]), int(stripH*c[1]+.5)
			o := strip(e, r, "", d.t, w, c[1], true)
			for _, p := range o {
				if p.X < 0 || p.Y < 0 || p.X+p.W > w || p.Y+p.H > h || p.W <= 0 {
					t.Fatalf("outside the strip: %+v in %dx%d", p, w, h)
				}
			}
			n := ""
			switch {
			case e.sp.l.n > 0 && w == 480 && e.lap > 1:
				n = "left"
			case i == 50*205 && w == 480:
				n = "talk"
			case i == 50*290 && w == 480:
				n = "idle"
			case i == 50*290 && w == 720:
				n = "large"
			case i == 50*156 && w == 640:
				n = "wide"
			}
			if n != "" && shots[n] == nil {
				shots[n] = o
			}
		}
	}
	if p := os.Getenv("SHOTS"); p != "" {
		b, _ := json.Marshal(shots)
		os.WriteFile(p, b, 0o644)
	}
}

func TestOnScreen(t *testing.T) {
	scr := rect{0, 0, 1920, 1080}
	for in, want := range map[rect]rect{
		{100, 100, 580, 162}:     {100, 100, 580, 162},
		{2500, 300, 2980, 362}:   {1440, 300, 1920, 362}, // its monitor is gone
		{-700, 1070, -220, 1132}: {0, 1018, 480, 1080},
	} {
		if got := onScreen(in, scr); got != want {
			t.Errorf("%+v -> %+v, want %+v", in, got, want)
		}
	}
	c := Config{Dock: "sideways"}
	if c.tidy(); c.Dock != "under" {
		t.Error(c.Dock)
	}
}
