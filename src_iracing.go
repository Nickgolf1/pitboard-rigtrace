package main

import (
	"regexp"
	"strconv"
	"strings"
)

// iRacing describes its own variables in shared memory, so this keeps working
// when they add new ones.
type irVar struct{ typ, off, count int }
type iracing struct {
	infoVer  int
	vars     map[string]irVar
	varsN    int
	cars     map[int]Car
	me       int
	track    string
	trackLen float64
	carName  string
	sessions map[int]string
	incLimit int
	tyre     int
	wets     map[int]bool // tyre choices: true for a wet
}

func (s *iracing) name() string    { return "iRacing" }
func (s *iracing) mapping() string { return `Local\IRSDKMemMapFileName` }
func (s *iracing) extra() []string { return nil }
func (s *iracing) sizeHint() int   { return 0 }

func (s *iracing) parse(b []byte, _ [][]byte, _ float64) *Frame {
	if len(b) < 112 || rdI32(b, 4)&1 == 0 {
		return nil
	}
	nv, vo, nb := rdI32(b, 24), rdI32(b, 28), rdI32(b, 32)
	if nv <= 0 || nv > 4096 || nb < 1 || nb > 4 {
		return nil
	}
	if v := rdI32(b, 12); v != s.infoVer || s.cars == nil {
		n, o := rdI32(b, 16), rdI32(b, 20)
		if o > 0 && n > 0 && o+n <= len(b) {
			s.readInfo(rdStr(b, o, n))
			s.infoVer = v
		}
	}
	if s.vars == nil || s.varsN != nv {
		s.vars, s.varsN = map[string]irVar{}, nv
		for i := 0; i < nv; i++ {
			h := vo + i*144
			s.vars[rdStr(b, h+16, 32)] = irVar{rdI32(b, h), rdI32(b, h+4), rdI32(b, h+8)}
		}
	}
	best, base := -1, 0
	for i := 0; i < nb; i++ {
		if t := rdI32(b, 48+16*i); t > best {
			best, base = t, rdI32(b, 52+16*i)
		}
	}
	num := func(n string, i int) float64 {
		v, ok := s.vars[n]
		if !ok || i >= v.count {
			return 0
		}
		o := base + v.off
		switch v.typ {
		case 0, 1:
			return float64(rdU8(b, o+i))
		case 2:
			return float64(rdI32(b, o+4*i))
		case 3:
			return float64(rdU32(b, o+4*i))
		case 4:
			return rdF32(b, o+4*i)
		case 5:
			return rdF64(b, o+8*i)
		}
		return 0
	}
	n := func(name string) float64 { return num(name, 0) }
	has := func(name string) bool { _, ok := s.vars[name]; return ok }
	f := newFrame("iRacing")
	f.Stamp = float64(best)
	f.Track, f.TrackLen, f.CarName = s.track, s.trackLen, s.carName
	sn := int(n("SessionNum"))
	f.SessionName = s.sessions[sn]
	f.Race = strings.Contains(strings.ToLower(f.SessionName), "race")
	f.SessionKey = "ir/" + s.track + "/" + strconv.Itoa(sn) + "/" + strconv.Itoa(int(n("SessionUniqueID")))
	f.Driving = n("IsOnTrack") != 0 && n("IsReplayPlaying") == 0
	state := int(n("SessionState"))
	f.Green = state == 4
	f.Formation = f.Race && state < 4
	f.Lap, f.Pct = max(0, int(n("LapCompleted"))), n("LapDistPct")
	f.Speed, f.RPM, f.Gear = n("Speed"), n("RPM"), int(n("Gear"))
	f.Throttle, f.Brake = n("Throttle"), n("Brake")
	f.Fuel = n("FuelLevel")
	if p := n("FuelLevelPct"); p > 0.01 {
		f.FuelCap = f.Fuel / p
	}
	f.LastLap, f.BestLap = n("LapLastLapTime"), n("LapBestLapTime")
	if t := n("SessionTimeRemain"); t >= 0 && t < 604000 {
		f.TimeLeft = t
	}
	if l := int(n("SessionLapsRemainEx")); has("SessionLapsRemainEx") && l < 32000 {
		f.LapsLeft = l
	}
	f.InPit = n("OnPitRoad") != 0
	f.HasLimiter = true
	ew := uint32(n("EngineWarnings"))
	f.Limiter = ew&0x10 != 0
	f.Overheat = ew&0x01 != 0
	fl := uint32(n("SessionFlags"))
	f.Checkered = fl&0x1 != 0
	f.White = fl&0x2 != 0
	f.Yellow = fl&(0x8|0x100) != 0
	f.FCY = fl&(0x4000|0x8000) != 0
	f.Red = fl&0x10 != 0
	f.Blue = fl&0x20 != 0
	f.Black = fl&(0x10000|0x20000) != 0
	f.Repair = fl&0x100000 != 0
	if has("CarLeftRight") {
		f.HasSides = true
		switch int(n("CarLeftRight")) {
		case 2:
			f.Left = 1
		case 3:
			f.Right = 1
		case 4:
			f.Left, f.Right = 1, 1
		case 5:
			f.Left = 2
		case 6:
			f.Right = 2
		}
	}
	for i, w := range []string{"LF", "RF", "LR", "RR"} {
		f.TyreTemp[i] = (n(w+"tempCL") + n(w+"tempCM") + n(w+"tempCR")) / 3
		if has(w + "wearM") {
			f.TyreWear[i] = min(n(w+"wearL"), n(w+"wearM"), n(w+"wearR"))
		}
	}
	f.AirT, f.TrackT, f.HasWeather = n("AirTemp"), n("TrackTempCrew"), true
	f.Rain = n("Precipitation")
	if w := n("TrackWetness"); w >= 1 { // 1 dry to 7 extremely wet
		f.Wet = min(1, (w-1)/6)
	}
	if len(s.wets) > 0 && has("PlayerTireCompound") {
		f.OnWets, f.KnowTyres = s.wets[int(n("PlayerTireCompound"))]
	}
	f.Damage = n("PitRepairLeft") + n("PitOptRepairLeft")
	f.Incidents, f.IncidentLimit = int(n("PlayerCarMyIncidentCount")), s.incLimit
	f.Pos, f.ClassPos = int(n("PlayerCarPosition")), int(n("PlayerCarClassPosition"))
	for i := 0; i < 64; i++ {
		c, ok := s.cars[i]
		if !ok || (num("CarIdxTrackSurface", i) < 0 && i != s.me) {
			continue
		}
		c.Laps, c.Pct = int(num("CarIdxLapCompleted", i)), num("CarIdxLapDistPct", i)
		c.Pos, c.ClassPos = int(num("CarIdxPosition", i)), int(num("CarIdxClassPosition", i))
		c.InPit = num("CarIdxOnPitRoad", i) != 0
		c.Last, c.Best = num("CarIdxLastLapTime", i), num("CarIdxBestLapTime", i)
		c.Speed = -1
		if i == s.me {
			c.Player, c.Speed = true, f.Speed
			c.Laps, c.Pct = f.Lap, f.Pct
		}
		f.Cars = append(f.Cars, c)
	}
	f.NumCars = len(f.Cars)
	return f
}

var reNum = regexp.MustCompile(`[\d.]+`)

func (s *iracing) readInfo(y string) {
	s.cars, s.sessions, s.incLimit, s.wets = map[int]Car{}, map[int]string{}, 0, map[int]bool{}
	section, inDrivers, sess := "", false, -1
	cur, skip := Car{ID: -1}, false
	flush := func() {
		if cur.ID >= 0 && !skip {
			s.cars[cur.ID] = cur
		}
		cur, skip = Car{ID: -1}, false
	}
	for _, line := range strings.Split(y, "\n") {
		t := strings.TrimRight(line, "\r ")
		if t == "" {
			continue
		}
		if t[0] != ' ' && strings.HasSuffix(t, ":") {
			flush()
			section, inDrivers = strings.TrimSuffix(t, ":"), false
			continue
		}
		k, v, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "- ")), ":")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		atoi := func() int { i, _ := strconv.Atoi(reNum.FindString(v)); return i }
		switch section {
		case "WeekendInfo":
			switch k {
			case "TrackDisplayName":
				s.track = v
			case "TrackConfigName":
				if v != "" {
					s.track += " " + v
				}
			case "TrackLength":
				km, _ := strconv.ParseFloat(reNum.FindString(v), 64)
				if strings.Contains(v, "mi") {
					km *= 1.609344
				}
				s.trackLen = km * 1000
			case "IncidentLimit":
				s.incLimit = atoi()
			}
		case "SessionInfo":
			if k == "SessionNum" {
				sess = atoi()
			} else if k == "SessionType" {
				s.sessions[sess] = v
			}
		case "DriverInfo":
			if k == "DriverCarIdx" {
				s.me = atoi()
			}
			if k == "Drivers" {
				inDrivers = true
			}
			switch k {
			case "TireIndex":
				s.tyre = atoi()
			case "TireCompoundType":
				s.wets[s.tyre] = strings.Contains(strings.ToLower(v), "wet")
			}
			if !inDrivers {
				continue
			}
			switch k {
			case "CarIdx":
				flush()
				cur.ID = atoi()
			case "UserName":
				cur.Name = v
			case "CarNumber":
				cur.Num = v
			case "CarClassShortName":
				cur.Class = v
			case "CarClassEstLapTime":
				cur.ClassPace, _ = strconv.ParseFloat(reNum.FindString(v), 64)
			case "CarScreenName":
				if cur.ID == s.me {
					s.carName = v
				}
			case "CarIsPaceCar", "IsSpectator":
				if v == "1" {
					skip = true
				}
			}
		}
	}
	flush()
}
