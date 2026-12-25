package main

import (
	"log"
	"math"
	"strings"
)

// AC EVO uses ordinary C alignment. Sub-structs have fixed sizes.
func evoGraphics() *layout {
	return newLayout(8).i32("packet", "status").u64("fa", "fb", "pa", "pb").add(2, 2, 1, "rpm").
		b("lim", "up", "down", "tc", "abs", "esc", "launch", "ign", "run", "kersCh", "wrongWay", "drs", "batCh", "maxKj", "maxCh").
		i16("kmh", "mph", "ms").f32("pitDelta").i16("gear").
		f32("rpmPct", "gas", "brake", "hand", "clutch", "steer", "ffb", "ffbMul", "waterPct", "waterBar", "fuelBar").b("water", "air").
		f32("oil", "oilBar", "exh", "gx", "gy", "gz", "turbo", "turboL", "turboP").i32("steerDeg").f32("curKm").i32("totKm", "driveS",
		"todH", "todM", "todS", "delta", "curLap", "predLap").f32("fuel", "fuelPct", "lPerKm", "kmPerL", "torque").i32("bhp").
		add(256, 4, 4, "tyres").f32("npos", "kers", "kersCur", "lock").add(128, 4, 1, "damage").i32("location").add(64, 4, 1, "pitInfo").
		f32("fuelUsed", "fuelLap", "fuelLaps", "batT", "batV", "iLkm", "iKmL", "gearWin").add(128, 4, 7, "elec").
		i32("laps", "pos", "drivers", "last", "best", "flag", "gflag", "gears", "engine").b("hasKers", "lastLap").bytes(33, "mode").
		f32("diffC", "diffP").i32("cutGain", "cutDist").f32("cutDelta").add(256, 4, 1, "session").add(256, 4, 1, "timing").
		add(4, 4, 8, "net").bytes(33, "first", "surname", "car").b("box", "pitLane", "valid").add(4, 4, 180, "coords").
		f32("gapA", "gapB").b("active").f32("perLap", "estLaps").add(64, 4, 1, "assist").f32("maxFuel", "maxTurbo").b("single")
}

var (
	evoG   = evoGraphics()
	evoSes = newLayout(8).bytes(33, "phase").bytes(15, "leftS").i32("leftMs").bytes(15, "wait").i32("total", "current", "lights")
	evoSt  = newLayout(8).bytes(15, "smv", "game").i32("session").bytes(33, "name").b("ev", "sid").i32("grip").f32("amb", "gnd").
		b("static", "timed", "online").i32("num").bytes(33, "nation").f32("lon", "lat").bytes(33, "track", "config").f32("len")
)

type evo struct{ flag, gflag int }

func (s *evo) name() string    { return "Assetto Corsa EVO" }
func (s *evo) mapping() string { return `Local\acevo_pmf_graphics` }
func (s *evo) extra() []string { return []string{`Local\acevo_pmf_physics`, `Local\acevo_pmf_static`} }
func (s *evo) sizeHint() int   { return evoG.size() }

func (s *evo) parse(g []byte, ex [][]byte, _ float64) *Frame {
	if len(ex) < 2 || len(g) < evoG.at["single"] || len(ex[0]) < 800 {
		return nil
	}
	p, st, v := ex[0], view{ex[1], 0, evoSt}, view{g, 0, evoG}
	f := newFrame("Assetto Corsa EVO")
	f.Stamp = float64(rdI32(p, 0))
	status := v.i32("status")
	if status == 0 {
		return nil
	}
	f.Driving = status == 2 && v.u8("box", 0) == 0
	f.Green = true
	f.Track = strings.TrimSpace(st.str("track", 33) + " " + st.str("config", 33))
	f.TrackLen, f.CarName = st.f32("len", 0), v.str("car", 33)
	f.SessionName = st.str("name", 33)
	f.Race = strings.Contains(strings.ToLower(f.SessionName), "race")
	f.SessionKey = "evo/" + f.Track + "/" + f.SessionName + "/" + f.CarName
	f.Speed = rdF32(p, 28) / 3.6
	f.Throttle, f.Brake, f.RPM, f.Gear = rdF32(p, 4), rdF32(p, 8), float64(rdI32(p, 20)), rdI32(p, 16)-1
	f.HasLimiter, f.Limiter = true, rdI32(p, 248) != 0
	f.Fuel, f.FuelCap = v.f32("fuel", 0), v.f32("maxFuel", 0)
	f.Pct, f.Lap = v.f32("npos", 0), max(0, v.i32("laps"))
	f.LastLap, f.BestLap = float64(max(0, v.i32("last")))/1000, float64(max(0, v.i32("best")))/1000
	f.LapValid = v.u8("valid", 0) != 0
	f.Pos, f.NumCars = v.i32("pos"), v.i32("drivers")
	f.ClassPos = f.Pos
	f.InPit = v.u8("pitLane", 0) != 0 || v.u8("box", 0) != 0
	f.GapAhead, f.GapBehind = math.Abs(v.f32("gapA", 0)), math.Abs(v.f32("gapB", 0))
	f.White = v.u8("lastLap", 0) != 0
	// What these numbers mean isn't published, so note them down until they've been matched to real flags.
	if a, b := v.i32("flag"), v.i32("gflag"); a != s.flag || b != s.gflag {
		s.flag, s.gflag = a, b
		log.Printf("AC EVO flag %d, session flag %d, lap %d at %.2f", a, b, f.Lap, f.Pct)
	}
	ses := view{g, evoG.at["session"], evoSes}
	if f.Race && strings.Contains(strings.ToLower(ses.str("phase", 33)), "formation") {
		f.Formation, f.Green = true, false
	}
	if ms := ses.i32("leftMs"); ms > 0 {
		f.TimeLeft = float64(ms) / 1000
	}
	if t := ses.i32("total"); t > 0 && t < 1000 {
		f.LapsLeft = max(0, t-f.Lap)
		f.TimeLeft = -1
	}
	f.TyreLive = true
	f.AirT, f.TrackT, f.HasWeather = rdF32(p, 288), rdF32(p, 292), true
	for i := 0; i < 5; i++ {
		f.Damage += rdF32(p, 224+4*i)
	}
	for i := 0; i < 4; i++ {
		f.TyreTemp[i] = rdF32(p, 152+4*i)
	}
	f.Cars = append(f.Cars, Car{ID: -1, Player: true, Name: v.str("first", 33) + " " + v.str("surname", 33), Pos: f.Pos,
		ClassPos: f.Pos, Laps: f.Lap, Pct: f.Pct, Speed: f.Speed})
	// Where the tyres touch the road gives this car's true position and heading.
	cp := func(w, a int) float64 { return rdF32(p, 420+12*w+4*a) }
	var fx, fz, rx, rz, cx, cy, cz float64
	for a, d := range []*float64{&cx, &cy, &cz} {
		*d = (cp(0, a) + cp(1, a) + cp(2, a) + cp(3, a)) / 4
	}
	fx, fz = (cp(0, 0)+cp(1, 0)-cp(2, 0)-cp(3, 0))/2, (cp(0, 2)+cp(1, 2)-cp(2, 2)-cp(3, 2))/2
	rx, rz = (cp(1, 0)+cp(3, 0)-cp(0, 0)-cp(2, 0))/2, (cp(1, 2)+cp(3, 2)-cp(0, 2)-cp(2, 2))/2
	fl, rl := math.Hypot(fx, fz), math.Hypot(rx, rz)
	if fl < 1 || rl < 0.8 {
		return f
	}
	n := min(60, v.u8("active", 0))
	pos := func(i, a int) float64 { return v.f32("coords", 3*i+a) }
	self, best := -1, 4.0
	for i := 0; i < n; i++ {
		if d := math.Hypot(pos(i, 0)-cx, pos(i, 2)-cz); d < best {
			self, best = i, d
		}
	}
	if self < 0 { // can't find ourselves, so positions can't be trusted: stay silent
		return f
	}
	for i := 0; i < n; i++ {
		dx, dy, dz := pos(i, 0)-cx, pos(i, 1)-cy, pos(i, 2)-cz
		if i == self || (pos(i, 0) == 0 && pos(i, 2) == 0) {
			continue
		}
		f.Cars = append(f.Cars, Car{ID: i, Speed: -1, HasXY: math.Abs(dy) < 5, X: (dx*rx + dz*rz) / rl, Z: (dx*fx + dz*fz) / fl, Pct: -1})
	}
	return f
}
