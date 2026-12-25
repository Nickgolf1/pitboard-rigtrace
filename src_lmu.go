package main

import (
	"math"
	"strconv"
	"strings"
)

const lmuMax = 104

// Field order follows the game's own SharedMemoryInterface / InternalsPlugin headers (4-byte packing).
var (
	lmuWheel = newLayout(4).
			f64("defl", "ride", "susp", "brakeTemp", "brakePress", "rot", "latPatch", "lonPatch", "latGround", "lonGround", "camber", "latForce", "lonForce", "load", "grip", "pressure").
			vec("temp").f64("wear").bytes(16, "terrain").b("surface", "flat", "detached", "radius").
			f64("vdefl", "wheelY", "toe", "carcass").vec("inner").f32("optimal").b("cmpIdx", "cmpType").bytes(18, "exp")
	lmuTel = newLayout(4).
		i32("id").f64("dt", "et").i32("lap").f64("lapStart").bytes(64, "vehicle", "track").
		vec("pos", "vel", "acc", "ori0", "ori1", "ori2", "locRot", "locRotAcc").i32("gear").
		f64("rpm", "water", "oil", "clutchRpm", "uThr", "uBrk", "uSteer", "uClutch", "thr", "brk", "steer", "clutch",
			"shaft", "f3", "r3", "wing", "fRide", "rRide", "drag", "fDown", "rDown", "fuel", "maxRpm").
		b("stops", "overheat", "partsOff", "lights").bytes(8, "dents").f64("impactET", "impactMag").vec("impactPos").
		f64("torque").i32("sector").b("limiter", "gears", "fCmp", "rCmp").f64("fuelCap").
		b("fFlap", "rFlap", "rFlapLegal", "ign").bytes(18, "fCmpName", "rCmpName").b("limAvail", "antiStall").bytes(2, "unused").
		f32("wheelRange").f64("rearBias", "turbo").add(4, 4, 3, "p2g").f32("physRange").
		f64("deltaBest", "battery", "ebTorque", "ebRpm", "ebTemp", "ebWater").
		b("ebState", "lapInvalid", "abs", "tc", "limActive", "wiper", "tcL", "tcM", "tcS", "tcSM", "tcC", "tcCM", "absL", "absM",
			"map", "mapM", "mig", "migM", "fArb", "fArbM", "rArb", "rArbM", "lico", "limSteps").
		f32("regen", "soc", "ve", "gapCarA", "gapCarB", "gapPlA", "gapPlB").bytes(30, "model").b("cls", "champ").bytes(20, "exp").
		add(lmuWheel.size(), 4, 4, "wheels")
	lmuVeh = newLayout(4).
		i32("id").bytes(32, "driver").bytes(64, "vehicle").i16("laps").b("sector", "finish").
		f64("dist", "pathLat", "edge", "bs1", "bs2", "best", "ls1", "ls2", "last", "cs1", "cs2").i16("stops", "penalties").
		b("player", "control", "inPits", "place").bytes(32, "class").f64("behindNext").i32("lapsNext").f64("behindLead").i32("lapsLead").
		f64("lapStart").vec("pos", "vel", "acc", "ori0", "ori1", "ori2", "locRot", "locRotAcc").
		b("lights", "pitState", "scored", "phase").i32("quali").f64("into", "est").bytes(24, "pitGroup").
		b("flag", "yellow", "countLap", "garage").bytes(16, "upgrade").f32("pitDist", "blS1", "blS2").u64("steam").
		bytes(32, "file").i16("attack").b("fuelFrac", "drs").bytes(4, "exp")
	lmuInfo = newLayout(4).
		bytes(64, "track").i32("session").f64("et", "end").i32("maxLaps").f64("lapDist").bytes(8, "stream").i32("num").
		b("phase", "yellow").bytes(3, "sectorFlag").b("light", "reds", "realtime").bytes(32, "player").bytes(64, "plr").
		f64("cloud", "rain", "air", "trackT").vec("wind").f64("minWet", "maxWet").b("mode", "pw").i16("port").i32("ip", "maxPl").
		bytes(32, "server").f32("startET").f64("avgWet").f32("left", "tod").b("fixed", "gripLvl", "sky", "tlPen", "tlPt").
		bytes(187, "exp").bytes(8, "vehPtr")
	lmuAll = newLayout(4).
		add(4, 4, 16, "events").i32("version").f32("ffb").add(4, 4, 6, "appHead").bytes(1, "optLoc").bytes(31, "optPage").bytes(204, "appExp").
		bytes(260, "p1", "p2", "p3", "p4", "p5").
		add(lmuInfo.size(), 4, 1, "info").bytes(12, "streamSize").add(lmuVeh.size(), 4, lmuMax, "veh").bytes(65536, "streamData").
		add(lmuTelHdr, 1, 1, "active").add(lmuTel.size(), 4, lmuMax, "tel")
)

const lmuTelHdr = 3 // activeVehicles, playerVehicleIdx, playerHasVehicle

type lmu struct {
	lastDist, lastAt float64
	lastID           int
}

func (s *lmu) name() string    { return "Le Mans Ultimate" }
func (s *lmu) mapping() string { return "LMU_Data" }
func (s *lmu) extra() []string { return nil }
func (s *lmu) sizeHint() int   { return lmuAll.size() }

func classPace(c string) float64 {
	c = strings.ToUpper(c)
	for i, k := range []string{"HYPER", "LMP2", "P2", "LMP3", "P3", "GTE", "GT3", "GT4"} {
		if strings.Contains(c, k) {
			return []float64{1, 2, 2, 3, 3, 4, 5, 6}[i]
		}
	}
	return 0
}

func (s *lmu) parse(b []byte, _ [][]byte, now float64) *Frame {
	if len(b) < lmuAll.at["tel"]+lmuTel.size() {
		return nil
	}
	in := view{b, lmuAll.at["info"], lmuInfo}
	n := in.i32("num")
	if n < 1 || n > lmuMax {
		return nil
	}
	f := newFrame("Le Mans Ultimate")
	hdr := lmuAll.at["active"]
	active, pi, hasV := rdU8(b, hdr), rdU8(b, hdr+1), rdU8(b, hdr+2) != 0
	if !hasV || pi >= lmuMax {
		return nil
	}
	tel := func(i int) view { return view{b, lmuAll.at["tel"] + i*lmuTel.size(), lmuTel} }
	me := tel(pi)
	id := me.i32("id")
	f.Stamp = me.f64("et", 0)
	f.Track, f.TrackLen = in.str("track", 64), in.f64("lapDist", 0)
	f.CarName = me.str("model", 30)
	if f.CarName == "" {
		f.CarName = me.str("vehicle", 64)
	}
	ses := in.i32("session")
	switch {
	case ses >= 10:
		f.SessionName, f.Race = "Race", true
	case ses == 9:
		f.SessionName = "Warm-up"
	case ses >= 5:
		f.SessionName = "Qualifying"
	default:
		f.SessionName = "Practice"
	}
	f.SessionKey = "lmu/" + f.Track + "/" + strconv.Itoa(ses)
	phase := in.u8("phase", 0)
	f.Green = phase == 5
	f.Formation = f.Race && phase < 5 // grid, formation lap, start lights
	f.FCY = phase == 6
	f.Red = phase == 7
	f.Checkered = phase == 8
	f.HasSectors = true
	for i := 0; i < 3 && f.Green; i++ {
		// in lap order. 1 is a local yellow; other values have been seen meaning "no flag"
		f.SecFlag[i] = in.u8("sectorFlag", i) == 1
		f.Yellow = f.Yellow || f.SecFlag[i]
	}
	v := func(n string) float64 { return me.f64(n, 0) }
	f.Speed = math.Hypot(me.f64("vel", 0), me.f64("vel", 2))
	f.RPM, f.Gear, f.Throttle, f.Brake = v("rpm"), me.i32("gear"), v("uThr"), v("uBrk")
	f.Fuel, f.FuelCap = v("fuel"), v("fuelCap")
	if ve := me.f32("ve", 0); ve > 0.0001 && ve <= 1 {
		f.Energy = ve
	}
	f.HasLimiter = me.u8("limAvail", 0) != 0
	f.Limiter = me.u8("limiter", 0) != 0 || me.u8("limActive", 0) != 0
	f.Overheat = me.u8("overheat", 0) != 0
	for i := 0; i < 8; i++ {
		f.Damage += float64(me.u8("dents", i))
	}
	for i := 0; i < 4; i++ {
		w := view{b, me.o("wheels") + i*lmuWheel.size(), lmuWheel}
		f.TyreTemp[i] = (w.f64("inner", 0)+w.f64("inner", 1)+w.f64("inner", 2))/3 - 273.15
		f.TyreWear[i] = w.f64("wear", 0)
		f.Puncture[i] = w.u8("flat", 0) != 0
		f.BrakeTemp[i] = w.f64("brakeTemp", 0)
		f.TyreOpt += w.f32("optimal", 0) / 4
	}
	f.TyreLive = true
	f.Wet = max(0, min(1, in.f64("avgWet", 0)))
	if n := strings.ToLower(me.str("fCmpName", 18)); n != "" {
		f.KnowTyres, f.OnWets = true, strings.Contains(n, "wet") || strings.Contains(n, "rain")
	}
	f.AirT, f.TrackT, f.Rain, f.HasWeather = in.f64("air", 0), in.f64("trackT", 0), in.f64("rain", 0), true
	if end := in.f64("end", 0); end > 0 && end < 1e6 {
		f.TimeLeft = math.Max(0, end-in.f64("et", 0))
	}
	telByID := map[int]view{}
	for i := 0; i < min(active, lmuMax); i++ {
		t := tel(i)
		telByID[t.i32("id")] = t
	}
	px, pz, py := me.f64("pos", 0), me.f64("pos", 2), me.f64("pos", 1)
	classCount := map[string][]int{}
	for i := 0; i < n; i++ {
		c := view{b, lmuAll.at["veh"] + i*lmuVeh.size(), lmuVeh}
		car := Car{ID: c.i32("id"), Name: c.str("driver", 32), Class: c.str("class", 32), Pos: c.u8("place", 0),
			Laps: c.i16("laps"), InPit: c.u8("inPits", 0) != 0 || (c.u8("pitState", 0) >= 2 && c.u8("pitState", 0) <= 4), // 2 entering, 3 stopped, 4 leaving. 5 is seen on cars out on track
			Last: c.f64("last", 0), Best: c.f64("best", 0)}
		car.ClassPace = classPace(car.Class)
		car.Sector = (c.u8("sector", 0) + 2) % 3 // the game counts them 1, 2, 0
		if f.TrackLen > 0 {
			car.Pct = max(0, c.f64("dist", 0)/f.TrackLen) // a little below zero in some garages
		}
		if t, ok := telByID[car.ID]; ok {
			car.Speed = math.Hypot(t.f64("vel", 0), t.f64("vel", 2))
			// Columns of the orientation matrix are the car's axes in world space:
			// local +x is the driver's left, +z is the rear.
			dx, dy, dz := t.f64("pos", 0)-px, t.f64("pos", 1)-py, t.f64("pos", 2)-pz
			lx := me.f64("ori0", 0)*dx + me.f64("ori1", 0)*dy + me.f64("ori2", 0)*dz
			lz := me.f64("ori0", 2)*dx + me.f64("ori1", 2)*dy + me.f64("ori2", 2)*dz
			car.X, car.Z, car.HasXY = -lx, -lz, math.Abs(dy) < 4
		} else {
			car.Speed = -1
		}
		if car.ID == id {
			car.Player = true
			f.Lap, f.Pos, f.InPit, f.Sector = car.Laps, car.Pos, car.InPit, car.Sector
			f.BrakeMax = 850
			if car.ClassPace > 0 && car.ClassPace <= 2 { // carbon brakes
				f.BrakeMax = 1000
			}
			f.LastLap, f.BestLap = car.Last, car.Best
			f.Blue = c.u8("flag", 0) == 6
			f.Penalties = c.i16("penalties")
			// countLap 2 means the game is still counting this lap's time. The other flag also gets set
			// when the lap stands, so a lap is only deleted when the game says both.
			f.LapValid = me.u8("lapInvalid", 0) == 0 || c.u8("countLap", 0) == 2
			f.Driving = in.u8("realtime", 0) != 0 && c.u8("control", 0) == 0
			if ml := in.i32("maxLaps"); ml > 0 && ml < 10000 {
				f.LapsLeft = max(0, ml-car.Laps)
			}
			// Scoring only updates about five times a second, so carry the car forward by its speed.
			d := c.f64("dist", 0)
			if d != s.lastDist || id != s.lastID {
				s.lastDist, s.lastAt, s.lastID = d, now, id
			}
			if f.TrackLen > 0 {
				p := (d + f.Speed*math.Min(now-s.lastAt, 0.3)) / f.TrackLen
				f.Pct = math.Max(0, math.Min(0.99999, p))
			}
			car.Pct = f.Pct
		}
		f.Cars = append(f.Cars, car)
		classCount[car.Class] = append(classCount[car.Class], car.Pos)
	}
	for i := range f.Cars {
		c := &f.Cars[i]
		c.ClassPos = 1
		for _, p := range classCount[c.Class] {
			if p < c.Pos {
				c.ClassPos++
			}
		}
		if c.Player {
			f.ClassPos = c.ClassPos
		}
	}
	f.NumCars = n
	return f
}
