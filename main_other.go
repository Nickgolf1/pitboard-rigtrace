//go:build !windows

package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Away from Windows this only helps to build the voices.
func main() {
	old := func(dir, name string) *pack { // earlier recordings, if there are any
		p, err := openPack(filepath.Join(dir, name+".pbv"))
		if err != nil {
			return nil
		}
		return p
	}
	switch {
	case len(os.Args) > 1 && os.Args[1] == "version":
		fmt.Println(voicesVersion())
	case len(os.Args) > 2 && os.Args[1] == "script": // script <old folder>: what still needs recording
		var o []recipe
		for _, r := range recipes() {
			o = append(o, r.missing(old(os.Args[2], r.Name)))
		}
		json.NewEncoder(os.Stdout).Encode(o)
	case len(os.Args) > 2 && os.Args[1] == "plan": // plan <old folder>: how to share the work out
		type part struct {
			Voice string `json:"voice"`
			Part  int    `json:"part"`
			Parts int    `json:"parts"`
		}
		o := []part{}
		for _, r := range recipes() {
			n := (len(r.missing(old(os.Args[2], r.Name)).Clips) + 189) / 190
			for i := 0; i < n; i++ {
				o = append(o, part{r.Name, i, n})
			}
		}
		json.NewEncoder(os.Stdout).Encode(map[string]any{"include": o})
	case len(os.Args) > 5 && os.Args[1] == "pack": // pack <voice> <folder> <old folder> <out.pbv>
		var want recipe
		for _, r := range recipes() {
			if r.Name == os.Args[2] {
				want = r
			}
		}
		parts, _ := filepath.Glob(filepath.Join(os.Args[3], os.Args[2]+"-*.json"))
		var pcm []int16
		at, rate := map[string][2]int{}, 16000
		for _, p := range parts {
			raw, err := os.ReadFile(strings.TrimSuffix(p, ".json") + ".s16")
			if err != nil {
				panic(err)
			}
			var x struct {
				Rate  int
				Clips map[string][2]int
			}
			b, _ := os.ReadFile(p)
			if err := json.Unmarshal(b, &x); err != nil {
				panic(err)
			}
			rate = x.Rate
			for c, e := range x.Clips {
				at[c] = [2]int{e[0] + len(pcm), e[1]}
			}
			for i := 0; i+1 < len(raw); i += 2 {
				pcm = append(pcm, int16(binary.LittleEndian.Uint16(raw[i:])))
			}
		}
		was := old(os.Args[4], want.Name)
		if was != nil && was.Recipe != want.id() {
			was = nil
		}
		var keep []string
		for _, c := range want.Clips {
			if _, ok := at[c]; ok {
				continue
			}
			if was != nil {
				if _, ok := was.Clips[c]; ok {
					keep = append(keep, c)
					continue
				}
			}
			panic("not recorded: " + c)
		}
		if err := writePack(os.Args[5], want.id(), rate, pcm, at, was, keep); err != nil {
			panic(err)
		}
		fmt.Println(want.Name, len(at), "new,", len(keep), "kept")
	case len(os.Args) > 4 && os.Args[1] == "bundle": // bundle <pitboard.exe> <rigtrace-lite.exe> <out.exe>
		a, err := os.ReadFile(os.Args[2])
		if err != nil {
			panic(err)
		}
		l, err := os.ReadFile(os.Args[3])
		if err != nil {
			panic(err)
		}
		if err := os.WriteFile(os.Args[4], bundle(a, l), 0o755); err != nil {
			panic(err)
		}
	case len(os.Args) > 4 && os.Args[1] == "wav": // wav <pack> <out.wav> <clip|clip|...>
		p, err := openPack(os.Args[2])
		if err != nil {
			panic(err)
		}
		s, err := p.render(strings.Split(os.Args[4], "|"), 100, len(os.Args) < 6)
		if err != nil {
			panic(err)
		}
		f, _ := os.Create(os.Args[3])
		defer f.Close()
		n, r := uint32(len(s)*2), uint32(p.Rate)
		f.WriteString("RIFF")
		binary.Write(f, binary.LittleEndian, n+36)
		f.WriteString("WAVEfmt ")
		binary.Write(f, binary.LittleEndian, []uint32{16, 1 | 1<<16, r, r * 2, 2 | 16<<16})
		f.WriteString("data")
		binary.Write(f, binary.LittleEndian, n)
		binary.Write(f, binary.LittleEndian, s)
	default:
		println("Pitboard for Rig Trace runs on Windows.")
	}
}
