//go:build !windows

package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Away from Windows this only helps to build the voices.
func main() {
	switch {
	case len(os.Args) > 1 && os.Args[1] == "version":
		fmt.Println(voicesVersion())
	case len(os.Args) > 1 && os.Args[1] == "script":
		json.NewEncoder(os.Stdout).Encode(recipes())
	case len(os.Args) > 4 && os.Args[1] == "pack": // pack <raw.s16> <index.json> <out.pbv>
		raw, err := os.ReadFile(os.Args[2])
		if err != nil {
			panic(err)
		}
		s := make([]int16, len(raw)/2)
		for i := range s {
			s[i] = int16(binary.LittleEndian.Uint16(raw[2*i:]))
		}
		var x struct {
			Rate  int
			Clips map[string][2]int
		}
		b, _ := os.ReadFile(os.Args[3])
		if err := json.Unmarshal(b, &x); err != nil {
			panic(err)
		}
		if err := writePack(os.Args[4], x.Rate, s, x.Clips); err != nil {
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
