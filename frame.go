package main

// Frame is one normalised telemetry sample. Every sim is converted to this, so
// the spotter and engineer never need to know which game is running.
type Frame struct {
	Sim, Track, CarName, SessionName, SessionKey string
	Stamp                                        float64 // changes whenever the sim publishes new data
	Driving, Race, Green                         bool
	Formation                                    bool    // on the grid or the formation lap: racing hasn't started
	TrackLen                                     float64 // metres
	Lap                                          int     // laps completed by the player
	Pct                                          float64 // 0..1 round the lap
	Speed                                        float64 // m/s
	RPM, Throttle, Brake                         float64
	Gear                                         int
	Fuel, FuelCap                                float64 // litres
	Energy                                       float64 // LMU virtual energy 0..1, -1 when not used
	LastLap, BestLap                             float64
	LapValid                                     bool
	TimeLeft                                     float64 // seconds, -1 unknown/unlimited
	LapsLeft                                     int     // -1 unknown/unlimited
	Pos, ClassPos, NumCars                       int
	InPit, Limiter, HasLimiter                   bool
	Cars                                         []Car
	HasSides                                     bool // the sim tells us directly who is alongside
	Left, Right                                  int
	GapAhead, GapBehind                          float64 // only when the sim supplies them, else 0
	HasSectors                                   bool    // yellows come with their sector
	SecFlag                                      [3]bool
	Sector                                       int // the player's, 0 to 2
	Yellow, FCY, Blue, White, Checkered, Black   bool
	Red, Repair                                  bool
	TyreTemp, TyreWear                           [4]float64 // wear = tread remaining 0..1, -1 unknown
	TyreLive                                     bool       // temperatures change while driving
	TyreOpt                                      float64    // best temperature, 0 unknown
	BrakeTemp                                    [4]float64
	BrakeMax                                     float64 // too hot above this, 0 unknown
	Wet                                          float64 // how wet the racing line is 0..1, -1 unknown
	OnWets, KnowTyres                            bool
	Puncture                                     [4]bool
	Overheat                                     bool
	AirT, TrackT, Rain                           float64 // Rain 0..1
	HasWeather                                   bool
	Damage                                       float64 // any scale, only increases matter
	Incidents, IncidentLimit, Penalties          int
}

type Car struct {
	ID                  int
	Num, Name, Class    string
	ClassPace           float64 // lower = quicker class, 0 unknown
	Pos, ClassPos, Laps int
	Sector              int
	Pct, Speed          float64
	InPit, Player       bool
	Last, Best          float64
	HasXY               bool
	X, Z                float64 // metres relative to the player: X right, Z forward
}

func newFrame(sim string) *Frame {
	return &Frame{Sim: sim, Energy: -1, TimeLeft: -1, LapsLeft: -1, Wet: -1, LapValid: true, TyreWear: [4]float64{-1, -1, -1, -1}}
}

func (f *Frame) player() *Car {
	for i := range f.Cars {
		if f.Cars[i].Player {
			return &f.Cars[i]
		}
	}
	return nil
}
