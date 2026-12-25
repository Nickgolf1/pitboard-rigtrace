package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
)

const slots = 100 // timing points round the lap, used for real gaps in seconds

type carTrack struct {
	slot   int
	at     [slots]float64
	prev   float64
	prevAt float64
	speed  float64 // worked out from progress when the sim doesn't give it
	seen   float64
	inPit  bool
	pitAt  float64
	near   float64 // seconds spent fighting us recently
	nearAt float64
	side   float64 // when it was last alongside
	slow   float64 // seconds well off the pace, in one go
	offAt  float64 // when it last went off or crawled
	pos    int     // class position when we last spoke about places

	crawl         float64 // seconds stopped or crawling
	hazAt, hazPct float64 // when and where that last was
	far           bool    // a slower car we've seen from a distance
	lapSaid       float64 // when we were told about it
	lane, newPit  bool
	laneAt        float64
	lanePct       float64
	still         float64 // seconds stopped in the pits
}

type Engineer struct {
	r       *Radio
	cfg     func() Config
	sp      Spotter
	coach   *Coach
	store   *Store
	key     string
	cars    map[int]*carTrack
	pf      Frame // previous frame
	have    bool
	started float64
	said    map[string]float64
	once    map[string]bool
	beep    func()
	beepAt  int

	lap                 int
	lapAt               float64
	lapFuel             float64
	lapEnergy           float64
	lapPit              bool
	lapWasPit           bool
	badSince            float64
	deleted, wasDeleted bool // this lap and the one before
	fuelLaps            []float64
	engyLaps            []float64
	times               []float64

	posNow, posSaid int
	posAt           float64
	gapA, gapB      float64
	lapGapA         float64
	lapGapB         float64
	trendA, trendB  float64
	idA, idB        int
	lapIDA, lapIDB  int
	dmg             float64
	quiet           bool
	greeted         string
	startTrackT     float64
	wearSaid        int
	flagAt          map[string]float64
	pendLap         bool
	pendAt          float64
	pendClean       bool
	carKey          string
	script          *Script
	flatSince       float64
	gapSaid         [2]float64 // last gap told: ahead, behind
	tipSaid         map[int]int
	pitLast         float64
	battleAt, pitAt float64
	gain            float64    // how much the last best lap was better by
	tyreT, tyreW    [4]float64 // last ones read out
	aw              aware
	askedFuel       float64
}

func newEngineer(r *Radio, cfg func() Config, st *Store) *Engineer {
	e := &Engineer{r: r, cfg: cfg, store: st, beep: func() {}, script: newScript(int64(rand.Uint64() >> 1))}
	e.reset()
	return e
}

func (e *Engineer) reset() {
	e.cars, e.said, e.once, e.flagAt = map[int]*carTrack{}, map[string]float64{}, map[string]bool{}, map[string]float64{}
	e.fuelLaps, e.engyLaps, e.times = nil, nil, nil
	e.lap, e.posSaid, e.posNow, e.idA, e.idB = -1, 0, 0, -99, -99
	e.gapA, e.gapB, e.lapGapA, e.lapGapB, e.trendA, e.trendB, e.dmg, e.wearSaid = 0, 0, 0, 0, 0, 0, 0, 100
	e.gapSaid, e.tipSaid = [2]float64{}, map[int]int{}
	e.pitAt, e.pitLast, e.askedFuel = 0, 0, -99
	e.aw = aware{behindID: -99, yelSec: -1, cutLap: -99}
	e.sp, e.have, e.lapPit, e.startTrackT, e.pendLap = Spotter{}, false, false, 0, false
}

func (e *Engineer) every(now float64, k string, gap float64) bool {
	if t, ok := e.said[k]; ok && now-t < gap {
		return false
	}
	e.said[k] = now
	return true
}
func (e *Engineer) first(k string) bool {
	if e.once[k] {
		return false
	}
	e.once[k] = true
	return true
}

func (e *Engineer) line(id string, a ...frag) []frag {
	return e.script.pick(lines, id, e.cfg().Swear, a...)
}
func (e *Engineer) call(now float64, prio int, key string, ttl float64, id string, a ...frag) {
	e.r.say(now, "engineer", prio, key, ttl, e.line(id, a...))
}

// room is how long the driver can listen for. Real engineers talk on the straights and stay off
// the radio in braking zones, so this looks ahead to the next braking point of the best lap.
func (e *Engineer) room(f *Frame, now float64) (sec, most float64) {
	if !f.Driving || f.InPit || f.Speed < 15 || !e.cfg().QuietInCorners {
		return 99, 99
	}
	if f.Brake > 0.08 || f.Throttle < 0.7 {
		e.flatSince = now
	}
	if now-e.flatSince < 0.5 || e.sp.l.n > 0 || e.sp.r.n > 0 {
		return 0, 99
	}
	if r, m := e.coach.room(f.Pct); r >= 0 {
		return r, m
	}
	return 4, 5
}

func (e *Engineer) tick(f *Frame, now float64) {
	e.script.now = now
	c := e.cfg()
	if f.SessionKey != e.key {
		e.key = f.SessionKey
		e.reset()
		e.started = now
	}
	ck := f.Sim + "|" + f.Track + "|" + f.CarName
	if ck != e.carKey || e.coach == nil {
		e.carKey = ck
		delete(e.once, "pitfile")
		e.aw.stopLoss, e.aw.rivals = 0, nil
		e.coach = newCoach(f.TrackLen)
		if t := e.store.load(ck); t != nil && len(t.T) == e.coach.n+1 {
			e.coach.setRef(t)
			e.coach.refIsSaved = true
		}
	}
	if e.aw.stopLoss == 0 && !e.once["pitfile"] {
		e.once["pitfile"] = true
		e.aw.stopLoss = e.store.loadPit(ck)
	}
	if !e.have {
		e.pf, e.have, e.dmg, e.lapEnergy, e.lapFuel = *f, true, f.Damage, f.Energy, f.Fuel
	}
	if f.Driving && e.greeted != e.key {
		e.greeted = e.key
		e.call(now, pNormal, "hello", 40, "hello")
	}
	e.timing(f, now)
	e.watch(f, now)
	if c.Spotter {
		if f.InPit || f.Limiter {
			e.pitLast = now
		}
		// Races only, once they've started, and never in the pits or just after leaving them.
		// It keeps watching while it's silent, so the red side bars still work.
		talk := (f.Race || c.SpotAlways) && !f.Formation && (e.pitLast == 0 || now-e.pitLast > 2)
		if !talk {
			e.r.drop("spot")
		}
		e.sp.tick(f, now, func(id string) {
			if !talk {
				return
			}
			e.r.say(now, "spotter", pSpotter, "spot", 1.2, e.script.pick(spotLines, id, c.Swear))
		})
		e.rejoinSafe(f, now, func(id string) {
			if talk {
				e.r.say(now, "spotter", pSpotter, "rejoin", 1.5, e.script.pick(spotLines, id, c.Swear))
			}
		})
	} else {
		e.sp = Spotter{}
	}
	e.battles(f, now)
	e.stops(f, now)
	if f.Driving {
		done := e.coach.tick(f, now)
		e.laps(f, now, done)
		if c.Engineer {
			e.trouble(f, now)
			e.yellows(f, now)
			e.flags(f, now)
			e.car(f, now)
			e.tyreCare(f, now)
			e.traffic(f, now)
			e.lapping(f, now)
			e.qualiHelp(f, now)
			if f.Race {
				e.race(f, now)
			}
			e.clock(f, now)
			e.pits(f, now)
		}
		if at := e.coach.brakeSoon(f.Pct, f.Speed, c.BrakeLead); c.BrakeBeep && at > 0 && at != e.beepAt && !f.InPit {
			e.beepAt = at
			e.beep()
		}
	}
	e.pf = *f
	room, most := e.room(f, now)
	e.r.tick(now, room, most)
}

// timing stamps every car at 100 points round the lap, so gaps are real times rather than guesses from distance.
func (e *Engineer) timing(f *Frame, now float64) {
	for i := range f.Cars {
		c := &f.Cars[i]
		if c.Pct < 0 {
			continue
		}
		t := e.cars[c.ID]
		if t == nil {
			t = &carTrack{newPit: true, lapSaid: -99, slot: -1, prev: c.Pct, prevAt: now, speed: c.Speed}
			e.cars[c.ID] = t
		}
		t.seen = now
		if dt := now - t.prevAt; dt >= 0.5 {
			d := c.Pct - t.prev
			if d < -0.5 {
				d++
			}
			if f.TrackLen > 0 && d > -0.1 && d < 0.2 {
				t.speed = d * f.TrackLen / dt
			}
			t.prev, t.prevAt = c.Pct, now
		}
		if c.Speed < 0 {
			c.Speed = t.speed
		}
		s := int(c.Pct*slots) % slots
		if s != t.slot {
			t.slot = s
			t.at[s] = now
		}
	}
	me := f.player()
	if me == nil {
		return
	}
	e.gapA, e.gapB, e.idA, e.idB = 0, 0, -99, -99
	if f.GapAhead > 0 && f.Pos > 1 {
		e.gapA, e.idA = f.GapAhead, -2
	}
	if f.GapBehind > 0 && f.Pos < f.NumCars {
		e.gapB, e.idB = f.GapBehind, -3
	}
	for i := range f.Cars {
		o := &f.Cars[i]
		if o.Player || o.Class != me.Class || o.ClassPos < 1 {
			continue
		}
		if o.ClassPos == me.ClassPos-1 {
			e.gapA, e.idA = e.gap(me, o), o.ID
		}
		if o.ClassPos == me.ClassPos+1 {
			e.gapB, e.idB = e.gap(o, me), o.ID
		}
	}
}

// gap returns how many seconds "behind" trails "ahead", or 0 when unknown or a lap or more.
func (e *Engineer) gap(behind, ahead *Car) float64 {
	b, a := e.cars[behind.ID], e.cars[ahead.ID]
	if b == nil || a == nil || b.slot < 0 || a.at[b.slot] == 0 {
		return 0
	}
	if d := float64(ahead.Laps-behind.Laps) + ahead.Pct - behind.Pct; d > 1.01 {
		return 0
	}
	g := b.at[b.slot] - a.at[b.slot]
	if g < 0 || g > 600 {
		return 0
	}
	return g
}

func (e *Engineer) laps(f *Frame, now float64, clean bool) {
	if e.lap < 0 {
		e.lap, e.lapAt, e.lapFuel, e.lapEnergy, e.lapPit = f.Lap, now, f.Fuel, f.Energy, true // joined mid-lap: don't measure this one
	}
	if f.InPit {
		e.lapPit, e.pitAt = true, now
	}
	if clean {
		e.pendClean = true
	}
	// a deleted lap: the sim has to say so for a full second, on a lap that was being timed
	if f.LapValid || e.lapPit || now-e.lapAt < 3 {
		e.badSince = now
	} else if !e.deleted && now-e.badSince > 1 {
		e.deleted = true
		if !f.Race && !e.quiet && e.cfg().Engineer {
			e.call(now, pNormal, "invalid", 15, "invalid")
		}
	}
	if f.Fuel > e.pf.Fuel+0.3 { // refuelled
		e.lapPit = true
	}
	if f.Lap != e.lap {
		if f.Lap == e.lap+1 && !e.lapPit && now-e.lapAt > 15 {
			if u := e.lapFuel - f.Fuel; u > 0.02 {
				e.fuelLaps = tail(append(e.fuelLaps, u), 5)
			}
			if u := e.lapEnergy - f.Energy; f.Energy >= 0 && u > 0.001 {
				e.engyLaps = tail(append(e.engyLaps, u), 5)
			}
		}
		e.lapWasPit = e.lapPit
		e.wasDeleted, e.deleted, e.badSince = e.deleted, false, now
		e.lap, e.lapAt, e.lapFuel, e.lapEnergy, e.lapPit = f.Lap, now, f.Fuel, f.Energy, f.InPit
		e.pendLap, e.pendAt = true, now
	}
	// give the sim a moment to publish the official time
	if e.pendLap && now-e.pendAt > 1.2 {
		e.pendLap = false
		e.lapDone(f, now)
		e.pendClean = false
	}
}

func tail(a []float64, n int) []float64 {
	if len(a) > n {
		return a[len(a)-n:]
	}
	return a
}
func avg(a []float64) float64 {
	if len(a) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range a {
		s += x
	}
	return s / float64(len(a))
}

func (e *Engineer) lapDone(f *Frame, now float64) {
	c := e.cfg()
	t := f.LastLap
	pb := false
	if e.pendClean {
		co := e.coach
		if t > 15 && math.Abs(co.Last.Time-t) < 0.5 {
			co.Last.Time = t
		}
		t = co.Last.Time
		if co.Ref == nil || co.Last.Time < co.Ref.Time {
			pb = co.Ref != nil
			e.gain = 0
			if pb {
				e.gain = co.Ref.Time - co.Last.Time
			}
			co.analyse() // compare with the old best before replacing it
			old := co.Corners
			co.Prev = co.Ref
			seg := co.bestSeg
			co.setRef(co.Last)
			if len(old) == len(co.Corners) {
				for i := range old {
					co.Corners[i].Loss, co.Corners[i].V, co.Corners[i].RefV, co.Corners[i].Kind = old[i].Loss, old[i].V, old[i].RefV, old[i].Kind
					co.bestSeg[i] = math.Min(co.bestSeg[i], seg[i])
				}
				co.sumIdeal()
			}
			e.store.save(e.carKey, co.Ref)
		} else {
			co.analyse()
		}
		e.times = append(e.times, t)
	}
	// gap trend per lap, only when it's still the same rival
	if e.lapIDA == e.idA && e.lapGapA > 0 && e.gapA > 0 {
		e.trendA = e.gapA - e.lapGapA
	} else {
		e.trendA = 0
	}
	if e.lapIDB == e.idB && e.lapGapB > 0 && e.gapB > 0 {
		e.trendB = e.gapB - e.lapGapB
	} else {
		e.trendB = 0
	}
	if e.lapWasPit || math.Abs(e.trendA) > 3 { // a stop says nothing about pace
		e.trendA = 0
	}
	if e.lapWasPit || math.Abs(e.trendB) > 3 {
		e.trendB = 0
	}
	e.lapGapA, e.lapGapB, e.lapIDA, e.lapIDB = e.gapA, e.gapB, e.idA, e.idB
	if !c.Engineer || e.quiet || f.InPit || f.Lap < 1 {
		return
	}
	if f.Race {
		if !f.Checkered {
			e.raceLap(f, now, t, pb)
			e.strategy(f, now)
			e.report(f, now)
		}
		return
	}
	e.report(f, now)
	switch {
	case t <= 15:
	case e.wasDeleted:
		e.call(now, pNormal, "lap", 40, "notclean", fLap(t))
	case e.lapWasPit: // out laps and part laps: nothing worth saying
	case !e.pendClean || e.coach.Ref == nil:
		e.call(now, pNormal, "lap", 40, "lap", fLap(t))
	case pb:
		e.call(now, pNormal, "lap", 40, e.bestID(), fLap(t))
	default:
		m := e.line("lap", fLap(t))
		if x := t - e.coach.Ref.Time; x < 0.25 {
			m = e.line("goodlap", fLap(t))
		} else if x < 15 {
			m = e.line("offlap", fLap(t), fGap(x))
		}
		if c.Coach {
			m = append(m, e.tip(false)...)
		}
		e.r.say(now, "engineer", pNormal, "lap", 40, m)
	}
}

// bestID saves the big reaction for a big improvement.
func (e *Engineer) bestID() string {
	if e.gain >= 0.4 && len(e.times) > 3 {
		return "bestbig"
	}
	return "best"
}

// raceLap is the one radio call a lap: only what changed, most useful first.
func (e *Engineer) raceLap(f *Frame, now, t float64, pb bool) {
	c := e.cfg()
	var m []frag
	if pb {
		m = e.line(e.bestID(), fLap(t))
	} else if c.LapTimes && t > 15 && !e.lapWasPit {
		if e.pendClean && e.coach.Ref != nil && t-e.coach.Ref.Time < 0.25 && f.Lap%3 == 0 {
			m = e.line("goodlap", fLap(t))
		} else {
			m = e.line("lap", fLap(t))
		}
	}
	if c.GapEvery > 0 && f.Lap%c.GapEvery == 0 {
		// talk about the fight that matters: whoever is close or getting closer
		score := func(gap, trend float64, said float64) float64 {
			if gap <= 0 || gap > 30 {
				return -1
			}
			x := 1 / (0.5 + gap)
			if trend < -0.1 {
				x += 0.4
			}
			if math.Abs(gap-said) < 0.3 { // nothing new to say
				x -= 0.6
			}
			return x
		}
		a, b := score(e.gapA, e.trendA, e.gapSaid[0]), score(e.gapB, e.trendB, e.gapSaid[1])
		if a > 0 || b > 0 {
			m = append(m, e.gapLine(f, b > a)...)
		}
	}
	if c.CoachInRace && !pb && e.pendClean {
		m = append(m, e.tip(false)...)
	}
	if len(m) > 0 {
		e.r.say(now, "engineer", pNormal, "lap", 50, m)
	}
}

// report gives fuel and tyres every few laps without being asked, half a cycle apart so they don't pile up.
func (e *Engineer) report(f *Frame, now float64) {
	n := e.cfg().ReportEvery
	if n < 1 {
		return
	}
	if f.Lap%n == 0 && e.fuel(f).Known && now-e.askedFuel > 60 {
		e.r.say(now, "engineer", pNormal, "rfuel", 90, e.fuelLine(f))
	}
	// iRacing only measures tyres in the pits, so don't read out numbers that haven't moved
	if f.Lap%n == n/2 && f.TyreTemp[0] > 1 && (f.TyreTemp != e.tyreT || f.TyreWear != e.tyreW) {
		e.tyreT, e.tyreW = f.TyreTemp, f.TyreWear
		e.r.say(now, "engineer", pNormal, "rtyres", 90, e.tyreLine(f))
	}
}

func (e *Engineer) tyreLine(f *Frame) []frag {
	m := e.line("tyres", fDeg(int((f.TyreTemp[0]+f.TyreTemp[1])/2)), fDeg(int((f.TyreTemp[2]+f.TyreTemp[3])/2)))
	lo := 2.0
	for _, w := range f.TyreWear {
		if w > 0 {
			lo = math.Min(lo, w)
		}
	}
	if lo < 2 {
		m = append(m, e.line("tyreleft", fPct(int(lo*100)))...)
	}
	return m
}

// tip names the corner costing most time. The same corner isn't repeated lap after lap unless asked.
func (e *Engineer) tip(asked bool) []frag {
	c := e.coach
	switch {
	case c.Ref == nil || c.Last == nil:
		if asked {
			return e.line("needlap")
		}
		return nil
	case c.Last == c.Ref:
		if asked {
			return e.line("wasbest")
		}
		return nil
	}
	w := c.worst()
	if w == nil {
		if asked {
			return e.line("even")
		}
		return nil
	}
	if !asked {
		if l, ok := e.tipSaid[w.Num]; ok && e.lap-l < 3 {
			return nil
		}
		e.tipSaid[w.Num] = e.lap
	}
	a := []frag{fCorner(w.Num), fGap(w.Loss)}
	switch w.Kind {
	case "early":
		a = append(a, fMetres(int(w.BrakeEarly)))
	case "slowmid":
		a = append(a, fKph(int(w.RefV-w.V+0.5)))
	case "power":
		a = append(a, fMetres(int(w.ThrottleLate)))
	case "":
		return e.line("spread", a...)
	}
	return e.line(w.Kind, a...)
}

func (e *Engineer) rival(f *Frame, id int) *Car {
	for i := range f.Cars {
		if f.Cars[i].ID == id {
			return &f.Cars[i]
		}
	}
	return nil
}

// gapLine describes one gap, with the trend when there is one. nil when there is nobody there.
func (e *Engineer) gapLine(f *Frame, behind bool) []frag {
	g, tr, at := e.gapA, e.trendA, e.lapGapA
	if behind {
		g, tr, at = e.gapB, e.trendB, e.lapGapB
	}
	if g <= 0 {
		return nil
	}
	steady := math.Abs(g-at) < 0.4 // the trend is from the line, so drop it if things have moved since
	i := 0
	if behind {
		i = 1
	}
	e.gapSaid[i] = g
	switch {
	case behind && steady && tr < -0.15:
		return e.line("gapBup", fGap(g), fGap(tr))
	case behind && steady && tr > 0.15:
		return e.line("gapBdown", fGap(g))
	case behind:
		return e.line("gapB", fGap(g))
	case steady && tr < -0.15:
		n := math.Ceil(g / -tr)
		if to := e.lapsToGo(f); g > 1 && n > 1 && n <= 12 && (to < 0 || n < to) {
			return e.line("gapAcatch", fGap(g), fLaps(int(n)))
		}
		return e.line("gapAup", fGap(g), fGap(tr))
	case steady && tr > 0.15:
		return e.line("gapAdown", fGap(g), fGap(tr))
	}
	return e.line("gapA", fGap(g))
}

// lapsToGo estimates how many laps are left, including the one in progress.
func (e *Engineer) lapsToGo(f *Frame) float64 {
	if f.LapsLeft >= 0 {
		return math.Max(0, float64(f.LapsLeft)-f.Pct)
	}
	if t := e.pace(f); f.TimeLeft >= 0 && t > 0 {
		return math.Max(0, math.Ceil(f.TimeLeft/t+f.Pct)-f.Pct)
	}
	return -1
}
func (e *Engineer) pace(f *Frame) float64 {
	if n := len(e.times); n > 0 {
		return avg(tail(e.times, 5))
	}
	if f.LastLap > 15 {
		return f.LastLap
	}
	if e.coach.Ref != nil {
		return e.coach.Ref.Time
	}
	return f.BestLap
}

type fuelState struct {
	PerLap, Laps, Need, Short float64 // Short > 0: how much is missing
	Known, Energy             bool
}

func (e *Engineer) fuel(f *Frame) fuelState {
	s := fuelState{PerLap: avg(e.fuelLaps), Laps: -1, Need: -1}
	amount, use := f.Fuel, s.PerLap
	if s.PerLap > 0 {
		s.Known, s.Laps = true, f.Fuel/s.PerLap
	}
	if ue := avg(e.engyLaps); ue > 0 && f.Energy >= 0 { // LMU: whichever runs out first is what matters
		if l := f.Energy / ue; !s.Known || l < s.Laps {
			s.Known, s.Energy, s.Laps = true, true, l
			amount, use = f.Energy*100, ue*100
			s.PerLap = use
		}
	}
	if l := e.lapsToGo(f); s.Known && l >= 0 {
		margin := 0.3 * use
		if s.Energy {
			margin = 0.1 * use
		}
		s.Need = l*use + margin
		s.Short = s.Need - amount
	}
	return s
}

// amount says litres or percent, rounded up so the driver is never told too little.
func (s fuelState) amount(x float64) frag {
	if s.Energy {
		return fPct(int(math.Ceil(x)))
	}
	return fLitres(int(math.Ceil(x)))
}

func (e *Engineer) fuelLine(f *Frame) []frag {
	s := e.fuel(f)
	if !s.Known {
		if f.Fuel <= 0 {
			return e.line("nodata")
		}
		return e.line("fuelonly", fLitres(int(f.Fuel)))
	}
	n := fLaps(int(s.Laps))
	m := e.line("fuel", fLitres(int(f.Fuel)), n)
	if s.Energy {
		m = e.line("energy", n)
	}
	if s.Need >= 0 && f.Race {
		if x, ok := e.saveTarget(f, s); ok {
			e.aw.saving = true
			m = append(m, e.line("save", x)...)
		} else if s.Short > 0 {
			m = append(m, e.line("short", s.amount(s.Short))...)
		} else {
			m = append(m, e.line("enough")...)
		}
	}
	return m
}

func (e *Engineer) flags(f *Frame, now float64) {
	p := &e.pf
	edge := func(k string, on, was bool, prio int, gap float64) {
		if on && !was && (e.flagAt[k] == 0 || now-e.flagAt[k] > gap) {
			e.flagAt[k] = now
			e.call(now, prio, k, 8, k)
		}
	}
	edge("red", f.Red, p.Red, pUrgent, 20)
	edge("fcy", f.FCY, p.FCY, pUrgent, 15)
	if p.FCY && !f.FCY && f.Green {
		e.call(now, pUrgent, "fcy", 5, "fcyend")
	}
	edge("blue", f.Blue, p.Blue, pUrgent, 25)
	edge("black", f.Black, p.Black, pUrgent, 30)
	edge("repair", f.Repair, p.Repair, pUrgent, 30)
	if f.Race && f.Green && !p.Green && f.Lap == 0 {
		e.call(now, pUrgent, "green", 4, "green")
	}
	if f.Race && f.Lap > 0 && (f.White || f.LapsLeft == 1) && !f.Checkered && e.first("white") {
		e.call(now, pUrgent, "last", 12, "lastlap")
	}
	// the flag flies when the leader finishes; our race ends when we next cross the line
	if f.Race && f.Checkered && e.lap > 0 && now-e.lapAt < 5 && e.first("flag") {
		pos := f.ClassPos
		if pos < 1 {
			pos = f.Pos
		}
		id := "finish"
		if pos == 1 {
			id = "win"
		} else if pos > 0 && pos <= 3 {
			id = "podium"
		}
		e.call(now, pUrgent, "last", 15, id, fPos(pos))
	}
	if f.Penalties > p.Penalties {
		e.call(now, pUrgent, "pen", 15, "pen")
	}
	if f.Incidents > p.Incidents {
		if f.IncidentLimit > 0 && f.IncidentLimit-f.Incidents <= 4 {
			e.call(now, pUrgent, "inc", 12, "inclimit", fNum(f.Incidents), fNum(f.IncidentLimit))
		} else if e.every(now, "inc", 45) {
			e.call(now, pChatter, "inc", 25, "inc", fNum(f.Incidents))
		}
	}
}

func (e *Engineer) car(f *Frame, now float64) {
	p := &e.pf
	for i := range f.Puncture {
		if f.Puncture[i] && !p.Puncture[i] {
			e.call(now, pUrgent, "punct", 15, "puncture", fWheel(i))
		}
	}
	if f.Overheat && !p.Overheat && e.every(now, "heat", 60) {
		e.call(now, pUrgent, "heat", 15, "heat")
	}
	if f.Damage < e.dmg {
		e.dmg = f.Damage // repaired
	}
	if f.Damage > e.dmg+0.5 {
		e.dmg = f.Damage
		if e.every(now, "dmg", 12) {
			if f.Sim == "iRacing" && f.Damage >= 1 {
				e.call(now, pUrgent, "dmg", 15, "damagesecs", fSecs(int(f.Damage)))
			} else {
				e.call(now, pUrgent, "dmg", 15, "damage")
			}
		}
	}
	// worn tyres
	lo, li := 2.0, 0
	for i, w := range f.TyreWear {
		if w > 0 && w < lo {
			lo, li = w, i
		}
	}
	if lo < 2 {
		pc := int(lo * 100)
		if pc > e.wearSaid+30 { // new tyres
			e.wearSaid = 100
		}
		for _, lim := range []int{60, 40, 25, 15} {
			if pc <= lim && e.wearSaid > lim {
				e.wearSaid = lim
				if lim <= 25 {
					e.call(now, pUrgent, "wear", 30, "wearlow", fPct(pc), fWheel(li))
				} else {
					e.call(now, pNormal, "wear", 60, "wear", fPct(pc), fWheel(li))
				}
			}
		}
	}
	if !f.HasWeather || e.quiet {
		return
	}
	if f.Rain > 0.02 && p.Rain <= 0.02 && e.every(now, "rain", 120) {
		e.call(now, pUrgent, "rain", 15, "rain")
	} else if f.Rain <= 0.01 && p.Rain > 0.01 && e.every(now, "dry", 120) {
		e.call(now, pNormal, "rain", 30, "dry")
	}
	if e.startTrackT == 0 {
		e.startTrackT = f.TrackT
	} else if d := f.TrackT - e.startTrackT; math.Abs(d) >= 5 {
		id := "warmer"
		if d < 0 {
			id = "cooler"
		}
		e.startTrackT = f.TrackT
		e.call(now, pChatter, "temp", 90, id, fDeg(int(f.TrackT)))
	}
}

func (e *Engineer) traffic(f *Frame, now float64) {
	me := f.player()
	if me == nil || f.TrackLen <= 0 || f.InPit || f.Formation {
		return
	}
	for i := range f.Cars {
		o := &f.Cars[i]
		if o.Player || o.Pct < 0 || o.InPit {
			continue
		}
		d := o.Pct - me.Pct
		d -= math.Round(d)
		m := d * f.TrackLen
		// quicker class coming up behind
		if me.ClassPace > 0 && o.ClassPace > 0 && o.ClassPace < me.ClassPace*0.985 && m < 0 && f.Speed > 25 {
			if t := -m / f.Speed; t < 2.5 && t > 0.6 && e.every(now, fmt.Sprint("fast", o.ID), 45) {
				n := 0
				for _, x := range f.Cars {
					q := x.Pct - me.Pct
					q -= math.Round(q)
					if !x.Player && x.Pct >= 0 && x.ClassPace > 0 && x.ClassPace < me.ClassPace*0.985 && q < 0 && -q*f.TrackLen/f.Speed < 4 {
						n++
						e.every(now, fmt.Sprint("fast", x.ID), 45)
					}
				}
				if n > 1 {
					e.call(now, pUrgent, "fast", 4, "fastn")
				} else {
					e.call(now, pUrgent, "fast", 4, "fast", fGap(t))
				}
			}
		}
	}
}

// battles keeps track of who we're really racing, and who has gone off or slowed down, so a place
// gained by a proper move isn't treated like one handed over.
func (e *Engineer) battles(f *Frame, now float64) {
	me := f.player()
	dt := min(0.1, now-e.battleAt)
	e.battleAt = now
	if me == nil || !f.Race || dt <= 0 {
		return
	}
	for i := range f.Cars {
		o := &f.Cars[i]
		t := e.cars[o.ID]
		if t == nil {
			continue
		}
		want := e.refV(o.Pct)
		if o.ClassPace > 0 && me.ClassPace > 0 && o.ClassPace != me.ClassPace {
			want *= 0.9
		}
		off := want > 0 && o.Speed >= 0 && o.Speed < want*0.6
		if want == 0 { // no lap to compare with yet
			off = o.Speed >= 0 && o.Speed < 12
		}
		if off && !o.InPit && f.Green && (f.Lap > 0 || now-e.started > 25) {
			if t.slow += dt; t.slow > 0.8 {
				t.offAt = now
			}
		} else {
			t.slow = 0
		}
		if o.Player || o.Pct < 0 {
			continue
		}
		d := (o.Pct - me.Pct)
		d = math.Abs(d-math.Round(d)) * f.TrackLen
		if d < max(12, 1.1*f.Speed) && !o.InPit {
			t.near, t.nearAt = min(60, t.near+dt), now
		} else if now-t.nearAt > 20 {
			t.near = max(0, t.near-dt)
		}
		if d < 7 {
			t.side = now
		}
	}
}

// rememberPlaces notes everyone's place, to see later who we passed or who passed us.
func (e *Engineer) rememberPlaces(f *Frame) {
	for i := range f.Cars {
		if t := e.cars[f.Cars[i].ID]; t != nil {
			t.pos = f.Cars[i].ClassPos
		}
	}
}

// placeKind works out how places changed hands: a real fight, a mistake, a pit stop, or just the running order.
func (e *Engineer) placeKind(f *Frame, now float64, was, is int) string {
	up := is < was
	me := f.player()
	if f.Lap == 0 && now-e.started < 90 {
		if up && was-is >= 2 {
			return "upstart"
		}
		if up {
			return "up"
		}
		return "down"
	}
	if !up && e.pitAt > 0 && now-e.pitAt < 90 {
		return "downpit"
	}
	if me != nil && !up {
		if t := e.cars[me.ID]; t != nil && t.offAt > 0 && now-t.offAt < 25 {
			return "downoff"
		}
	}
	fight, gift, pit := false, false, false
	if me != nil {
		for i := range f.Cars {
			o := &f.Cars[i]
			t := e.cars[o.ID]
			if o.Player || t == nil || o.Class != me.Class || t.pos < 1 || o.ClassPos < 1 {
				continue
			}
			if !(up && t.pos < was && o.ClassPos > is) && !(!up && t.pos > was && o.ClassPos < is) {
				continue
			}
			switch {
			case o.InPit || t.inPit:
				pit = true
			case t.offAt > 0 && now-t.offAt < 25:
				gift = true
			case t.near > 8 && now-t.side < 25:
				fight = true
			}
		}
	}
	switch {
	case fight && up:
		return "upbattle"
	case fight:
		return "downbattle"
	case up && gift:
		return "upgift"
	case up && pit:
		return "uppit"
	case up:
		return "up"
	}
	return "down"
}

func (e *Engineer) race(f *Frame, now float64) {
	pos := f.ClassPos
	if pos < 1 {
		pos = f.Pos
	}
	if pos < 1 || f.Checkered || f.Formation {
		return
	}
	if e.posSaid == 0 {
		e.posSaid, e.posNow = pos, pos
		e.rememberPlaces(f)
	}
	if pos != e.posNow {
		e.posNow, e.posAt = pos, now
	}
	if e.posNow != e.posSaid && now-e.posAt > 3 && !e.quiet && !f.InPit {
		e.call(now, pNormal, "pos", 20, e.placeKind(f, now, e.posSaid, e.posNow), fPos(e.posNow))
		e.posSaid = e.posNow
		e.rememberPlaces(f)
	}
	if e.quiet || f.Lap < 1 || f.InPit {
		return
	}
	if e.gapB > 0 && e.gapB < 0.8 && e.sp.l.n+e.sp.r.n == 0 && e.first(fmt.Sprint("press", e.idB)) {
		e.call(now, pNormal, "press", 10, "pressure", fGap(e.gapB))
	}
	for i := range f.Cars { // rivals pitting
		o := &f.Cars[i]
		t := e.cars[o.ID]
		if t == nil || o.Player {
			continue
		}
		if o.InPit && !t.inPit && (o.ID == e.idA || o.ID == e.idB) && !f.InPit {
			if o.ID == e.idB {
				if e.gapB < 4 && e.windowOpen(f) {
					e.call(now, pUrgent, "rivalpit", 15, "cover")
				} else {
					e.call(now, pNormal, "rivalpit", 15, "pitB")
				}
			} else {
				e.call(now, pNormal, "rivalpit", 15, "pitA")
			}
		}
		t.inPit = o.InPit
	}
	s := e.fuel(f)
	if !s.Known {
		return
	}
	left := e.lapsToGo(f)
	if len(e.fuelLaps)+len(e.engyLaps) >= 2 && s.Need >= 0 && left > 2 && now-e.lapAt > 3 && e.first("fuelplan") {
		if x, ok := e.saveTarget(f, s); ok {
			e.aw.saving = true
			e.call(now, pNormal, "fuel", 60, "save", x)
		} else if s.Short > 0 {
			e.call(now, pNormal, "fuel", 60, "fuelshort", s.amount(s.Short), fLaps(int(s.Laps)))
		} else {
			e.call(now, pNormal, "fuel", 60, "fuelok")
		}
	}
}

// clock covers time, laps and low fuel in any session.
func (e *Engineer) clock(f *Frame, now float64) {
	if f.TimeLeft >= 0 && e.pf.TimeLeft >= 0 {
		for _, m := range []float64{30, 15, 10, 5, 2} {
			if f.TimeLeft <= m*60 && e.pf.TimeLeft > m*60 {
				e.call(now, pNormal, "time", 40, "mins", fMins(int(m)))
			}
		}
	}
	if f.Race && f.LapsLeft >= 0 && f.LapsLeft != e.pf.LapsLeft && (f.LapsLeft == 10 || f.LapsLeft == 5 || f.LapsLeft == 3) && f.Lap > 0 {
		e.call(now, pNormal, "time", 40, "togo", fLaps(f.LapsLeft))
	}
	s := e.fuel(f)
	if !s.Known || f.InPit || (s.Need >= 0 && s.Short <= 0) {
		return
	}
	stint := fmt.Sprint(len(e.fuelLaps) > 0, int(e.pf.FuelCap))
	switch {
	case s.Laps < 1.15 && s.Laps+f.Pct < 2 && e.every(now, "boxnow"+stint, 200):
		e.call(now, pUrgent, "fuel", 20, "boxnow")
	case s.Laps >= 1.15 && s.Laps < 3 && e.every(now, "fuel3"+stint, 600):
		e.call(now, pUrgent, "fuel", 25, "fuellow", fLaps(int(s.Laps)))
	}
}

func (e *Engineer) pits(f *Frame, now float64) {
	p := &e.pf
	if f.InPit && !p.InPit && f.Speed > 5 {
		id := "limiter"
		if !f.HasLimiter || f.Limiter {
			id = "pitin"
		}
		m := e.line(id)
		if s := e.fuel(f); s.Known && s.Short > 0 && f.Race {
			m = append(m, e.line("need", s.amount(s.Short))...)
		}
		e.r.say(now, "engineer", pUrgent, "pit", 8, m)
	}
	if !f.InPit && p.InPit && f.Speed > 5 {
		var m []frag
		if f.HasLimiter && f.Limiter {
			m = e.line("limoff")
		}
		switch n, known := e.coming(f, 5); {
		case n > 0:
			m = append(m, e.line("outtraffic")...)
		case known && len(m) == 0:
			m = e.line("outclear")
		case len(m) == 0:
			m = e.line("out")
		}
		e.r.say(now, "engineer", pUrgent, "pit", 5, m)
	}
}

// rejoin predicts the class position after a stop, using live gaps to the cars behind.
func (e *Engineer) rejoin(f *Frame) (pos int, ok bool) {
	me := f.player()
	if me == nil || me.ClassPos < 1 {
		return 0, false
	}
	pos = me.ClassPos
	for i := range f.Cars {
		o := &f.Cars[i]
		if o.Player || o.Class != me.Class || o.ClassPos <= me.ClassPos || o.InPit {
			continue
		}
		if g := e.gap(o, me); g > 0 {
			ok = true
			if g < e.pitLoss() {
				pos++
			}
		}
	}
	return pos, ok
}

func (e *Engineer) stopLine(f *Frame) []frag {
	s := e.fuel(f)
	save, canSave := e.saveTarget(f, s)
	var m []frag
	switch {
	case !s.Known:
		m = e.line("fuelonly", fLitres(int(f.Fuel)))
	case !f.Race || s.Need < 0:
		m = e.line("stay", fLaps(int(s.Laps)))
	case s.Short <= 0:
		m = e.line("nostop")
	case canSave:
		return e.line("save", save)
	default:
		m = e.line("stop", fLaps(int(s.Laps)), s.amount(s.Short))
	}
	if p, ok := e.rejoin(f); ok && f.Race {
		m = append(m, e.line("rejoin", fPos(p))...)
		if busy, ok := e.rejoinTraffic(f, e.script.now); ok && busy {
			m = append(m, e.line("intraffic")...)
		} else if ok {
			m = append(m, e.line("inclear")...)
		}
	}
	return m
}

// ask answers a question clicked or spoken.
func (e *Engineer) ask(q string, now float64) {
	e.r.note(now, "you", q)
	if x := strings.ToLower(q); strings.Contains(x, "fuel") || strings.Contains(x, "energy") {
		e.askedFuel = now
	}
	e.r.say(now, "engineer", pUrgent, "answer", 15, e.answer(q))
}

func (e *Engineer) answer(q string) []frag {
	q = strings.ToLower(q)
	is := func(w ...string) bool {
		for _, x := range w {
			if strings.Contains(q, x) {
				return true
			}
		}
		return false
	}
	switch {
	case is("repeat", "say again"):
		if m := e.r.last; m != nil {
			return m.frags
		}
		return e.line("nothing")
	case is("quiet", "shut up", "stop talking"):
		e.quiet = true
		return e.line("quiet")
	case is("keep me informed", "keep me updated", "talk to me", "speak up"):
		e.quiet = false
		return e.line("talk")
	case is("radio check", "can you hear"):
		return e.line("copy")
	}
	if !e.have {
		return e.line("nodata")
	}
	f := &e.pf
	gap := func(behind bool) []frag {
		if m := e.gapLine(f, behind); m != nil {
			return m
		}
		return e.line("nogap")
	}
	switch {
	case is("damage"):
		if f.Damage < 0.5 {
			return e.line("nodamage")
		}
		if f.Sim == "iRacing" {
			return e.line("damagesecs", fSecs(int(f.Damage)))
		}
		return e.line("yesdamage")
	case is("box", "pit", "stop", "strategy", "undercut"):
		return e.stopLine(f)
	case is("fuel", "energy"):
		return e.fuelLine(f)
	case is("ahead", "front"):
		return gap(false)
	case is("behind"):
		return gap(true)
	case is("gap"):
		if m := append(e.gapLine(f, false), e.gapLine(f, true)...); len(m) > 0 {
			return m
		}
		return e.line("nogap")
	case is("losing", "corner", "where", "coach", "faster"):
		return e.tip(true)
	case is("position", "place", "what p"):
		if f.ClassPos > 0 && f.ClassPos != f.Pos {
			return e.line("posclass", fPos(f.ClassPos), fPos(f.Pos))
		}
		if f.Pos > 0 {
			return e.line("pos", fPos(f.Pos))
		}
		return e.line("nopos")
	case is("best"):
		b := f.BestLap
		if b <= 0 && e.coach.Ref != nil {
			b = e.coach.Ref.Time
		}
		if b <= 0 {
			return e.line("notime")
		}
		m := e.line("yourbest", fLap(b))
		if e.coach.Ideal > 15 && e.coach.Ideal < b-0.1 {
			m = append(m, e.line("ideal", fLap(e.coach.Ideal))...)
		}
		return m
	case is("last lap", "lap time"):
		if f.LastLap <= 0 {
			return e.line("notime")
		}
		return e.line("lastwas", fLap(f.LastLap))
	case is("tyre", "tire"):
		return e.tyreLine(f)
	case is("long", "left", "remaining", "to go"):
		if f.LapsLeft >= 0 {
			return e.line("left", fLaps(f.LapsLeft))
		}
		if f.TimeLeft >= 0 {
			return e.line("left", fMins(int(f.TimeLeft/60)))
		}
		return e.line("nolimit")
	case is("weather", "rain", "temperature", "track"):
		m := e.line("weather", fDeg(int(f.TrackT)), fDeg(int(f.AirT)))
		if f.Rain > 0.02 {
			m = append(m, e.line("raining")...)
		}
		return m
	}
	return e.line("what")
}
