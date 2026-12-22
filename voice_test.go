package main

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPack(t *testing.T) {
	n := 8000
	pcm := make([]int16, n)
	for i := range pcm {
		pcm[i] = int16(16384 * math.Sin(2*math.Pi*440*float64(i)/16000))
	}
	x, bad := decode(encode(pcm), n), 0.0
	for i := 400; i < n; i++ {
		bad = max(bad, math.Abs(x[i]-float64(pcm[i])/32768))
	}
	if bad > 0.03 {
		t.Fatalf("sound is off by %.3f", bad)
	}
	f := filepath.Join(t.TempDir(), "v.pbv")
	if err := writePack(f, "x", 16000, pcm, map[string][2]int{"One.": {0, n}, "two": {100, n - 100}}, nil, nil); err != nil {
		t.Fatal(err)
	}
	p, err := openPack(f)
	if err != nil {
		t.Fatal(err)
	}
	defer p.f.Close()
	// a second recording keeps what it can from the first
	g := filepath.Join(t.TempDir(), "w.pbv")
	if err := writePack(g, "x", 16000, pcm[:500], map[string][2]int{"new": {0, 500}}, p, []string{"two"}); err != nil {
		t.Fatal(err)
	}
	q, err := openPack(g)
	if err != nil || q.Recipe != "x" {
		t.Fatal(err)
	}
	defer q.f.Close()
	a, _ := p.render([]string{"two"}, 100, false)
	b, _ := q.render([]string{"two"}, 100, false)
	if len(q.Clips) != 2 || !slices.Equal(a, b) {
		t.Error("the kept clip changed")
	}
	if p.resolve([]unit{{"One. two", [][]string{{"One."}, {"two"}}}}) == nil || p.resolve([]unit{{"three", [][]string{{"three"}}}}) != nil {
		t.Error("index is wrong")
	}
	for _, radio := range []bool{false, true} {
		s, err := p.render([]string{"One.", "two"}, 100, radio)
		if err != nil || len(s) < 2*n-100 {
			t.Fatal(len(s), err)
		}
	}
	if _, err := p.render([]string{"three"}, 100, true); err == nil {
		t.Error("a missing clip should be an error")
	}
	os.WriteFile(f, []byte("PBV1\xff\xff\xff\x7f"), 0o644)
	if _, err := openPack(f); err == nil {
		t.Error("a damaged file should be refused")
	}
}
