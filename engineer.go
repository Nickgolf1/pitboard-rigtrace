package main

import (
	"fmt"
	"math"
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

	lap       int
	lapAt     float64
	lapFuel   float64
	lapEnergy float64
	lapPit    bool
	fuelLaps  []float64
	engyLaps  []float64
	times     []float64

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
}

func newEngineer(r *Radio, cfg func() Config, st *Store) *Engineer {
	e := &Engineer{r: r, cfg: cfg, store: st, beep: func() {}}
	e.reset()
	return e
}

func (e *Engineer) reset() {
	e.cars, e.said, e.once, e.flagAt = map[int]*carTrack{}, map[string]float64{}, map[string]bool{}, map[string]float64{}
	e.fuelLaps, e.engyLaps, e.times = nil, nil, nil
	e.lap, e.posSaid, e.posNow, e.idA, e.idB = -1, 0, 0, -99, -99
	e.gapA, e.gapB, e.lapGapA, e.lapGapB, e.trendA, e.trendB, e.dmg, e.wearSaid = 0, 0, 0, 0, 0, 0, 0, 100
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

func (e *Engineer) tick(f *Frame, now float64) {
	c := e.cfg()
	if f.SessionKey != e.key {
		e.key = f.SessionKey
		e.reset()
		e.started = now
	}
	ck := f.Sim + "|" + f.Track + "|" + f.CarName
	if ck != e.carKey || e.coach == nil {
		e.carKey = ck
		e.coach = newCoach(f.TrackLen)
		if t := e.store.load(ck); t != nil && len(t.T) == e.coach.n+1 {
			e.coach.setRef(t)
			e.coach.refIsSaved = true
		}
	}
	if !e.have {
		e.pf, e.have, e.dmg, e.lapEnergy, e.lapFuel = *f, true, f.Damage, f.Energy, f.Fuel
	}
	if f.Driving && e.greeted != e.key {
		e.greeted = e.key
		who := "Radio"
		if c.Driver != "" {
			who = c.Driver + ", radio"
		}
		e.r.say(now, pNormal, "hello", 20, "%s check. %s at %s. I'm with you.", who, orStr(f.SessionName, "Session"), orStr(f.Track, "the track"))
	}
	if c.Spotter {
		e.sp.tick(f, now, e.r)
	} else {
		e.sp = Spotter{}
	}
	e.timing(f, now)
	if f.Driving {
		done := e.coach.tick(f, now)
		e.laps(f, now, done)
		if c.Engineer {
			e.flags(f, now)
			e.car(f, now)
			e.traffic(f, now)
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
	busy := f.Brake > 0.15 || e.sp.l.n > 0 || e.sp.r.n > 0
	e.r.tick(now, f.Driving && busy && c.QuietInCorners)
}

func orStr(a, b string) string {
	if a == "" {
		return b
	}
	return a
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
			t = &carTrack{slot: -1, prev: c.Pct, prevAt: now, speed: c.Speed}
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
		e.lapPit = true
	}
	if clean {
		e.pendClean = true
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
			co.analyse() // compare with the old best before replacing it
			old := co.Corners
			co.Prev = co.Ref
			seg := co.bestSeg
			co.setRef(co.Last)
			if len(old) == len(co.Corners) {
				for i := range old {
					co.Corners[i].Loss, co.Corners[i].V, co.Corners[i].RefV, co.Corners[i].Why = old[i].Loss, old[i].V, old[i].RefV, old[i].Why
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
	e.lapGapA, e.lapGapB, e.lapIDA, e.lapIDB = e.gapA, e.gapB, e.idA, e.idB
	if !c.Engineer || e.quiet || f.InPit || f.Lap < 1 {
		return
	}
	if f.Race {
		if f.Checkered {
			return
		}
		if pb {
			e.r.say(now, pNormal, "lap", 12, "%s, that's your best lap.", lapStr(t))
		} else if c.LapTimes && t > 15 {
			e.r.say(now, pChatter, "lap", 10, "%s.", lapStr(t))
		}
		if c.GapEvery > 0 && f.Lap%c.GapEvery == 0 {
			if s := e.gapText(f, f.Lap/c.GapEvery%2 == 0); s != "" {
				e.r.say(now, pNormal, "gaps", 15, "%s", s)
			}
		}
		if c.CoachInRace && !pb && e.pendClean {
			if w := e.coach.worst(); w != nil {
				e.r.say(now, pChatter, "coach", 15, "%s", e.coach.tip())
			}
		}
		return
	}
	switch {
	case t <= 15:
	case !e.pendClean:
		e.r.say(now, pNormal, "lap", 15, "%s, but it won't count as a clean lap.", lapStr(t))
	case pb:
		e.r.say(now, pNormal, "lap", 15, "%s, new best. Nice lap.", lapStr(t))
	default:
		d := ""
		if x := t - e.coach.Ref.Time; x > 0.05 {
			d = ", " + secs(x) + " off your best"
		}
		e.r.say(now, pNormal, "lap", 15, "%s%s.", lapStr(t), d)
		if c.Coach && e.coach.worst() != nil {
			e.r.say(now, pChatter, "coach", 25, "%s", e.coach.tip())
		}
	}
}

func (e *Engineer) rival(f *Frame, id int) *Car {
	for i := range f.Cars {
		if f.Cars[i].ID == id {
			return &f.Cars[i]
		}
	}
	return nil
}

func (e *Engineer) gapText(f *Frame, behind bool) string {
	if behind && e.gapB > 0 {
		s := fmt.Sprintf("Gap behind, %s", secs(e.gapB))
		if e.trendB < -0.15 && e.gapB < e.lapGapB+0.15 {
			s += fmt.Sprintf(", they're catching you by %s a lap", secs(e.trendB))
		} else if e.trendB > 0.15 && e.gapB > e.lapGapB-0.15 {
			s += ", you're pulling away"
		}
		return s + "."
	}
	if !behind && e.gapA > 0 {
		s := fmt.Sprintf("Gap ahead, %s", secs(e.gapA))
		if e.trendA < -0.15 && e.gapA < e.lapGapA+0.15 {
			s += fmt.Sprintf(", you're gaining %s a lap", secs(e.trendA))
			if n := math.Ceil(e.gapA / -e.trendA); n <= 15 && e.gapA > 1 && (e.lapsToGo(f) < 0 || n < e.lapsToGo(f)) {
				s += fmt.Sprintf(". You'll be with them in about %s", plural(int(n), "lap"))
			}
		} else if e.trendA > 0.15 && e.gapA > e.lapGapA-0.15 {
			s += fmt.Sprintf(", losing %s a lap", secs(e.trendA))
		}
		return s + "."
	}
	return ""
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
func (s fuelState) unit(x float64) string {
	if s.Energy {
		return fmt.Sprintf("%.0f percent energy", math.Ceil(x))
	}
	return fmt.Sprintf("%.1f litres", x)
}

func (e *Engineer) fuelText(f *Frame) string {
	s := e.fuel(f)
	if !s.Known {
		if f.Fuel <= 0 {
			return "I've got no fuel reading yet."
		}
		return fmt.Sprintf("%.1f litres in the tank. I need a full lap to work out your usage.", f.Fuel)
	}
	w := "Fuel"
	if s.Energy {
		w = "Energy"
	}
	t := fmt.Sprintf("%s for %.1f laps, using %s a lap.", w, s.Laps, s.unit(s.PerLap))
	if !s.Energy {
		t = fmt.Sprintf("%.1f litres, that's %.1f laps at %.1f a lap.", f.Fuel, s.Laps, s.PerLap)
	}
	if s.Need >= 0 && f.Race {
		if s.Short > 0 {
			t += fmt.Sprintf(" You're short by %s to the end.", s.unit(s.Short))
		} else {
			t += " You're good to the end."
		}
	}
	return t
}

func (e *Engineer) flags(f *Frame, now float64) {
	p := &e.pf
	edge := func(k string, on, was bool, prio int, gap float64, text string) {
		if on && !was && now-e.flagAt[k] > gap || (on && !was && e.flagAt[k] == 0) {
			e.flagAt[k] = now
			e.r.say(now, prio, k, 6, "%s", text)
		}
	}
	edge("red", f.Red, p.Red, pUrgent, 20, "Red flag, red flag. Slow down.")
	edge("fcy", f.FCY, p.FCY, pUrgent, 15, "Full course yellow. Hold position, no overtaking.")
	if !f.FCY {
		edge("yellow", f.Yellow, p.Yellow, pUrgent, 15, "Yellow flag. Watch for trouble.")
	}
	if p.FCY && !f.FCY && f.Green {
		e.r.say(now, pUrgent, "fcy", 5, "Green, green. Go go go.")
	} else if p.Yellow && !f.Yellow && !f.FCY && now-e.flagAt["yellow"] > 3 {
		e.r.say(now, pNormal, "yellow", 5, "Yellow's gone. Track is clear.")
	}
	edge("blue", f.Blue, p.Blue, pUrgent, 20, "Blue flag. Faster car coming through.")
	edge("black", f.Black, p.Black, pUrgent, 30, "Black flag. You've got a penalty to serve.")
	edge("repair", f.Repair, p.Repair, pUrgent, 30, "Meatball flag. We have to pit for repairs.")
	if f.Race && f.Green && !p.Green && f.Lap == 0 {
		e.r.say(now, pUrgent, "green", 4, "Green, green, green!")
	}
	if f.Race && f.Lap > 0 && (f.White || f.LapsLeft == 1) && !f.Checkered && e.first("white") {
		e.r.say(now, pUrgent, "last", 10, "Last lap. Bring it home.")
	}
	// the flag flies when the leader finishes; our race ends when we next cross the line
	if f.Race && f.Checkered && e.lap > 0 && now-e.lapAt < 5 && e.first("flag") {
		pos := f.ClassPos
		if pos < 1 {
			pos = f.Pos
		}
		t := "Good job."
		if pos == 1 {
			t = "You won it! Brilliant drive!"
		} else if pos <= 3 {
			t = "That's a podium. Great drive!"
		}
		e.r.say(now, pUrgent, "last", 15, "Chequered flag. P%d. %s", max(1, pos), t)
	}
	if f.Penalties > p.Penalties {
		e.r.say(now, pUrgent, "pen", 10, "You've picked up a penalty. That's %d to serve.", f.Penalties)
	}
	if d := f.Incidents - p.Incidents; d > 0 {
		t := fmt.Sprintf("That's %dx. %d total", d, f.Incidents)
		if f.IncidentLimit > 0 {
			t += fmt.Sprintf(", limit is %d", f.IncidentLimit)
		}
		pr := pChatter
		if f.IncidentLimit > 0 && f.IncidentLimit-f.Incidents <= 4 {
			pr, t = pUrgent, t+". Careful now"
		}
		e.r.say(now, pr, "inc", 8, "%s.", t)
	}
	if !f.LapValid && p.LapValid && !f.InPit && !f.Race && !e.quiet {
		e.r.say(now, pNormal, "invalid", 6, "Track limits, that lap won't count.")
	}
}

func (e *Engineer) car(f *Frame, now float64) {
	p := &e.pf
	names := []string{"front left", "front right", "rear left", "rear right"}
	for i, n := range names {
		if f.Puncture[i] && !p.Puncture[i] {
			e.r.say(now, pUrgent, "punct", 15, "Puncture, %s. Bring it in.", n)
		}
	}
	if f.Overheat && !p.Overheat && e.every(now, "heat", 60) {
		e.r.say(now, pUrgent, "heat", 15, "Engine's overheating. Get out of the dirty air and lift early.")
	}
	if f.Damage < e.dmg {
		e.dmg = f.Damage // repaired
	}
	if f.Damage > e.dmg+0.5 {
		e.dmg = f.Damage
		if e.every(now, "dmg", 12) {
			t := "We've picked up some damage. See how it feels."
			if f.Sim == "iRacing" {
				t = fmt.Sprintf("We've got damage. About %.0f seconds of repairs.", f.Damage)
			}
			e.r.say(now, pUrgent, "dmg", 12, "%s", t)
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
				pr := pNormal
				if lim <= 25 {
					pr = pUrgent
				}
				e.r.say(now, pr, "wear", 25, "Tyres are down to %d percent. Worst is the %s.", pc, names[li])
			}
		}
	}
	if !f.HasWeather || e.quiet {
		return
	}
	if f.Rain > 0.02 && p.Rain <= 0.02 && e.every(now, "rain", 120) {
		e.r.say(now, pUrgent, "rain", 15, "It's starting to rain. Careful on the brakes.")
	} else if f.Rain <= 0.01 && p.Rain > 0.01 && e.every(now, "dry", 120) {
		e.r.say(now, pNormal, "rain", 15, "Rain's stopped.")
	}
	if e.startTrackT == 0 {
		e.startTrackT = f.TrackT
	} else if d := f.TrackT - e.startTrackT; math.Abs(d) >= 5 {
		w := "up"
		if d < 0 {
			w = "down"
		}
		e.startTrackT = f.TrackT
		e.r.say(now, pChatter, "temp", 40, "Track temperature's gone %s five degrees, it's %.0f now.", w, f.TrackT)
	}
}

func (e *Engineer) traffic(f *Frame, now float64) {
	me := f.player()
	if me == nil || f.TrackLen <= 0 || f.InPit {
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
		// stopped or crawling car ahead
		if f.Speed > 30 && m > 20 && m < 350 && o.Speed >= 0 && o.Speed < 9 && now-e.started > 20 && f.Lap > 0 && e.every(now, fmt.Sprint("slow", o.ID), 30) && e.every(now, "slow", 8) {
			e.r.say(now, pUrgent, "slow", 3, "Slow car ahead. Careful.")
		}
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
				txt := orStr(o.Class, "Faster car") + " behind"
				if n > 1 {
					txt = fmt.Sprintf("%d faster cars behind", n)
				}
				e.r.say(now, pUrgent, "fast", 3, "%s, %s back. Hold your line.", txt, secs(t))
			}
		}
	}
}

func (e *Engineer) race(f *Frame, now float64) {
	pos := f.ClassPos
	if pos < 1 {
		pos = f.Pos
	}
	if pos < 1 || f.Checkered {
		return
	}
	if e.posSaid == 0 {
		e.posSaid, e.posNow = pos, pos
	}
	if pos != e.posNow {
		e.posNow, e.posAt = pos, now
	}
	if e.posNow != e.posSaid && now-e.posAt > 3 && !e.quiet && !f.InPit {
		if e.posNow < e.posSaid {
			e.r.say(now, pNormal, "pos", 8, "%s P%d.", []string{"Good job, that's", "Nice move.", "Well done, up to"}[f.Lap%3], e.posNow)
		} else {
			e.r.say(now, pNormal, "pos", 8, "Down to P%d. Keep your head.", e.posNow)
		}
		e.posSaid = e.posNow
	}
	if e.quiet || f.Lap < 1 || f.InPit {
		return
	}
	if e.gapB > 0 && e.gapB < 0.8 && e.sp.l.n+e.sp.r.n == 0 && e.first(fmt.Sprint("press", e.idB)) {
		e.r.say(now, pNormal, "press", 5, "Car behind is right with you, %s.", secs(e.gapB))
	}
	for i := range f.Cars { // rivals pitting
		o := &f.Cars[i]
		t := e.cars[o.ID]
		if t == nil || o.Player {
			continue
		}
		if o.InPit && !t.inPit && (o.ID == e.idA || o.ID == e.idB) && !f.InPit {
			w := "ahead"
			if o.ID == e.idB {
				w = "behind"
			}
			e.r.say(now, pNormal, "rivalpit", 8, "Car %s is pitting.", w)
		}
		t.inPit = o.InPit
	}
	s := e.fuel(f)
	if !s.Known {
		return
	}
	left := e.lapsToGo(f)
	if len(e.fuelLaps)+len(e.engyLaps) >= 2 && s.Need >= 0 && left > 2 && e.first("fuelplan") {
		if s.Short > 0 {
			n := int(math.Floor(s.Laps))
			e.r.say(now, pNormal, "fuel", 25, "Fuel check. You're short by %s. You need to stop within %s.", s.unit(s.Short), plural(n, "lap"))
		} else {
			e.r.say(now, pNormal, "fuel", 25, "Fuel check. You're good to the end.")
		}
	}
}

// clock covers time, laps and low fuel in any session.
func (e *Engineer) clock(f *Frame, now float64) {
	if f.TimeLeft >= 0 && e.pf.TimeLeft >= 0 {
		for _, m := range []float64{30, 15, 10, 5, 2} {
			if f.TimeLeft <= m*60 && e.pf.TimeLeft > m*60 {
				e.r.say(now, pNormal, "time", 25, "%.0f minutes to go.", m)
			}
		}
	}
	if f.Race && f.LapsLeft >= 0 && f.LapsLeft != e.pf.LapsLeft && (f.LapsLeft == 10 || f.LapsLeft == 5 || f.LapsLeft == 3) && f.Lap > 0 {
		e.r.say(now, pNormal, "time", 20, "%s to go.", plural(f.LapsLeft, "lap"))
	}
	s := e.fuel(f)
	if !s.Known || f.InPit || (s.Need >= 0 && s.Short <= 0) {
		return
	}
	stint := fmt.Sprint(len(e.fuelLaps) > 0, int(e.pf.FuelCap))
	switch {
	case s.Laps < 1.15 && s.Laps+f.Pct < 2 && e.every(now, "boxnow"+stint, 200):
		e.r.say(now, pUrgent, "fuel", 20, "Box this lap, box box. You're about to run out of fuel.")
	case s.Laps >= 1.15 && s.Laps < 3 && e.every(now, "fuel3"+stint, 600):
		e.r.say(now, pUrgent, "fuel", 25, "Fuel's getting low, about %.1f laps left.", s.Laps)
	}
}

func (e *Engineer) pits(f *Frame, now float64) {
	p := &e.pf
	if f.InPit && !p.InPit && f.Speed > 5 {
		t := "Pit limiter"
		if !f.HasLimiter || f.Limiter {
			t = "In the pit lane. Watch your speed"
		}
		if s := e.fuel(f); s.Known && s.Short > 0 && f.Race {
			t += ". We need at least " + s.unit(s.Short)
		}
		e.r.say(now, pUrgent, "pit", 8, "%s.", t)
	}
	if !f.InPit && p.InPit && f.Speed > 5 {
		if f.HasLimiter && f.Limiter {
			e.r.say(now, pUrgent, "pit", 4, "Pit exit. Limiter off.")
		} else {
			e.r.say(now, pNormal, "pit", 6, "You're out. Tyres are cold, take care.")
		}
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
			if g < e.cfg().PitLoss {
				pos++
			}
		}
	}
	return pos, ok
}

func (e *Engineer) stopText(f *Frame) string {
	s, t := e.fuel(f), ""
	switch {
	case !s.Known:
		t = "I need a full lap of fuel data before I can plan a stop."
	case !f.Race:
		return fmt.Sprintf("You can stay out for %.1f more laps on fuel.", s.Laps)
	case s.Need >= 0 && s.Short <= 0:
		t = "You don't need to stop for fuel."
	case s.Need >= 0:
		t = fmt.Sprintf("Stop within %s and add %s.", plural(int(s.Laps), "lap"), s.unit(s.Short))
	default:
		t = fmt.Sprintf("You've got %.1f laps of fuel.", s.Laps)
	}
	if p, ok := e.rejoin(f); ok && f.Race {
		t += fmt.Sprintf(" If you box now I expect you out around P%d.", p)
	}
	return t
}

// ask answers a question typed, clicked or spoken.
func (e *Engineer) ask(q string, now float64) {
	e.r.note(now, "you", q)
	e.r.say(now, pUrgent, "answer", 15, "%s", e.answer(q, now))
}

func (e *Engineer) answer(q string, now float64) string {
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
		return orStr(e.r.last, "Nothing to repeat.")
	case is("quiet", "shut up", "stop talking"):
		e.quiet = true
		return "Understood. Urgent calls only."
	case is("keep me informed", "keep me updated", "talk to me", "speak up"):
		e.quiet = false
		return "Copy, I'll keep you informed."
	case is("radio check", "can you hear"):
		return "Loud and clear."
	}
	if !e.have {
		return "I can hear you, but I'm not getting any data from the car yet."
	}
	f := &e.pf
	switch {
	case is("damage"):
		if f.Damage < 0.5 {
			return "The car looks fine from here."
		}
		if f.Sim == "iRacing" {
			return fmt.Sprintf("About %.0f seconds of repairs.", f.Damage)
		}
		return "There's some damage on the car."
	case is("box", "pit", "stop", "strategy"):
		return e.stopText(f)
	case is("fuel", "energy"):
		return e.fuelText(f)
	case is("ahead", "front"):
		return orStr(e.gapText(f, false), "I've no gap for a car ahead.")
	case is("behind"):
		return orStr(e.gapText(f, true), "I've no gap for a car behind.")
	case is("gap"):
		return orStr(strings.TrimSpace(e.gapText(f, false)+" "+e.gapText(f, true)), "I haven't got any gaps yet.")
	case is("losing", "corner", "where", "coach", "faster"):
		return e.coach.tip()
	case is("position", "place", "what p"):
		if f.ClassPos > 0 && f.ClassPos != f.Pos {
			return fmt.Sprintf("P%d in class, P%d overall.", f.ClassPos, f.Pos)
		}
		if f.Pos > 0 {
			return fmt.Sprintf("P%d of %d.", f.Pos, f.NumCars)
		}
		return "You've no position yet."
	case is("best"):
		b := f.BestLap
		if b <= 0 && e.coach.Ref != nil {
			b = e.coach.Ref.Time
		}
		t := "Your best is " + lapStr(b) + "."
		if e.coach.Ideal > 15 && e.coach.Ideal < b-0.05 {
			t += " Put your best corners together and there's a " + lapStr(e.coach.Ideal) + " in it."
		}
		return t
	case is("last lap", "lap time"):
		return "Last lap, " + lapStr(f.LastLap) + "."
	case is("tyre", "tire"):
		t := fmt.Sprintf("Fronts %.0f and %.0f degrees, rears %.0f and %.0f.", f.TyreTemp[0], f.TyreTemp[1], f.TyreTemp[2], f.TyreTemp[3])
		lo := 2.0
		for _, w := range f.TyreWear {
			if w > 0 {
				lo = math.Min(lo, w)
			}
		}
		if lo < 2 {
			t += fmt.Sprintf(" Worst one has %.0f percent left.", lo*100)
		}
		return t
	case is("long", "left", "remaining", "to go"):
		if f.LapsLeft >= 0 {
			return plural(f.LapsLeft, "lap") + " to go."
		}
		if f.TimeLeft >= 0 {
			t := fmt.Sprintf("%.0f minutes left", math.Floor(f.TimeLeft/60))
			if l := e.lapsToGo(f); l > 0 {
				t += fmt.Sprintf(", about %s", plural(int(math.Ceil(l)), "lap"))
			}
			return t + "."
		}
		return "There's no limit on this session that I can see."
	case is("weather", "rain", "temperature", "track"):
		t := fmt.Sprintf("Air is %.0f degrees, track is %.0f.", f.AirT, f.TrackT)
		if f.Rain > 0.02 {
			t += " It's raining."
		}
		return t
	}
	return "Say again? You can ask about fuel, gaps, position, tyres, damage, the pit stop, the weather or where you're losing time."
}
