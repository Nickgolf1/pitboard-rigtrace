package main

import (
	"strings"
	"testing"
)

// Every line, at every swearing level, must be made only of clips that get recorded.
func TestEveryLineIsRecorded(t *testing.T) {
	for _, tb := range []struct {
		m map[string]line
		v bool
	}{{lines, true}, {spotLines, false}} {
		have := map[string]bool{}
		for _, c := range allClips(tb.m, tb.v) {
			have[c] = true
		}
		args := []frag{fPos(7), fGap(1.4), fLaps(3)}
		for id, l := range tb.m {
			if len(l.clean) == 0 {
				t.Errorf("%s has no clean version", id)
			}
			for _, v := range l.clean {
				for _, w := range []string{"fuck", "shit", "arse", "bastard", "bollocks", "prick", "twat", "piss", "dick"} {
					if strings.Contains(strings.ToLower(v), w) {
						t.Errorf("clean line swears: %s", v)
					}
				}
			}
			for lv := 0; lv <= 2; lv++ {
				s := newScript(int64(lv))
				for i := 0; i < 12; i++ {
					fs := s.pick(tb.m, id, lv, args...)
					if resolve(units(fs), func(c string) bool { return have[c] }) == nil {
						t.Errorf("%s: no recording of %q", id, show(fs))
					}
					if x := show(fs); strings.Contains(x, "..") || strings.Contains(x, "  ") {
						t.Errorf("untidy: %q", x)
					}
				}
			}
		}
		t.Log(len(have), "clips")
	}
}

func TestWords(t *testing.T) {
	for a, b := range map[string]string{fLap(92.44).Text: "1:32.4", strings.Join(fLap(64.2).Say, "|"): "one oh four|point two.", fGap(1.37).Say[0]: "one point four.", fGap(-0.32).Text: "three tenths",
		show([]frag{{"out around", nil, false, false}, fPos(9)}): "Out around P9.",
		show([]frag{fPos(5), {"Nice move.", nil, false, false}}): "P5. Nice move.", fDeg(105).Say[0]: "one hundred and five degrees."} {
		if a != b {
			t.Errorf("%q, want %q", a, b)
		}
	}
}

// In a normal race nearly everything should come out as whole sentences.
func TestWholeSentences(t *testing.T) {
	have := map[string]bool{}
	for _, tb := range []map[string]line{lines, spotLines} {
		for _, c := range allClips(tb, true) {
			have[c] = true
		}
	}
	sp := &fakeSpeaker{}
	cfg := defaults()
	cfg.Swear = 2
	r := &Radio{sp: sp, cfg: func() Config { return cfg }}
	e := newEngineer(r, r.cfg, &Store{})
	d := newDemo()
	seen, whole, all := 0, 0, 0
	for i := 0; i < 50*860; i++ {
		f := d.step(0.02)
		sp.now = d.t
		e.tick(f, d.t)
		for ; seen < r.seq; seen++ {
			for _, u := range r.log[len(r.log)-(r.seq-seen)].Units {
				all++
				if have[u.Full] {
					whole++
				} else {
					t.Log("stitched:", u.Full)
				}
			}
		}
	}
	t.Logf("%d of %d sentences are single recordings", whole, all)
	if whole*100 < all*85 {
		t.Error("too much is stitched together")
	}
}
