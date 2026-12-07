package main

import (
	"strings"
	"testing"

	"macstream/internal/diag"
)

func TestToyotaCodeName(t *testing.T) {
	cases := []struct{ address, code, want string }{
		{"0x7E0", "P0420", "Catalyst System Efficiency Below Threshold Bank 1"}, // P042000 in Engine_P5
		{"0x7E0", "B2799", "Engine Immobiliser System"},                         // every failure type shares the name
		{"0x7E0", "P0010", ""}, // Engine_P5 names it three ways
		{"0x7E0", "C12087", "Lost Communication with Starter / Generator Control Module · Missing Message"},
		{"0x7B0", "055512", "Brake Booster Pressure Sensor · Circuit Short to Battery"},
		{"0x7B0", "C12087", ""}, // only the powertrain tables know U012087
		{"0x7C0", "P0420", ""},
		{"0x7E1", "P0420", ""}, // not an address the scan reads
	}
	for _, c := range cases {
		if got := toyotaCodeName(c.address, c.code); got != c.want {
			t.Errorf("toyotaCodeName(%s, %s) = %q, want %q", c.address, c.code, got, c.want)
		}
	}
}

// The Demo vehicle stores P0420, so a Tundra scan names it and a scan for another vehicle does not.
func TestScanNamesToyotaCodes(t *testing.T) {
	dir := t.TempDir() // scan saves a session; keep it out of the real Saved Data
	sessionDir = func() (string, error) { return dir, nil }
	for _, tundra := range []bool{true, false} {
		var state viewState
		scan(diag.Session{Bus: diag.NewDemo(), Address: 0x7E0}, &state, tundra)
		detail := state.Modules[0].Codes[0].Detail
		if named := strings.HasPrefix(detail, "Toyota: Catalyst System Efficiency Below Threshold Bank 1 · "); named != tundra {
			t.Errorf("tundra %v: stored code detail = %q", tundra, detail)
		}
	}
}
