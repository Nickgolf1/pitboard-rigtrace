package main

import "testing"

func TestSizes(t *testing.T) {
	for _, c := range []struct {
		n    string
		g, w int
	}{
		// rFactor 2 published sizes, which LMU's structs extend in place
		{"wheel", lmuWheel.size(), 260}, {"telemetry", lmuTel.size(), 1888}, {"vehicle scoring", lmuVeh.size(), 584}, {"scoring info", lmuInfo.size(), 548},
	} {
		if c.g != c.w {
			t.Errorf("%s = %d, want %d", c.n, c.g, c.w)
		}
	}
	t.Log("lmu total", lmuAll.size(), "tel at", lmuAll.at["tel"], "active", lmuAll.at["active"], "evo", evoG.size())
}
