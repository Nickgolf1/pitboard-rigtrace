package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type Config struct {
	Driver         string  `json:"driver"`
	Spotter        bool    `json:"spotter"`
	SpotAlways     bool    `json:"spotAlways"` // also in practice and qualifying
	Engineer       bool    `json:"engineer"`
	Coach          bool    `json:"coach"`
	CoachInRace    bool    `json:"coachInRace"`
	LapTimes       bool    `json:"lapTimes"`
	QuietInCorners bool    `json:"quietInCorners"`
	GapEvery       int     `json:"gapEvery"`
	ReportEvery    int     `json:"reportEvery"` // laps between fuel and tyre reports, 0 off
	PitLoss        float64 `json:"pitLoss"`
	AutoPit        bool    `json:"autoPit"`   // use measured pit stops instead of PitLoss
	QualiHelp      bool    `json:"qualiHelp"` // gaps and clear track in qualifying
	BrakeBeep      bool    `json:"brakeBeep"`
	BrakeLead      float64 `json:"brakeLead"`
	EngineerVoice  string  `json:"engVoice"` // one of ours, or the name of a Windows voice
	SpotterVoice   string  `json:"spotVoice"`
	Swear          int     `json:"swearing"` // 0 off, 1 some, 2 lots
	RadioSound     bool    `json:"radioSound"`
	Rate           int     `json:"rate"`
	Volume         int     `json:"volume"`
	Mic            bool    `json:"mic"`
	HideStrip      bool    `json:"hideStrip"`
	HideIdle       bool    `json:"hideIdle"` // hide when not in the car
	AutoUpdate     bool    `json:"autoUpdate"`
	Dock           string  `json:"dock"` // under or above: locked to Rig Trace. free: stays where it was dragged
	RigX           int     `json:"rigX"` // where Rig Trace was last
	RigY           int     `json:"rigY"`
	RigSaved       bool    `json:"rigSaved"`
	X              int     `json:"x"` // where the strip was dragged to
	Y              int     `json:"y"`
	Talk           string  `json:"talk"` // push to talk: "key:112" or "joy:0:5", empty = say "engineer" first
}

func defaults() Config {
	return Config{AutoUpdate: true, Dock: "under", HideIdle: true, EngineerVoice: "Mack", SpotterVoice: "Kip", Swear: 0, RadioSound: true, Spotter: true, Engineer: true, Coach: true, LapTimes: true, QuietInCorners: true, GapEvery: 1, ReportEvery: 4, PitLoss: 35, AutoPit: true, BrakeLead: 0.6, Rate: 0, Volume: 100}
}

func (c *Config) tidy() {
	lim := func(p *int, a, b int) { *p = max(a, min(b, *p)) }
	lim(&c.Swear, 0, 2)
	if c.Dock != "above" && c.Dock != "free" {
		c.Dock = "under"
	}
	lim(&c.Rate, -5, 7)
	lim(&c.Volume, 0, 100)
	lim(&c.GapEvery, 0, 20)
	lim(&c.ReportEvery, 0, 20)
	c.PitLoss = max(5, min(200, c.PitLoss))
	c.BrakeLead = max(0.2, min(2, c.BrakeLead))
	if len(c.Driver) > 40 {
		c.Driver = c.Driver[:40]
	}
}

// Store keeps settings and best laps in the user's app data folder.
type Store struct {
	mu  sync.Mutex
	dir string
}

func newStore() *Store {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	d = filepath.Join(d, "Pitboard for Rig Trace")
	os.MkdirAll(filepath.Join(d, "laps"), 0o755)
	return &Store{dir: d}
}
func (s *Store) write(p string, v any) {
	if s.dir == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	p = filepath.Join(s.dir, p)
	if os.WriteFile(p+".tmp", b, 0o644) == nil {
		os.Rename(p+".tmp", p)
	}
}
func (s *Store) lapFile(k string) string {
	h := sha1.Sum([]byte(k))
	return filepath.Join("laps", hex.EncodeToString(h[:8])+".json")
}
func (s *Store) save(k string, t *Trace) {
	if len(k) > 4 && k[:4] == "Demo" {
		return
	}
	s.write(s.lapFile(k), t)
}
func (s *Store) load(k string) *Trace {
	if s.dir == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(s.dir, s.lapFile(k)))
	if err != nil {
		return nil
	}
	var t Trace
	if json.Unmarshal(b, &t) != nil || len(t.T) < 2 || len(t.V) != len(t.T) || len(t.B) != len(t.T) || len(t.G) != len(t.T) {
		return nil
	}
	return &t
}
func (s *Store) loadPit(k string) float64 {
	var p pitMemory
	if s.dir == "" {
		return 0
	}
	if b, err := os.ReadFile(filepath.Join(s.dir, s.pitFile(k))); err != nil || json.Unmarshal(b, &p) != nil || p.Loss < 8 || p.Loss > 150 {
		return 0
	}
	return p.Loss
}
func (s *Store) config() Config {
	c := defaults()
	if b, err := os.ReadFile(filepath.Join(s.dir, "settings.json")); err == nil {
		json.Unmarshal(b, &c)
	}
	c.tidy()
	return c
}
