package main

import (
	"encoding/binary"
	"math"
	"testing"
)

type buf []byte

func (b buf) f64(o int, v float64) { binary.LittleEndian.PutUint64(b[o:], math.Float64bits(v)) }
func (b buf) f32(o int, v float64) {
	binary.LittleEndian.PutUint32(b[o:], math.Float32bits(float32(v)))
}
func (b buf) i32(o, v int)        { binary.LittleEndian.PutUint32(b[o:], uint32(int32(v))) }
func (b buf) str(o int, s string) { copy(b[o:], s) }

func sides(t *testing.T, f *Frame) (l, r int) {
	t.Helper()
	var s Spotter
	for i := 0; i < 20; i++ {
		s.tick(f, float64(i)*0.02, func(string) {})
	}
	return s.l.n, s.r.n
}

func TestLMU(t *testing.T) {
	b := make(buf, lmuAll.size())
	in, veh, tel := lmuAll.at["info"], lmuAll.at["veh"], lmuAll.at["tel"]
	b.str(in, "Monza")
	b.i32(in+lmuInfo.at["session"], 10)
	b.i32(in+lmuInfo.at["num"], 3)
	b.f64(in+lmuInfo.at["lapDist"], 5793)
	b.f64(in+lmuInfo.at["et"], 600)
	b.f64(in+lmuInfo.at["end"], 3600)
	b[in+lmuInfo.at["phase"]], b[in+lmuInfo.at["realtime"]] = 5, 1
	b[lmuAll.at["active"]], b[lmuAll.at["active"]+1], b[lmuAll.at["active"]+2] = 3, 1, 1
	// Heading is world +x. Local rear (+z) is world -x; local left (+x) follows from right-handed axes with y up.
	ori := [3][3]float64{{0, 0, -1}, {0, 1, 0}, {1, 0, 0}}       // rows: world x, y, z of the local axes
	at := [][3]float64{{100, 0, 53}, {100, 0, 50}, {140, 0, 50}} // car 0 is +3 m in world z
	for i := 0; i < 3; i++ {
		v, m := veh+i*lmuVeh.size(), tel+i*lmuTel.size()
		b.i32(v, 7+i)
		b.i32(m, 7+i)
		b.str(v+lmuVeh.at["class"], "GT3")
		b[v+lmuVeh.at["place"]] = byte(i + 1)
		b.f64(v+lmuVeh.at["dist"], 1000+float64(i))
		for a := 0; a < 3; a++ {
			b.f64(m+lmuTel.at["pos"]+8*a, at[i][a])
			for c := 0; c < 3; c++ {
				b.f64(m+lmuTel.at["ori"+string(rune('0'+a))]+8*c, ori[a][c])
			}
		}
		b.f64(m+lmuTel.at["vel"]+16, -60)
		b.f64(m+lmuTel.at["fuel"], 44)
	}
	b[veh+lmuVeh.size()+lmuVeh.at["player"]] = 1
	b[veh+lmuVeh.size()+lmuVeh.at["sector"]] = 2 // the game's number for the middle one
	b[in+lmuInfo.at["sectorFlag"]+2] = 1
	b[veh+lmuVeh.size()+lmuVeh.at["pitState"]] = 5 // seen on cars at full speed
	b[veh+2*lmuVeh.size()+lmuVeh.at["pitState"]] = 2
	b.f64(in+lmuInfo.at["avgWet"], 0.5)
	b.str(tel+lmuTel.size()+lmuTel.at["fCmpName"], "Wet")
	f := (&lmu{}).parse(b, nil, 1)
	if f == nil || !f.Driving || !f.Race || f.Fuel != 44 || f.TimeLeft != 3000 || f.Pos != 2 || f.ClassPos != 2 {
		t.Fatalf("bad frame %+v", f)
	}
	if f.InPit || !f.Cars[2].InPit {
		t.Error("wrong about who's in the pits")
	}
	if !f.HasSectors || f.Sector != 1 || f.SecFlag != [3]bool{2: true} || !f.Yellow || f.Wet != 0.5 || !f.OnWets || !f.KnowTyres {
		t.Errorf("sector %d flags %v wet %v %v", f.Sector, f.SecFlag, f.Wet, f.OnWets)
	}
	if c := f.Cars[2]; math.Abs(c.Z-40) > .01 || math.Abs(c.X) > .01 {
		t.Errorf("car ahead at %v,%v", c.X, c.Z)
	}
	if l, r := sides(t, f); l != 1 || r != 0 { // local left axis is world +z here
		t.Errorf("sides %d,%d want 1,0", l, r)
	}
}

func TestEVO(t *testing.T) {
	g, p, s := make(buf, 8192), make(buf, 800), make(buf, 2048)
	g.i32(evoG.at["status"], 2)
	g[evoG.at["valid"]], g[evoG.at["active"]] = 1, 3
	g.f32(evoG.at["fuel"], 30)
	p.f32(28, 200)
	// left wheels at z=+0.8, front axle at x=+1.3: right-hand side is -z
	for w, c := range [][2]float64{{1.3, .8}, {1.3, -.8}, {-1.3, .8}, {-1.3, -.8}} {
		p.f32(420+12*w, 500+c[0])
		p.f32(420+12*w+8, 200+c[1])
	}
	for i, c := range [][2]float64{{480, 200}, {500, 200}, {501, 197}} {
		g.f32(evoG.at["coords"]+12*i, c[0])
		g.f32(evoG.at["coords"]+12*i+8, c[1])
	}
	s.str(evoSt.at["track"], "imola")
	s.str(evoSt.at["name"], "Race 1")
	f := (&evo{}).parse(g, [][]byte{p, s}, 0)
	if f == nil || !f.Driving || !f.Race || f.Track != "imola" || f.Fuel != 30 || len(f.Cars) != 3 {
		t.Fatalf("bad frame %+v", f)
	}
	if c := f.Cars[1]; math.Abs(c.Z+20) > .01 {
		t.Errorf("car behind z %v", c.Z)
	}
	if l, r := sides(t, f); l != 0 || r != 1 {
		t.Errorf("sides %d,%d want 0,1", l, r)
	}
}

func TestIRacing(t *testing.T) {
	b := make(buf, 40000)
	info := "---\nWeekendInfo:\n TrackDisplayName: Spa\n TrackLength: 6.93 km\n WeekendOptions:\n  IncidentLimit: 17\nSessionInfo:\n Sessions:\n - SessionNum: 0\n   SessionType: Practice\n - SessionNum: 1\n   SessionType: Race\n" +
		"DriverInfo:\n DriverCarIdx: 1\n DriverTires:\n - TireIndex: 0\n   TireCompoundType: \"Hard\"\n - TireIndex: 1\n   TireCompoundType: \"Wet\"\n Drivers:\n - CarIdx: 0\n   UserName: Pace Car\n   CarIsPaceCar: 1\n - CarIdx: 1\n   UserName: Me: Myself\n   CarClassShortName: GT3\n   CarScreenName: Test GT3\n   CarIsPaceCar: 0\n - CarIdx: 2\n   UserName: Rival\n   CarClassShortName: GT3\n"
	b.i32(4, 1)
	b.i32(12, 1)
	b.i32(16, len(info))
	b.i32(20, 200)
	b.str(200, info)
	vars := []struct {
		n   string
		typ int
		v   []float64
	}{{"SessionNum", 2, []float64{1}}, {"IsOnTrack", 1, []float64{1}}, {"Speed", 4, []float64{50}}, {"CarLeftRight", 2, []float64{4}}, {"FuelLevel", 4, []float64{33}},
		{"SessionFlags", 3, []float64{0x80000000 | 0x8}}, {"TrackWetness", 2, []float64{4}}, {"PlayerTireCompound", 2, []float64{1}}, {"SessionTimeRemain", 5, []float64{1200}}, {"CarIdxTrackSurface", 2, []float64{3, 3, 3}}, {"CarIdxClassPosition", 2, []float64{0, 2, 1}}}
	b.i32(24, len(vars))
	b.i32(28, 2000)
	b.i32(32, 2)
	b.i32(48, 5)
	b.i32(52, 30000)
	b.i32(64, 6) // newer buffer
	b.i32(68, 20000)
	off := 0
	for i, v := range vars {
		h := 2000 + 144*i
		b.i32(h, v.typ)
		b.i32(h+4, off)
		b.i32(h+8, len(v.v))
		b.str(h+16, v.n)
		for _, x := range v.v {
			switch v.typ {
			case 1:
				b[20000+off] = byte(x)
				off++
			case 2:
				b.i32(20000+off, int(x))
				off += 4
			case 3:
				binary.LittleEndian.PutUint32(b[20000+off:], uint32(x))
				off += 4
			case 4:
				b.f32(20000+off, x)
				off += 4
			case 5:
				b.f64(20000+off, x)
				off += 8
			}
		}
	}
	f := (&iracing{}).parse(b, nil, 0)
	if f == nil || f.Track != "Spa" || f.TrackLen != 6930 || !f.Race || !f.Driving || f.Fuel != 33 || !f.Yellow || f.TimeLeft != 1200 || f.IncidentLimit != 17 {
		t.Fatalf("bad frame %+v", f)
	}
	if f.Wet != 0.5 || !f.OnWets || !f.KnowTyres || f.HasSectors {
		t.Errorf("wet %v on wets %v", f.Wet, f.OnWets)
	}
	if len(f.Cars) != 2 || f.player() == nil || f.player().Name != "Me: Myself" || f.CarName != "Test GT3" {
		t.Errorf("cars %+v", f.Cars)
	}
	if l, r := sides(t, f); l != 1 || r != 1 {
		t.Errorf("sides %d,%d", l, r)
	}
}

func TestJunk(t *testing.T) { // half-written or unexpected memory must never crash
	b := make([]byte, 400000)
	for i := range b {
		b[i] = byte(i*7919 + i>>5)
	}
	for _, n := range []int{0, 50, 112, 5000, 400000} {
		(&iracing{}).parse(b[:n], nil, 0)
		(&lmu{}).parse(b[:n], nil, 0)
		(&evo{}).parse(b[:n], [][]byte{b[:min(n, 800)], b[:min(n, 100)]}, 0)
	}
}
