package main

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// world is a small made-up race: cars going round a 4 km track, with whatever happens written in step.
type world struct {
	t     *testing.T
	cfg   Config
	st    *Store
	f     Frame // copied for every tick, so step only sets what changes
	cars  []Car // the first is us
	d     []float64
	e     *Engineer
	heard []string // which line, then what was said
	when  []float64
}

const wLen, wV = 4000.0, 50.0

func newWorld(t *testing.T, dist ...float64) *world {
	w := &world{t: t, cfg: defaults(), st: &Store{}, f: *newFrame("t"), d: dist}
	w.cfg.Swear, w.cfg.LapTimes, w.cfg.GapEvery, w.cfg.ReportEvery, w.cfg.QuietInCorners = 0, false, 0, 0, false
	w.f.Driving, w.f.Race, w.f.Green, w.f.TrackLen, w.f.SessionKey, w.f.Throttle = true, true, true, wLen, "x", 1
	w.f.NumCars = len(dist)
	for i := range dist {
		w.cars = append(w.cars, Car{ID: i + 1, Player: i == 0, Speed: wV, Pos: i + 1, ClassPos: i + 1})
	}
	return w
}

var slot = regexp.MustCompile(`\{\d\}`)

// kind finds which line a radio message came from, by the words in it.
func kind(m Msg) string {
	best, long := "?", 0
	for _, tb := range []map[string]line{lines, spotLines} {
		for id, l := range tb {
			for _, v := range l.clean {
				rest, n := m.Text, 0
				for _, s := range slot.Split(strings.ReplaceAll(v, "|", " "), -1) {
					s = strings.Trim(s, " .")
					i := strings.Index(rest, s)
					if i < 0 || (n == 0 && i > 8) {
						n = -999
						break
					}
					rest, n = rest[i+len(s):], n+len(s)
				}
				if n > long {
					best, long = id, n
				}
			}
		}
	}
	return best
}

func (w *world) run(secs float64, step func(now float64)) *world {
	const dt = 0.02
	sp := &fakeSpeaker{}
	r := &Radio{sp: sp, cfg: func() Config { return w.cfg }}
	w.e = newEngineer(r, r.cfg, w.st)
	seen := 0
	for now := dt; now < secs; now += dt {
		step(now)
		f := w.f
		f.Cars = nil
		for i := range w.cars {
			c := w.cars[i]
			w.d[i] += c.Speed * dt
			l := math.Floor(w.d[i] / wLen)
			c.Laps, c.Pct = int(l), w.d[i]/wLen-l
			c.Sector = min(2, int(c.Pct*3))
			if i == 0 {
				f.Lap, f.Pct, f.Speed, f.InPit, f.Sector, f.Pos, f.ClassPos = max(0, c.Laps), c.Pct, c.Speed, c.InPit, c.Sector, c.Pos, c.ClassPos
			}
			f.Cars = append(f.Cars, c)
		}
		f.Stamp, sp.now = now, now
		w.e.tick(&f, now)
		for ; seen < r.seq; seen++ {
			m := r.log[len(r.log)-(r.seq-seen)]
			w.heard, w.when = append(w.heard, kind(m)+": "+m.Text), append(w.when, now)
		}
	}
	return w
}

func (w *world) n(id string) (n int) {
	for _, h := range w.heard {
		if strings.HasPrefix(h, id+": ") {
			n++
		}
	}
	return n
}

func (w *world) want(id string, n int) {
	w.t.Helper()
	if got := w.n(id); got != n {
		w.t.Errorf("%s heard %d times, want %d\n%s", id, got, n, strings.Join(w.heard, "\n"))
	}
}

func between(x, a, b float64) bool { return x > a && x < b }

func TestYellowOnlyWhereItMatters(t *testing.T) {
	// we start at 0 and reach sector two at 1333 m (27 s), sector three at 2667 m (53 s)
	for _, c := range []struct {
		n          string
		sector     int
		yel1, yel3 int
	}{{"our sector", 0, 1, 0}, {"two sectors away, then next", 2, 0, 1}} {
		w := newWorld(t, 0, 3000)
		w.f.HasSectors = true
		w.run(45, func(now float64) {
			on := now > 12
			w.f.Yellow, w.f.SecFlag = on, [3]bool{}
			w.f.SecFlag[c.sector] = on
		})
		t.Log(c.n)
		w.want("yellow1", c.yel1)
		w.want("yellow3", c.yel3)
		if c.sector == 2 && len(w.when) > 0 && w.when[len(w.when)-1] < 26 {
			t.Error("called before it was the next sector")
		}
	}
	// a flag that flickers, as LMU's do, is one yellow
	fl := newWorld(t, 0, 3000)
	fl.f.HasSectors = true
	fl.run(26, func(now float64) {
		fl.f.Yellow = between(now, 10, 20) && int(now*2)%5 != 0
		fl.f.SecFlag[1] = fl.f.Yellow
	})
	fl.want("yellow2", 1)
	fl.want("yellowend", 1)
	// a crash behind us in our own sector: nothing said and no yellow bar
	for _, sectors := range []bool{true, false} {
		w := newWorld(t, 0, -150)
		w.f.HasSectors = sectors
		shown := false
		w.run(26, func(now float64) {
			if now > 12 {
				w.cars[1].Speed = 0
			}
			w.f.Yellow = now > 12.3 && int(now*2)%5 != 0
			w.f.SecFlag[0] = w.f.Yellow && sectors
			shown = shown || (w.e.aw.yel)
		})
		for _, id := range []string{"yellow", "yellow1", "yellowend", "stopped", "slow", "slowfar"} {
			w.want(id, 0)
		}
		if shown {
			t.Error("yellow bar shown for a crash behind")
		}
	}
	// a sim that gives no sector and no slow car to be seen: still worth saying
	w := newWorld(t, 0, 3000)
	w.run(30, func(now float64) { w.f.Yellow = between(now, 12, 20) })
	w.want("yellow", 1)
	w.want("yellowend", 1)
}

func TestStoppedCarAhead(t *testing.T) {
	// stops 900 m ahead on the first lap: one call, with a distance, before we get there
	w := newWorld(t, 0, 300)
	w.f.HasSectors = true
	w.run(40, func(now float64) {
		if now > 12 {
			w.cars[1].Speed = 0
			w.f.Yellow, w.f.SecFlag[0] = true, true
		}
	})
	w.want("stopped", 1)
	w.want("yellow1", 0) // the call about the car covers it
	w.want("yellow", 0)
	for i, h := range w.heard {
		if strings.HasPrefix(h, "stopped") && (!strings.Contains(h, "metres") || w.d[1]-w.when[i]*wV < 100) {
			t.Errorf("%.1f: %s", w.when[i], h)
		}
	}
	// nobody is "stopped" just because the field is still leaving the grid
	w = newWorld(t, 0, 40, 80)
	w.f.Green, w.f.Formation = false, true
	w.run(20, func(now float64) {
		w.f.Formation, w.f.Green = now < 5, now >= 5
		for i := range w.cars {
			w.cars[i].Speed = max(0, min(wV, (now-6-float64(i)*0.3)*10))
		}
	})
	for _, id := range []string{"stopped", "slow", "slowfar", "pileup", "hold", "hold1", "hold2", "go"} {
		w.want(id, 0)
	}
}

func TestSafeRejoin(t *testing.T) {
	w := newWorld(t, 0, -350, -420)
	w.run(40, func(now float64) {
		if now > 15 {
			w.cars[0].Speed = 0
		}
		if now > 32 {
			w.cars[0].Speed = wV
		}
	})
	w.want("hold1", 0)
	w.want("go", 1)
	if w.n("hold2") < 1 {
		t.Error("no warning of the two cars", w.heard)
	}
	for i, h := range w.heard {
		if strings.HasPrefix(h, "go: ") && 350+70-(w.when[i]-15)*wV > 5 {
			t.Errorf("sent out at %.1f, before they were past", w.when[i])
		}
	}
	// the same spin in practice: the spotter stays quiet
	w = newWorld(t, 0, -350)
	w.f.Race = false
	w.run(30, func(now float64) {
		if now > 15 {
			w.cars[0].Speed = 0
		}
	})
	w.want("hold1", 0)
	w.want("go", 0)
}

func TestPitExit(t *testing.T) {
	for behind, want := range map[float64]string{-100: "outtraffic", -1500: "outclear"} {
		w := newWorld(t, 0, behind)
		w.run(25, func(now float64) { w.cars[0].InPit = now < 15 })
		w.want(want, 1)
	}
}

func TestSlowerTraffic(t *testing.T) {
	w := newWorld(t, 0, 300, 330)
	for i := range w.cars {
		w.cars[i].Class, w.cars[i].ClassPace = "GT3", 4
	}
	w.cars[0].Class, w.cars[0].ClassPace = "HYPER", 1
	w.run(60, func(now float64) { w.cars[1].Speed, w.cars[2].Speed = 44, 44 })
	w.want("slowern", 1)
	w.want("slower", 0)
	// someone we're about to lap
	w = newWorld(t, 4000, 400)
	w.run(90, func(now float64) { w.cars[1].Speed = 44 })
	w.want("backmarker", 1)
	// somebody we're racing isn't a backmarker
	w = newWorld(t, 0, 300)
	w.cars[0].ClassPos, w.cars[1].ClassPos = 2, 1
	w.run(60, func(now float64) { w.cars[1].Speed = 44 })
	w.want("backmarker", 0)
}

// fuelled is a race where each 80 second lap burns 2 litres.
func fuelled(t *testing.T, laps int, start float64, dist ...float64) (*world, func(float64)) {
	w := newWorld(t, dist...)
	w.f.FuelCap = 60
	return w, func(now float64) {
		w.f.Fuel = start - now/80*2
		w.f.LapsLeft = laps - int(math.Floor(w.d[0]/wLen))
	}
}

func TestFuelSaving(t *testing.T) {
	w, step := fuelled(t, 20, 39.5, 0)
	w.run(330, step)
	w.want("save", 1)
	w.want("fuelshort", 0)
	// enough saved later on
	w, step = fuelled(t, 20, 39.5, 0)
	w.run(600, func(now float64) {
		step(now)
		if now > 340 {
			w.f.Fuel += min(3, (now-340)/80)
		}
	})
	w.want("saved", 1)
	// too much to save: it's a stop
	w, step = fuelled(t, 30, 30, 0)
	w.run(330, step)
	w.want("save", 0)
	w.want("fuelshort", 1)
	w.want("window", 1)
}

func TestUndercutAndCover(t *testing.T) {
	// stuck a second behind the same car, with nobody where we'd come out
	w, step := fuelled(t, 30, 30, 0, 50)
	w.cars[0].ClassPos, w.cars[1].ClassPos = 2, 1
	w.run(500, step)
	w.want("undercut", 1)
	// the same, but we'd come out next to someone
	w, step = fuelled(t, 30, 30, 0, 50, -35*wV)
	w.cars[0].ClassPos, w.cars[1].ClassPos = 2, 1
	w.run(500, step)
	w.want("undercut", 0)
	// the car behind stops first
	w, step = fuelled(t, 30, 30, 0, -100)
	w.run(420, func(now float64) {
		step(now)
		w.cars[1].InPit = now > 400
	})
	w.want("cover", 1)
	w.want("pitB", 0)
}

func TestPitTimeIsLearned(t *testing.T) {
	stop := func(f *world, damage float64) {
		f.run(260, func(now float64) {
			c := &f.cars[0]
			c.Speed, c.InPit, f.f.Damage = wV, false, 0
			if now > 200 && now < 240 { // 40 s in the lane, 30 of them stopped, over 500 m that takes 10 s
				c.InPit, c.Speed, f.f.Damage = true, wV, damage
				if now > 205 && now < 235 {
					c.Speed = 0
				}
			}
		})
	}
	w := newWorld(t, 0)
	w.st = &Store{dir: t.TempDir()}
	os.Mkdir(filepath.Join(w.st.dir, "laps"), 0o755)
	stop(w, 0)
	if x := w.e.pitLoss(); math.Abs(x-30) > 1.5 {
		t.Errorf("learned %.1f, want 30", x)
	}
	if x := w.st.loadPit(w.e.carKey); math.Abs(x-30) > 1.5 {
		t.Errorf("remembered %.1f", x)
	}
	w.cfg.AutoPit = false
	if w.e.pitLoss() != 35 {
		t.Error("setting ignored")
	}
	w = newWorld(t, 0)
	if stop(w, 20); w.e.pitLoss() != 35 {
		t.Error("learned from a stop with repairs")
	}
}

func TestTyresAndBrakes(t *testing.T) {
	w := newWorld(t, 0)
	w.run(120, func(now float64) {
		w.cars[0].InPit = now < 10
		x := min(85, 50+now)
		if now > 60 {
			x = 110
		}
		w.f.TyreLive, w.f.TyreTemp = true, [4]float64{x, x, min(x, 90), min(x, 90)}
		w.f.BrakeMax, w.f.BrakeTemp = 850, [4]float64{400, 400, 300, 300}
		if between(now, 90, 100) || between(now, 40, 42) { // two seconds hot is just a big stop
			w.f.BrakeTemp[0] = 900
		}
	})
	w.want("tyreson", 1)
	w.want("hotfront", 1)
	w.want("hotrear", 0)
	w.want("hotbrakes", 1)
	// iRacing's temperatures don't move while driving, so nothing can be said from them
	w = newWorld(t, 0)
	w.run(60, func(now float64) { w.f.TyreTemp = [4]float64{130, 130, 130, 130} })
	w.want("hotfront", 0)
}

func TestRainTyres(t *testing.T) {
	w := newWorld(t, 0)
	w.f.KnowTyres = true
	w.run(300, func(now float64) {
		w.f.Wet = min(0.8, now/100)
		if now > 150 {
			w.f.OnWets, w.f.Wet = true, max(0, 0.8-(now-150)/100)
		}
	})
	w.want("wets", 1)
	w.want("slicks", 1)
	w = newWorld(t, 0) // a sim that doesn't say
	w.run(60, func(now float64) {})
	w.want("wets", 0)
	w.want("slicks", 0)
}

func TestQualifyingHelp(t *testing.T) {
	run := func(on bool, dist ...float64) *world {
		w := newWorld(t, dist...)
		w.cfg.QualiHelp = on
		w.f.Race, w.f.SessionName = false, "Qualifying"
		return w.run(79, func(now float64) { w.cars[0].InPit = now < 2 })
	}
	run(false, 0, 100).want("qwait", 0)
	run(true, 0, 100).want("qwait", 1)
	run(true, 0, 2000).want("qgo", 1)
	w := run(true, 0) // private qualifying
	w.want("qgo", 0)
	w.want("qwait", 0)
}
