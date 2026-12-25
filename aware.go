package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// This file is what the engineer and spotter know about everything around the car: trouble on track,
// who is coming, pit stops, tyres and the weather.

// LMU's yellows flicker off and on every second or two, so one isn't over until it's been gone this long.
const yellowHold = 4.0

// hazard is a stopped or crawling car. m is how far ahead of us it is in metres, negative when behind.
type hazard struct {
	id, sector int
	m, speed   float64
	now        bool // still there, rather than somewhere it was a moment ago
}

type aware struct {
	at        float64 // time of the last look, to add up seconds
	dt        float64
	greenAt   float64
	haz       []hazard
	yel       bool // a yellow that matters to us
	yelSec    int  // its sector, -1 unknown
	yelTold   bool
	yelOn     float64    // when it started to matter
	flagOn    [4]float64 // when each sector's yellow was last out
	past      [4]float64 // when we drove past the trouble in each sector, the last for an unknown one
	yelOff    float64
	calledAt  float64 // when a stopped car was last called
	fastAt    float64 // when we were last at speed
	slowFor   float64
	stuckAt   float64 // when we spun or stopped, 0 when moving
	holdAt    float64
	goSaid    bool
	saving    bool
	behindID  int // who we've been stuck behind, and for how many laps
	behindFor int
	cutLap    int
	stopLoss  float64 // our own last real stop
	repairs   bool
	rivals    []float64
	warmDue   bool
	hot       [2]float64
	brakes    float64
	wetFor    float64
	wetSaid   bool // told about the track being wet enough for wets
	slickSaid bool
	quali     int // lap we last helped on
}

// refV is how fast a car should be going at a point on the lap, 0 when unknown.
func (e *Engineer) refV(p float64) float64 {
	if c := e.coach; c != nil && c.Ref != nil && p >= 0 {
		return float64(c.Ref.V[min(c.n, int(p*float64(c.n)))])
	}
	return 0
}

// refT is how long the best lap takes from one point to another, 0 when unknown.
func (e *Engineer) refT(from, to float64) float64 {
	c := e.coach
	if c == nil || c.Ref == nil || from < 0 || to < 0 {
		return 0
	}
	at := func(p float64) float64 { return float64(c.Ref.T[min(c.n, int(p*float64(c.n)))]) }
	t := at(to) - at(from)
	if to < from {
		t += c.Ref.Time
	}
	return t
}

func onTrack(from, to float64) float64 { d := to - from; return d - math.Round(d) }

// watch looks for stopped and crawling cars.
func (e *Engineer) watch(f *Frame, now float64) {
	a := &e.aw
	a.dt = max(0, min(0.1, now-a.at))
	a.at = now
	if f.Green && !e.pf.Green || a.greenAt == 0 {
		a.greenAt = now
	}
	a.haz = a.haz[:0]
	me := f.player()
	if me == nil || f.TrackLen <= 0 {
		return
	}
	racing := f.Race && f.Green && !f.FCY
	settled := now-a.greenAt > 8 && now-e.started > 8 && !f.Formation // everyone has got off the line
	for i := range f.Cars {
		o := &f.Cars[i]
		t := e.cars[o.ID]
		if o.Player || t == nil || o.Pct < 0 {
			continue
		}
		lim := 5.0
		if racing {
			lim = max(9, min(22, e.refV(o.Pct)*0.4))
		}
		if o.InPit || o.Speed < 0 || o.Speed >= lim || !settled {
			t.crawl = 0
		} else {
			t.crawl += a.dt
		}
		if t.crawl > 0.7 {
			t.hazAt, t.hazPct = now, o.Pct
		}
		if t.crawl > 120 || t.hazAt == 0 || now-t.hazAt > 12 || o.InPit { // long parked, or long gone
			continue
		}
		a.haz = append(a.haz, hazard{o.ID, o.Sector, onTrack(f.Pct, t.hazPct) * f.TrackLen, o.Speed, t.crawl > 0.7})
	}
}

// trouble calls stopped cars ahead with the distance, in time to do something about it.
func (e *Engineer) trouble(f *Frame, now float64) {
	if f.InPit || f.Speed < 20 {
		return
	}
	var near *hazard
	n := 0
	for i := range e.aw.haz {
		h := &e.aw.haz[i]
		if !h.now || h.m < 30 || h.m > max(200, min(600, f.Speed*8)) {
			continue
		}
		n++
		if near == nil || h.m < near.m {
			near = h
		}
	}
	if near == nil {
		return
	}
	if t, ok := e.said[fmt.Sprint("slow", near.id)]; ok && now-t < 30 || !e.every(now, "slow", 6) {
		return
	}
	for _, h := range e.aw.haz { // one call covers all of them
		if h.now && h.m > 0 && h.m < near.m+300 {
			e.said[fmt.Sprint("slow", h.id)] = now
		}
	}
	e.aw.calledAt = now
	m := near.m - f.Speed*1.2 // where it will be by the time the distance is spoken
	id := "slowfar"
	switch {
	case m < 90:
		id = "slow"
	case n > 1:
		id = "pileup"
	case near.speed < 4:
		id = "stopped"
	}
	e.r.say(now, "engineer", pSpotter, "slow", 3, e.line(id, fFar(int(m)))) // can't wait for a straight
}

// yellowHere works out whether a yellow is for us: our sector or the next one, and not already behind us.
func (e *Engineer) yellowHere(f *Frame, now float64) (on bool, sector int) {
	past := &e.aw.past
	for s := range past { // forget once the flag's gone, or we've left that part of the track
		if f.Yellow && (s == 3 || f.SecFlag[s]) {
			e.aw.flagOn[s] = now
		}
		if now-e.aw.flagOn[s] > yellowHold || (s < 3 && f.Sector != s) || now-past[s] > 90 {
			past[s] = 0
		}
	}
	if !f.Yellow || f.FCY {
		return false, -1
	}
	if f.HasSectors {
		for k := 0; k < 2; k++ {
			s := (f.Sector + k) % 3
			if !f.SecFlag[s] {
				continue
			}
			found, ahead := false, false
			for _, h := range e.aw.haz {
				if h.sector == s {
					found = true
					ahead = ahead || h.m > 0
				}
			}
			if ahead || (!found && past[s] == 0) {
				return true, s
			}
			if past[s] == 0 && s == f.Sector {
				past[s] = now
			}
		}
		return false, -1
	}
	// no sectors from the sim: go by where the slow cars are, if we can see any
	if len(e.aw.haz) == 0 {
		return past[3] == 0, -1
	}
	for _, h := range e.aw.haz {
		if h.m > 0 && h.m < max(1000, f.TrackLen*0.3) {
			return true, -1
		}
	}
	if past[3] == 0 {
		past[3] = now
	}
	return false, -1
}

func (e *Engineer) yellows(f *Frame, now float64) {
	a := &e.aw
	on, sec := e.yellowHere(f, now)
	if !on {
		a.yelOn = 0
	} else if a.yelOn == 0 {
		a.yelOn = now
	}
	// when it could be behind us, take a moment to find the car first
	if on && !a.yel && (sec < 0 || sec == f.Sector) && now-a.yelOn < 1.5 && !slices.ContainsFunc(a.haz, func(h hazard) bool { return h.m > 0 }) {
		return
	}
	if on {
		a.yelOff = now
		if !a.yel || sec != a.yelSec {
			a.yel, a.yelSec = true, sec
			k := fmt.Sprint("yellow", sec)
			if now-a.calledAt < 5 && a.calledAt > 0 { // the stopped car itself has just been called
				a.yelTold = true
			} else if t := e.flagAt[k]; (t == 0 || now-t > 15) && !f.InPit {
				e.flagAt[k], a.yelTold = now, true
				id := "yellow"
				if sec >= 0 {
					id = fmt.Sprint("yellow", sec+1)
				}
				e.call(now, pUrgent, "yellow", 6, id)
			}
		}
		return
	}
	gone := !f.Yellow || (f.HasSectors && a.yelSec >= 0 && !f.SecFlag[a.yelSec])
	hold := 1.5
	if gone && !f.FCY {
		hold = yellowHold
	}
	if !a.yel || now-a.yelOff < hold {
		return
	}
	e.r.drop("yellow")
	if gone && a.yelTold && !f.FCY && !f.InPit { // when we've simply driven past it there's nothing to say
		e.call(now, pNormal, "yellow", 8, "yellowend")
	}
	a.yel, a.yelTold = false, false
}

// coming counts the cars that will reach us from behind within so many seconds. known is false when
// the sim doesn't say where the others are.
func (e *Engineer) coming(f *Frame, within float64) (n int, known bool) {
	for i := range f.Cars {
		o := &f.Cars[i]
		if o.Player || o.Pct < 0 || f.TrackLen <= 0 {
			continue
		}
		known = true
		t := e.cars[o.ID]
		if o.InPit || (t != nil && t.crawl > 0.7) {
			continue
		}
		if m := -onTrack(f.Pct, o.Pct) * f.TrackLen; m > 0 && m/max(15, o.Speed, e.refV(o.Pct)*0.9) < within {
			n++
		}
	}
	return n, known
}

// rejoinSafe talks us back on track after a spin.
func (e *Engineer) rejoinSafe(f *Frame, now float64, say func(id string)) {
	a := &e.aw
	if f.InPit || f.Formation || f.Checkered || f.Speed > 18 || !f.Driving {
		if f.Speed > 25 {
			a.fastAt = now
		}
		if f.InPit || f.Formation || f.Checkered || !f.Driving { // sitting on the grid isn't a spin
			a.fastAt = 0
		}
		a.slowFor, a.stuckAt, a.goSaid, a.holdAt = 0, 0, false, 0
		return
	}
	if a.stuckAt == 0 {
		if f.Speed > 8 || a.fastAt == 0 || now-a.fastAt > 20 {
			a.slowFor = 0
			return
		}
		if a.slowFor += a.dt; a.slowFor < 0.8 {
			return
		}
		a.stuckAt = now
	}
	if now-a.stuckAt > 60 {
		return
	}
	n, known := e.coming(f, 6)
	if !known {
		return
	}
	if n > 0 {
		n, _ = e.coming(f, 8) // count the ones just behind those too
		if a.holdAt == 0 || a.goSaid || now-a.holdAt > 5 {
			a.holdAt, a.goSaid = now, false
			say([]string{"hold1", "hold2", "hold"}[min(n, 3)-1])
		}
		return
	}
	if later, _ := e.coming(f, 7.5); later == 0 && !a.goSaid {
		a.goSaid = true
		say("go")
	}
}

// lapping warns about slower cars we're about to catch: another class, or someone a lap down.
func (e *Engineer) lapping(f *Frame, now float64) {
	me := f.player()
	if me == nil || f.InPit || f.Formation || f.FCY || !f.Race {
		return
	}
	mt := e.cars[me.ID]
	if mt == nil || mt.slot < 0 {
		return
	}
	n, first, class := 0, 0.0, false
	var group []*carTrack
	for i := range f.Cars {
		o := &f.Cars[i]
		t := e.cars[o.ID]
		if o.Player || t == nil || o.Pct < 0 || o.InPit || t.at[mt.slot] == 0 || t.crawl > 0.7 || onTrack(me.Pct, o.Pct) < 0 {
			continue
		}
		slower := me.ClassPace > 0 && o.ClassPace > me.ClassPace*1.015
		if !slower && !(o.Class == me.Class && float64(me.Laps-o.Laps)+me.Pct-o.Pct > 0.5) {
			continue
		}
		g := mt.at[mt.slot] - t.at[mt.slot]
		switch {
		case g > 3.2 && g < 20 && now-t.lapSaid > 45:
			t.far = true // seen from a distance, so we really are catching it
		case t.far && g > 0.4 && g <= 2.7:
			if first == 0 || g < first {
				first, class = g, slower
			}
		}
		if t.far && g > 0.4 && g < 5 {
			n++
			group = append(group, t)
		}
	}
	if first == 0 || !e.every(now, "lapping", 10) {
		return
	}
	for _, t := range group {
		t.far, t.lapSaid = false, now
	}
	switch {
	case n > 1:
		e.call(now, pUrgent, "lapping", 4, "slowern")
	case class:
		e.call(now, pUrgent, "lapping", 4, "slower", fGap(first))
	default:
		e.call(now, pUrgent, "lapping", 4, "backmarker", fGap(first))
	}
}

// ---- pit stops ----

type pitMemory struct {
	Loss float64 `json:"loss"`
}

func (s *Store) pitFile(k string) string {
	return strings.TrimSuffix(s.lapFile(k), ".json") + "-pit.json"
}

// stops times real pit stops, ours and our rivals', against the best lap over the same piece of track.
func (e *Engineer) stops(f *Frame, now float64) {
	me := f.player()
	if me == nil || !f.Race {
		return
	}
	for i := range f.Cars {
		o := &f.Cars[i]
		t := e.cars[o.ID]
		if t == nil || o.Pct < 0 || o.Class != me.Class {
			continue
		}
		switch {
		case o.InPit && !t.lane:
			t.lane, t.laneAt, t.lanePct, t.still = true, now, o.Pct, 0
			if o.Player {
				e.aw.repairs = f.Damage > 0.5 // a longer stop than usual
			}
			if t.newPit { // already in there when we first saw it
				t.laneAt = 0
			}
		case o.InPit:
			if o.Speed >= 0 && o.Speed < 1 {
				t.still += e.aw.dt
			}
		case t.lane:
			t.lane = false
			usual := e.refT(t.lanePct, o.Pct)
			loss := now - t.laneAt - usual
			if t.laneAt == 0 || usual <= 0 || usual > 60 || t.still < 2 || loss < 8 || loss > 150 || f.FCY || (o.Player && e.aw.repairs) {
				break
			}
			if o.Player {
				e.aw.stopLoss = loss
				if e.store.dir != "" && !strings.HasPrefix(e.carKey, "Demo") {
					e.store.write(e.store.pitFile(e.carKey), pitMemory{loss})
				}
			} else {
				e.aw.rivals = tail(append(e.aw.rivals, loss), 9)
			}
		}
		t.newPit = false
	}
}

// pitLoss is the time a stop costs: measured when we can, otherwise the setting.
func (e *Engineer) pitLoss() float64 {
	c := e.cfg()
	if c.AutoPit {
		if e.aw.stopLoss > 0 {
			return e.aw.stopLoss
		}
		if n := len(e.aw.rivals); n >= 2 {
			s := slices.Clone(e.aw.rivals)
			slices.Sort(s)
			return s[n/2]
		}
	}
	return c.PitLoss
}

// rejoinTraffic says whether we'd come out of the pits next to somebody.
func (e *Engineer) rejoinTraffic(f *Frame, now float64) (busy, ok bool) {
	me := f.player()
	lap := e.pace(f)
	if me == nil || lap < 15 {
		return false, false
	}
	mt := e.cars[me.ID]
	if mt == nil {
		return false, false
	}
	loss := e.pitLoss()
	for i := range f.Cars {
		o := &f.Cars[i]
		t := e.cars[o.ID]
		if o.Player || t == nil || o.InPit || o.Pct < 0 || t.slot < 0 || mt.at[t.slot] == 0 || t.crawl > 0.7 {
			continue
		}
		ok = true
		x := now - mt.at[t.slot] - loss // how far behind us it would be on the way out
		if x -= lap * math.Round(x/lap); math.Abs(x) < 1.5 {
			busy = true
		}
	}
	return busy, ok
}

// saveTarget is how much to save each lap to get home without stopping, when that's realistic.
func (e *Engineer) saveTarget(f *Frame, s fuelState) (frag, bool) {
	left := e.lapsToGo(f)
	if !f.Race || !s.Known || s.Short <= 0 || left < 3 || s.PerLap <= 0 {
		return frag{}, false
	}
	x := s.Short / left
	if x > s.PerLap*0.08 { // more than lifting and coasting can do
		return frag{}, false
	}
	return fSave(x, s.Energy), true
}

// windowOpen: we have to stop, and one stop from here would get us to the end.
func (e *Engineer) windowOpen(f *Frame) bool {
	s := e.fuel(f)
	left := e.lapsToGo(f)
	if !f.Race || !s.Known || len(e.fuelLaps)+len(e.engyLaps) < 2 || s.Short <= 0 || left < 3 {
		return false
	}
	if _, can := e.saveTarget(f, s); can {
		return false
	}
	full := f.FuelCap
	if s.Energy {
		full = 100
	}
	return full > 0 && s.Need <= full
}

// strategy is looked at once a lap, as we cross the line.
func (e *Engineer) strategy(f *Frame, now float64) {
	a := &e.aw
	if e.gapA > 0.2 && e.gapA < 2.5 && e.idA == a.behindID {
		a.behindFor++
	} else {
		a.behindFor = 0
	}
	a.behindID = e.idA
	s := e.fuel(f)
	if a.saving && s.Known && s.Short <= 0 {
		a.saving = false
		e.call(now, pNormal, "fuel", 40, "saved")
	}
	if !e.windowOpen(f) || s.Laps < 2 {
		return
	}
	busy, ok := e.rejoinTraffic(f, now)
	ahead := e.rival(f, e.idA)
	if a.behindFor >= 2 && ahead != nil && !ahead.InPit && ok && !busy && e.lapsToGo(f) > 5 && f.Lap-a.cutLap >= 5 {
		a.cutLap = f.Lap
		e.first("window" + fmt.Sprint(e.pitAt))
		e.call(now, pUrgent, "strategy", 25, "undercut")
		return
	}
	if e.first("window" + fmt.Sprint(e.pitAt)) {
		e.call(now, pNormal, "strategy", 60, "window")
	}
}

// ---- tyres, brakes and rain ----

func (e *Engineer) tyreCare(f *Frame, now float64) {
	a := &e.aw
	if f.TyreLive && f.TyreTemp[0] > 1 && !e.quiet {
		opt := f.TyreOpt
		if opt < 50 || opt > 130 {
			opt = 85
		}
		ax := [2]float64{(f.TyreTemp[0] + f.TyreTemp[1]) / 2, (f.TyreTemp[2] + f.TyreTemp[3]) / 2}
		cold := min(ax[0], ax[1])
		if (f.InPit || f.Formation) && cold < opt-32 {
			a.warmDue = true
		}
		if a.warmDue && !f.InPit && !f.Formation && cold > opt-25 { // LMU cars settle about 20 under the game's own best figure
			a.warmDue = false
			e.call(now, pNormal, "warm", 25, "tyreson")
		}
		for i, id := range []string{"hotfront", "hotrear"} {
			if ax[i] < opt+18 || f.InPit {
				a.hot[i] = 0
			} else if a.hot[i] += a.dt; a.hot[i] > 12 && e.every(now, id, 240) {
				e.call(now, pNormal, "hot", 30, id)
			}
		}
	}
	if f.BrakeMax > 0 {
		top := max(f.BrakeTemp[0], f.BrakeTemp[1], f.BrakeTemp[2], f.BrakeTemp[3])
		if top < f.BrakeMax || f.InPit {
			a.brakes = 0
		} else if a.brakes += a.dt; a.brakes > 5 && e.every(now, "hotbrakes", 180) {
			e.call(now, pUrgent, "brakes", 20, "hotbrakes")
		}
	}
	// when to change tyres for the weather
	if f.Wet < 0 || f.InPit {
		return
	}
	wets := f.OnWets || (!f.KnowTyres && a.wetSaid)
	switch {
	case !wets && f.Wet > 0.4, wets && f.Wet < 0.18:
		a.wetFor += a.dt
	default:
		a.wetFor = 0
	}
	if a.wetFor > 8 {
		a.wetFor = 0
		if !wets && !a.wetSaid {
			a.wetSaid, a.slickSaid = true, false
			e.call(now, pUrgent, "tyrecall", 30, "wets")
		} else if wets && !a.slickSaid {
			a.wetSaid, a.slickSaid = false, true
			e.call(now, pUrgent, "tyrecall", 30, "slicks")
		}
	}
	if f.Wet < 0.18 && !wets { // dried without us ever changing
		a.wetSaid = false
	}
}

// ---- qualifying, off unless asked for ----

func (e *Engineer) qualiHelp(f *Frame, now float64) {
	me := f.player()
	if !e.cfg().QualiHelp || f.Race || !strings.Contains(strings.ToLower(f.SessionName), "qual") || me == nil || f.InPit || f.Speed < 10 {
		return
	}
	mt := e.cars[me.ID]
	if mt == nil || mt.slot < 0 {
		return
	}
	usual := e.refT(0, f.Pct)
	if !e.lapPit && (usual < 5 || now-e.lapAt < usual*1.08) { // on a lap that counts: leave the driver alone
		return
	}
	ahead, others := 99.0, 0
	for i := range f.Cars {
		o := &f.Cars[i]
		t := e.cars[o.ID]
		if o.Player || t == nil || o.InPit || o.Pct < 0 || t.slot < 0 {
			continue
		}
		others++
		if onTrack(me.Pct, o.Pct) > 0 {
			if t.at[mt.slot] > 0 {
				ahead = min(ahead, mt.at[mt.slot]-t.at[mt.slot])
			}
		} else if mt.at[t.slot] > 0 && o.Speed > f.Speed*1.2 {
			if g := now - mt.at[t.slot]; g > 0.5 && g < 3 && e.every(now, "qbehind", 20) {
				e.call(now, pUrgent, "qbehind", 4, "qbehind", fGap(g))
			}
		}
	}
	if others == 0 || f.Pct < 0.8 || f.Pct > 0.93 || e.aw.quali == f.Lap+1 { // private qualifying: nobody to talk about
		return
	}
	e.aw.quali = f.Lap + 1
	if ahead < 5 {
		e.call(now, pUrgent, "quali", 8, "qwait", fGap(ahead))
	} else {
		e.call(now, pUrgent, "quali", 8, "qgo")
	}
}
