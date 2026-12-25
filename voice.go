package main

import (
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

// recipe describes one of our own voices: a blend of Kokoro's open voices, recorded when the app is built.
type recipe struct {
	Name    string             `json:"name"`
	Spotter bool               `json:"spotter"`
	About   string             `json:"about"`
	Blend   map[string]float64 `json:"blend"`
	Engine  string             `json:"engine"` // kokoro, or chatterbox speaking in the blended voice
	Lang    string             `json:"lang"`
	Speed   float64            `json:"speed"`
	Clips   []string           `json:"clips"`
}

func recipes() []recipe {
	eng, spot := allClips(lines, true), allClips(spotLines, false)
	return []recipe{
		{"Mack", false, "calm, British", map[string]float64{"bm_george": 0.45, "bm_fable": 0.3, "am_michael": 0.25}, "chatterbox", "en-gb", 1.12, eng},
		{"Jess", false, "sharp, British", map[string]float64{"bf_emma": 0.65, "af_heart": 0.35}, "chatterbox", "en-gb", 1.12, eng},
		{"Cole", false, "deep, American", map[string]float64{"am_michael": 0.5, "am_fenrir": 0.3, "am_onyx": 0.2}, "chatterbox", "en-us", 1.12, eng},
		{"Kip", true, "quick, for the spotter", map[string]float64{"am_puck": 0.5, "am_fenrir": 0.25, "bm_george": 0.25}, "kokoro", "en-gb", 1.28, spot},
	}
}

// id marks recordings made the same way, so unchanged lines can be reused.
func (r recipe) id() string {
	r.Clips, r.About = nil, ""
	b, _ := json.Marshal(r)
	h := sha1.Sum(b)
	return hex.EncodeToString(h[:5])
}

// missing drops the clips an earlier pack of the same voice already has.
func (r recipe) missing(old *pack) recipe {
	if old == nil || old.Recipe != r.id() {
		return r
	}
	var c []string
	for _, x := range r.Clips {
		if _, ok := old.Clips[x]; !ok {
			c = append(c, x)
		}
	}
	r.Clips = c
	return r
}

// voicesVersion changes whenever a line or a recipe does, which makes a new recording.
func voicesVersion() string {
	b, _ := json.Marshal(recipes())
	h := sha1.Sum(append([]byte("2"), b...))
	return hex.EncodeToString(h[:5])
}

func ourVoice(name string) bool {
	for _, r := range recipes() {
		if r.Name == name {
			return true
		}
	}
	return false
}

// pack is a file of recorded clips. Only the index is kept in memory.
type pack struct {
	f      *os.File
	base   int64
	Rate   int               `json:"rate"`
	Recipe string            `json:"recipe"`
	Clips  map[string][2]int `json:"clips"` // where it starts, and how many samples
}

func openPack(path string) (*pack, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	p := &pack{f: f}
	var h [8]byte
	if _, err = io.ReadFull(f, h[:]); err == nil {
		n := binary.LittleEndian.Uint32(h[4:])
		if string(h[:4]) != "PBV1" || n > 4<<20 {
			err = errors.New("not a voice file")
		} else {
			b := make([]byte, n)
			if _, err = io.ReadFull(f, b); err == nil {
				err = json.Unmarshal(b, p)
			}
			p.base = int64(8 + n)
		}
	}
	if err == nil && (p.Rate < 8000 || p.Rate > 48000) {
		err = errors.New("damaged voice file")
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return p, nil
}

func (p *pack) resolve(us []unit) []string {
	if p == nil {
		return nil
	}
	return resolve(us, func(c string) bool { _, ok := p.Clips[c]; return ok })
}

var (
	adpcmStep [89]int
	adpcmNext = [8]int{-1, -1, -1, -1, 2, 4, 6, 8}
)

func init() {
	for i, s := range strings.Fields("7 8 9 10 11 12 13 14 16 17 19 21 23 25 28 31 34 37 41 45 50 55 60 66 73 80 88 97 107 118 130 143 157 173 190 209 230 253 279 307 337 371 408 449 494 544 598 658 724 796 876 963 1060 1166 1282 1411 1552 1707 1878 2066 2272 2499 2749 3024 3327 3660 4026 4428 4871 5358 5894 6484 7132 7845 8630 9493 10442 11487 12635 13899 15289 16818 18500 20350 22385 24623 27086 29794 32767") {
		fmt.Sscan(s, &adpcmStep[i])
	}
}

type adpcm struct{ val, idx int }

// next applies one 4-bit code and returns the new sample.
func (a *adpcm) next(d int) int {
	st := adpcmStep[a.idx]
	v := st >> 3
	if d&4 != 0 {
		v += st
	}
	if d&2 != 0 {
		v += st >> 1
	}
	if d&1 != 0 {
		v += st >> 2
	}
	if d&8 != 0 {
		v = -v
	}
	a.val = clampI(a.val+v, -32768, 32767)
	a.idx = clampI(a.idx+adpcmNext[d&7], 0, 88)
	return a.val
}

// decode unpacks 4-bit IMA ADPCM, first sample in the high half of each byte.
func decode(b []byte, n int) []float64 {
	o := make([]float64, 0, n)
	var a adpcm
	for i := 0; i < n && i/2 < len(b); i++ {
		d := int(b[i/2] >> 4)
		if i%2 == 1 {
			d = int(b[i/2] & 15)
		}
		o = append(o, float64(a.next(d))/32768)
	}
	return o
}

func encode(s []int16) []byte {
	o := make([]byte, (len(s)+1)/2)
	var a adpcm
	for i, x := range s {
		diff, d := int(x)-a.val, 0
		if diff < 0 {
			d, diff = 8, -diff
		}
		st := adpcmStep[a.idx]
		for _, bit := range []int{4, 2, 1} {
			if diff >= st {
				d |= bit
				diff -= st
			}
			st >>= 1
		}
		a.next(d)
		if i%2 == 0 {
			o[i/2] = byte(d << 4)
		} else {
			o[i/2] |= byte(d)
		}
	}
	return o
}

// writePack squeezes raw recordings into a voice file. at gives each clip's first sample and length.
func writePack(path, id string, rate int, pcm []int16, at map[string][2]int, old *pack, keep []string) error {
	var data []byte
	idx := map[string][2]int{}
	for c, e := range at {
		if e[0] < 0 || e[1] < 0 || e[0]+e[1] > len(pcm) {
			return fmt.Errorf("clip %q is out of range", c)
		}
		idx[c] = [2]int{len(data), e[1]}
		data = append(data, encode(pcm[e[0]:e[0]+e[1]])...)
	}
	for _, c := range keep { // carried over from the last recording as they are
		e := old.Clips[c]
		b := make([]byte, (e[1]+1)/2)
		if _, err := old.f.ReadAt(b, old.base+int64(e[0])); err != nil {
			return err
		}
		idx[c] = [2]int{len(data), e[1]}
		data = append(data, b...)
	}
	h, err := json.Marshal(map[string]any{"rate": rate, "clips": idx, "recipe": id})
	if err != nil {
		return err
	}
	b := binary.LittleEndian.AppendUint32([]byte("PBV1"), uint32(len(h)))
	return os.WriteFile(path, append(append(b, h...), data...), 0o644)
}

// biquad is a second-order filter.
type biquad struct{ b0, b1, b2, a1, a2, x1, x2, y1, y2 float64 }

func filter(high bool, freq, rate float64) *biquad {
	w := 2 * math.Pi * freq / rate
	c, al := math.Cos(w), math.Sin(w)/(2*0.707)
	a0 := 1 + al
	k, m := (1-c)/2, 1-c
	if high {
		k, m = (1+c)/2, -(1 + c)
	}
	return &biquad{b0: k / a0, b1: m / a0, b2: k / a0, a1: -2 * c / a0, a2: (1 - al) / a0}
}
func (q *biquad) run(x float64) float64 {
	y := q.b0*x + q.b1*q.x1 + q.b2*q.x2 - q.a1*q.y1 - q.a2*q.y2
	q.x2, q.x1, q.y2, q.y1 = q.x1, x, q.y1, y
	return y
}

// render joins the clips of one message into sound ready to play.
func (p *pack) render(cs []string, volume int, radio bool) ([]int16, error) {
	rate := float64(p.Rate)
	var s []float64
	quiet := func(sec float64) { s = append(s, make([]float64, int(sec*rate))...) }
	if radio {
		quiet(0.05)
	}
	for i, c := range cs {
		e, ok := p.Clips[c]
		if !ok || e[1] < 0 || e[1] > p.Rate*20 {
			return nil, fmt.Errorf("no clip %q", c)
		}
		b := make([]byte, (e[1]+1)/2)
		if _, err := p.f.ReadAt(b, p.base+int64(e[0])); err != nil {
			return nil, err
		}
		s = append(s, decode(b, e[1])...)
		if i == len(cs)-1 {
			break
		}
		// a breath after a sentence, almost nothing inside one. "One thirty two" and "point four" run together.
		_, isMid := cs[i+1], !strings.ContainsAny(c[len(c)-1:], ".!?,")
		switch {
		case strings.HasPrefix(cs[i+1], "point "):
			quiet(0.0)
		case isMid:
			quiet(0.03)
		case strings.HasSuffix(c, ","):
			quiet(0.07)
		case cs[i+1][0] >= 'a' && cs[i+1][0] <= 'z': // a value or the rest of the sentence
			quiet(0.06)
		default:
			quiet(0.22)
		}
	}
	quiet(0.06)
	if radio { // a pit wall radio: narrow, slightly driven, a click at each end
		hp, hp2, lp := filter(true, 260, rate), filter(true, 260, rate), filter(false, min(4200, rate*0.45), rate)
		seed := uint32(1)
		noise := func() float64 {
			seed = seed*1664525 + 1013904223
			return float64(int32(seed)) / (1 << 31)
		}
		click := int(rate * 0.028)
		for i, x := range s {
			y := math.Tanh(lp.run(hp2.run(hp.run(x*1.9)))+noise()*0.004) * 0.9
			if i < click {
				y += noise() * 0.10 * (1 - float64(i)/float64(click))
			} else if r := len(s) - i; r < click*2 {
				y += noise() * 0.12 * float64(r) / float64(click*2)
			}
			s[i] = y
		}
	}
	g := float64(clampI(volume, 0, 100)) / 100 * 32000
	out := make([]int16, len(s))
	for i, x := range s {
		out[i] = int16(math.Max(-32000, math.Min(32000, x*g)))
	}
	return out, nil
}
