package main

import (
	"strings"
	"testing"
)

// overtake runs two cars in a race and says how the pass was described.
func overtake(t *testing.T, story string) string {
	t.Helper()
	sp := &fakeSpeaker{}
	cfg := defaults()
	cfg.Swear, cfg.LapTimes, cfg.GapEvery, cfg.ReportEvery, cfg.QuietInCorners = 0, false, 0, 0, false
	r := &Radio{sp: sp, cfg: func() Config { return cfg }}
	e := newEngineer(r, r.cfg, &Store{})
	const ln, v = 4000.0, 50.0
	me, him := 0.0, 60.0
	if story == "loses" || story == "spin" {
		him = -60
	}
	for now := 0.0; now < 260; now += 0.02 {
		mv, hv := v, v
		pit := false
		switch story {
		case "fight": // sits behind for half a lap, then goes side by side and past
			if now > 100 && now < 104 {
				mv += 10
			} else if now > 140 && now < 150 {
				mv += 5
			}
		case "gone off": // miles ahead, then nearly stops
			if now < 0.03 {
				him = 700
			}
			if now > 150 && now < 175 {
				hv = 5
			}
		case "pits":
			if now < 0.03 {
				him = 400
			}
			if now > 150 && now < 175 {
				hv, pit = 20, true
			}
		case "loses":
			if now > 100 && now < 104 {
				hv += 10
			} else if now > 140 && now < 150 {
				hv += 5
			}
		case "spin":
			if now > 150 && now < 156 {
				mv = 6
			}
		}
		me, him = me+mv*0.02, him+hv*0.02
		f := newFrame("t")
		f.Stamp, f.Driving, f.Race, f.Green, f.TrackLen, f.SessionKey = now, true, true, true, ln, "x"
		pos := func(d float64) (int, float64) { l := int((d + ln) / ln); return l - 1, (d + ln - float64(l)*ln) / ln }
		f.Lap, f.Pct = pos(me)
		f.Lap = max(0, f.Lap)
		f.Speed, f.Throttle, f.NumCars = mv, 1, 2
		a, b := 1, 2
		if me < him {
			a, b = 2, 1
		}
		hl, hp := pos(him)
		f.Pos, f.ClassPos = a, a
		f.Cars = []Car{{ID: 1, Player: true, Pos: a, ClassPos: a, Laps: f.Lap, Pct: f.Pct, Speed: mv}, {ID: 2, Pos: b, ClassPos: b, Laps: hl, Pct: hp, Speed: hv, InPit: pit}}
		sp.now = now
		e.tick(f, now)
	}
	for i := len(r.log) - 1; i >= 0; i-- {
		if r.log[i].Key == "pos" {
			for id, l := range lines {
				if strings.HasPrefix(id, "up") || strings.HasPrefix(id, "down") {
					for _, v := range l.clean {
						n := 1
						if story == "loses" || story == "spin" {
							n = 2
						}
						if show(newScript(1).fill(v, fPos(n))) == r.log[i].Text {
							return id
						}
					}
				}
			}
			return r.log[i].Text
		}
	}
	return "nothing"
}

func TestPassesAreDescribedHonestly(t *testing.T) {
	for story, want := range map[string]string{"fight": "upbattle", "gone off": "upgift", "pits": "uppit", "loses": "downbattle", "spin": "downoff"} {
		if got := overtake(t, story); got != want {
			t.Errorf("%s: described as %q, want %q", story, got, want)
		}
	}
}

func TestSwearingMatchesTheMoment(t *testing.T) {
	count := func(id string, level int) int {
		n := 0
		s := newScript(5)
		for i := 0; i < 400; i++ {
			s.now += 200
			if s.pick(lines, id, level, fPos(1), fGap(1), fLaps(2)); s.swore == s.now {
				n++
			}
		}
		return n
	}
	if n := count("gapAdown", 1) + count("lap", 1) + count("goodlap", 1); n != 0 {
		t.Errorf("swore %d times over routine calls", n)
	}
	if a, b := count("win", 1), count("best", 2); a < 200 || b >= a+100 {
		t.Errorf("win %d, routine best %d", a, b)
	}
	if count("win", 0) != 0 {
		t.Error("swore when switched off")
	}
}
