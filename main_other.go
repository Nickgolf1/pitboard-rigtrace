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
	switch {
	case len(os.Args) > 1 && os.Args[1] == "version":
		fmt.Println(voicesVersion())
	case len(os.Args) > 1 && os.Args[1] == "script":
		json.NewEncoder(os.Stdout).Encode(recipes())
	case len(os.Args) > 4 && os.Args[1] == "pack": // pack <voice> <folder> <out.pbv>
		var want recipe
		for _, r := range recipes() {
			if r.Name == os.Args[2] {
				want = r
			}
		}
		parts, _ := filepath.Glob(filepath.Join(os.Args[3], os.Args[2]+"-*.json"))
		var pcm []int16
		at, rate := map[string][2]int{}, 0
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
		for _, c := range want.Clips {
			if _, ok := at[c]; !ok {
				panic("not recorded: " + c)
			}
		}
		if err := writePack(os.Args[4], rate, pcm, at); err != nil {
			panic(err)
		}
		fmt.Println(want.Name, len(at), "clips")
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
