package main

import (
	"math"
	"math/rand"
	"sort"
	"strconv"
)

// demo is a small made-up race used to try the app without a sim, and to test it.
type demo struct {
	t, last  float64
	v        []float64 // speed by 2 m step
	cars     []demoCar
	rnd      *rand.Rand
	fuel     float64
	corner   [8]float64
	lapStart float64
	lastLap  float64
	best     float64
	wear     float64
	speed    float64
	brk, thr float64
	stop     float64
	pit      bool
	spunAt   float64
}
type demoCar struct {
	name, class             string
	pace, d, lat, latTarget float64
	lapT, last, best        float64
	broken                  bool // stopped at the side of the track for a moment
}

const demoLen, demoLaps = 2600.0, 12

func newDemo() *demo {
	d := &demo{rnd: rand.New(rand.NewSource(7)), fuel: 21, wear: 1, last: -1}
	n := int(demoLen / 2)
	d.v = make([]float64, n)
	for i := range d.v {
		d.v[i] = 74
	}
	for _, c := range [][3]float64{{310, 26, 70}, {620, 38, 90}, {980, 19, 40}, {1240, 31, 80}, {1430, 34, 60}, {1900, 23, 60}, {2240, 41, 110}} {
		for x := c[0]; x < c[0]+c[2]; x += 2 {
			d.v[int(x/2)%n] = math.Min(d.v[int(x/2)%n], c[1])
		}
	}
	for k := 0; k < 2; k++ {
		for i := 2*n - 1; i >= 0; i-- { // braking
			j := i % n
			nx := d.v[(j+1)%n]
			d.v[j] = math.Min(d.v[j], math.Sqrt(nx*nx+2*17*2))
		}
		for i := 0; i < 2*n; i++ { // acceleration
			j := i % n
			nx := (j + 1) % n
			a := 9.5 * (1 - d.v[j]/86)
			d.v[nx] = math.Min(d.v[nx], math.Sqrt(d.v[j]*d.v[j]+2*a*2))
		}
	}
	names := []string{"M. Okafor", "L. Brandt", "S. Ferri", "You", "T. Lindqvist", "J. Moreau", "P. Castell", "R. Hale", "K. Sato", "D. Novak"}
	pace := []float64{1.002, 0.994, 0.984, 1, 1.004, 1.006, 0.992, 0.985, 0.982, 0.978}
	for i, nm := range names {
		d.cars = append(d.cars, demoCar{name: nm, class: "GT3", pace: pace[i], d: -14 * float64(i), lat: float64(i%2)*5 - 2.5})
	}
	for i := 0; i < 3; i++ {
		d.cars = append(d.cars, demoCar{name: []string{"A. Reyes", "V. Holm", "C. Dubois"}[i], class: "Hypercar", pace: 1.13 - 0.01*float64(i), d: -900 - 60*float64(i)})
	}
	return d
}

func (d *demo) speedAt(x float64) float64 {
	n := len(d.v)
	return d.v[((int(x/2)%n)+n)%n]
}

func (d *demo) step(dt float64) *Frame {
	d.t += dt
	me := 3
	const start = 4.0
	running := d.t > start
	if d.t > 150 && d.spunAt == 0 { // someone well ahead stops, which brings out a yellow
		far, who := 9e9, -1
		for i := range d.cars {
			g := math.Mod(d.cars[i].d-d.cars[me].d+10*demoLen, demoLen)
			if i != me && g > 700 && g < min(far, 1500) {
				far, who = g, i
			}
		}
		if who >= 0 {
			d.cars[who].broken, d.spunAt = true, d.t
		}
	}
	for i := range d.cars {
		d.cars[i].broken = d.cars[i].broken && d.t < d.spunAt+25
	}
	for i := range d.cars {
		c := &d.cars[i]
		if !running {
			continue
		}
		pre := c.d
		v := d.speedAt(c.d) * c.pace
		if i == me {
			x := math.Mod(c.d+demoLen, demoLen)
			ci := int(x / demoLen * 8)
			v *= 1 - d.corner[ci]
			old := d.speed
			box := demoLen * 9 // one stop, at the end of lap 9
			d.pit = c.d > box-220 && c.d < box+160
			if d.pit {
				v = math.Min(v, 22)
				if c.d > box+20 && d.stop < 9 {
					v, d.stop = 0, d.stop+dt
					d.fuel = math.Min(d.fuel, 60) + dt*0.8
				}
			}
			for j := range d.cars { // tuck in rather than drive through someone
				g := d.cars[j].d - c.d
				g -= demoLen * math.Round(g/demoLen)
				if j != i && g > 0 && g < 9 && math.Abs(d.cars[j].lat-c.lat) < 1.9 {
					v *= 0.97
				}
			}
			d.speed += math.Max(-20*dt, math.Min(9.5*dt*(1.1-d.speed/86), v-d.speed))
			v = d.speed
			acc := (v - old) / dt
			d.brk, d.thr = 0, 0
			if acc < -3 {
				d.brk = math.Min(1, -acc/18)
			} else {
				d.thr = math.Max(0, math.Min(1, 0.5+acc/6))
			}
			d.fuel = math.Max(0, d.fuel-v*dt*1.92/demoLen)
			d.wear -= v * dt * 0.018 / demoLen
		} else {
			v = math.Min(v, 8.5*(d.t-start)+1)
			// once alongside, get the pass done one way or the other
			if g := c.d - d.cars[me].d; math.Abs(g-demoLen*math.Round(g/demoLen)) < 9 && d.t > 12 {
				if c.pace > 0.998 {
					v += 1.7
				} else {
					v -= 1.7
				}
			}
			// don't drive through whoever is directly in front
			for j := range d.cars {
				g := d.cars[j].d - c.d
				g -= demoLen * math.Round(g/demoLen)
				if j != i && g > 0 && g < 7 && math.Abs(d.cars[j].lat-c.lat) < 1.9 {
					v *= 0.97
				}
			}
			if c.broken {
				v = 0
			}
			c.lat += math.Max(-2.5*dt, math.Min(2.5*dt, c.latTarget-c.lat))
		}
		c.d += v * dt
		if math.Floor(c.d/demoLen) > math.Floor(pre/demoLen) {
			if pre > 0 {
				c.last = d.t - c.lapT
				if c.best == 0 || c.last < c.best {
					c.best = c.last
				}
			}
			c.lapT = d.t
			if i == me {
				for k := range d.corner {
					d.corner[k] = math.Abs(d.rnd.NormFloat64()) * 0.012
				}
				if int(c.d/demoLen) == 3 {
					d.corner[3] = 0.09
				}
			} else {
				c.pace *= 1 + d.rnd.NormFloat64()*0.003
			}
		}
	}
	// anyone close to the player moves off line to go past
	for i := range d.cars {
		c := &d.cars[i]
		if i == me {
			continue
		}
		g := c.d - d.cars[me].d
		g -= demoLen * math.Round(g/demoLen)
		if math.Abs(g) < 30 {
			c.latTarget = 3.1
			if i%3 != 1 {
				c.latTarget = -3.1
			}
			c.latTarget += d.cars[me].lat
		} else {
			c.latTarget = 0
		}
	}
	m := d.cars[me]
	f := newFrame("Demo race")
	f.Stamp, f.Driving, f.Race, f.Green = d.t, true, true, running
	f.Formation = !running
	f.Track, f.TrackLen, f.CarName, f.SessionName, f.SessionKey = "Demo Circuit", demoLen, "Demo GT3", "Race", "demo"
	f.Lap, f.Pct = max(0, int(math.Floor(m.d/demoLen))), math.Mod(m.d+demoLen, demoLen)/demoLen
	f.Speed, f.Brake, f.Throttle, f.Gear = d.speed, d.brk, d.thr, 1+int(d.speed/14)
	f.RPM = 4500 + math.Mod(d.speed, 14)/14*3500
	f.Fuel, f.FuelCap, f.LastLap, f.BestLap = d.fuel, 60, m.last, m.best
	f.LapsLeft = max(0, demoLaps-f.Lap)
	f.Checkered = f.Lap >= demoLaps
	f.White = f.LapsLeft == 1
	f.AirT, f.TrackT, f.HasWeather = 21, 29-d.t/120, true
	if d.t > 330 {
		f.Rain = math.Min(0.3, (d.t-330)/200)
	}
	f.Yellow = d.spunAt > 0 && d.t > d.spunAt+1 && d.t < d.spunAt+25
	f.TyreLive, f.Wet = true, math.Max(0, math.Min(1, (d.t-330)/300))
	f.HasLimiter, f.InPit, f.Limiter = true, d.pit, d.pit && d.speed < 24
	for i := range f.TyreTemp {
		f.TyreTemp[i] = 55 + 32*(1-math.Exp(-d.t/60)) + float64(i%2)*3
		f.TyreWear[i] = d.wear - 0.02*float64(i%2)
	}
	order := make([]int, len(d.cars))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return d.cars[order[a]].d > d.cars[order[b]].d })
	cp := map[string]int{}
	for p, i := range order {
		c := d.cars[i]
		cp[c.class]++
		g := c.d - m.d
		g -= demoLen * math.Round(g/demoLen)
		car := Car{ID: i, Num: strconv.Itoa(10 + i), Name: c.name, Class: c.class, ClassPace: classPace(c.class), Pos: p + 1, ClassPos: cp[c.class],
			Laps: int(math.Floor(c.d / demoLen)), Pct: math.Mod(c.d+10*demoLen, demoLen) / demoLen, Speed: d.speedAt(c.d) * c.pace,
			InPit:  i == me && d.pit,
			Player: i == me, Last: c.last, Best: c.best, HasXY: true, X: c.lat - m.lat, Z: g}
		if i == me {
			f.Pos, f.ClassPos = p+1, cp[c.class]
			car.Laps, car.Speed = f.Lap, f.Speed
		}
		if !running || c.broken {
			car.Speed = 0
		}
		f.Cars = append(f.Cars, car)
	}
	f.NumCars = len(f.Cars)
	return f
}
