package main

import (
	"encoding/json"
	"testing"
)

// The checks from the Techstream map's START-HERE.md, run against the embedded module catalog.
func TestTundraModules(t *testing.T) {
	var catalog struct {
		Profiles []struct {
			ID      int
			Modules []int
		}
		Modules []struct {
			Category int
			Name     string
			Fields   []struct{ Label, DID string }
			Groups   []struct {
				Name    string
				Members []struct{ N, F int }
			}
		}
	}
	if err := json.Unmarshal([]byte(tundraModules), &catalog); err != nil {
		t.Fatal(err)
	}
	counts := map[int]int{}
	for _, p := range catalog.Profiles {
		counts[p.ID] = len(p.Modules)
	}
	if counts[12479] != 53 || counts[12480] != 52 || counts[12481] != 56 || len(catalog.Modules) != 57 {
		t.Fatalf("profile module counts = %v, modules = %d", counts, len(catalog.Modules))
	}
	for _, m := range catalog.Modules {
		for _, g := range m.Groups {
			for _, member := range g.Members {
				if member.F < 0 || member.F >= len(m.Fields) {
					t.Fatalf("%s %s position %d points outside the module's fields", m.Name, g.Name, member.N)
				}
			}
		}
		if m.Category != 449 {
			continue
		}
		for _, g := range m.Groups {
			for _, member := range g.Members {
				if g.Name == "Diagnosis" && member.N == 9 {
					if f := m.Fields[member.F]; f.Label != "FL Door Lock Position Switch Status" || f.DID != "0x101A" {
						t.Fatalf("Main Body Diagnosis #9 = %+v", f)
					}
					return
				}
			}
		}
	}
	t.Fatal("Main Body Diagnosis #9 not found")
}

func TestDecodeField(t *testing.T) {
	lock := moduleField{Bits: []int{0, 7}, Kind: 1, States: [][2]any{{0.0, "Lock"}, {1.0, "Unlock"}}}
	// The map's rear defogger example: 0x1410 data 01 00 01 00 01 03.
	defogger := []byte{0x01, 0x00, 0x01, 0x00, 0x01, 0x03}
	cases := []struct {
		field moduleField
		data  []byte
		want  string
	}{
		{lock, []byte{0x01}, "Unlock"},
		{lock, []byte{0x00}, "Lock"},
		{lock, []byte{0x02}, "Raw 2"},
		{lock, nil, "Reply too short (0 bytes)"},
		{moduleField{Bits: []int{16, 31}, Kind: 2}, defogger, "Raw 256"},
		{moduleField{Bits: []int{40, 47}, Kind: 2}, defogger, "Raw 3"},
		{moduleField{Bits: []int{5, 5}, Kind: 1}, []byte{0x04}, "Raw 1"}, // bit 5 is the third-lowest bit of the first byte
		{moduleField{Bits: []int{4, 11}, Kind: 3}, []byte{0xAB, 0xCD}, "0xBC"},
		{moduleField{Bits: []int{0, 31}, Kind: 4}, []byte("8922\x00"), `"8922"`},
		{moduleField{Bits: []int{0, 47}, Kind: 2}, defogger, "Raw bytes 01 00 01 00 01 03"},
		{moduleField{Kind: 2}, defogger, "No bit range in the catalog"},
	}
	for _, c := range cases {
		if got := decodeField(c.field, c.data); got != c.want {
			t.Errorf("decodeField(%v, % X) = %q, want %q", c.field.Bits, c.data, got, c.want)
		}
	}
}

// Try Demo replays the Signal Map samples: Main Body's driver lock sample is 01, so the field reads Unlock.
func TestReadModuleDemo(t *testing.T) {
	fields := loadModules()[449].Fields
	lock, unknown := -1, -1
	for i, f := range fields {
		if f.DID == "0x101A" && lock < 0 {
			lock = i
		}
		if unknown < 0 && f.DID != "" && !hasSample(f.DID) {
			unknown = i
		}
	}
	var updates int
	read := readModule(nil, 449, []int{lock, unknown, lock}, loadSignalMap(), func(moduleRead) { updates++ })
	if read.Total != 2 || read.Done != 2 || updates != 2 || len(read.Rows) != 3 {
		t.Fatalf("read = %+v, updates %d", read, updates)
	}
	if r := read.Rows[0]; r.Field != lock || r.Value != "Unlock" || r.Status != "READ OK" {
		t.Fatalf("driver lock = %+v", r)
	}
	if r := read.Rows[2]; r.Field != unknown || r.Value != "" || r.Status == "READ OK" {
		t.Fatalf("unsampled identifier = %+v", r)
	}
	if read := readModule(nil, 372+1, []int{0}, nil, nil); read.Error == "" || read.Total != 0 {
		t.Fatalf("Transmission read = %+v", read)
	}
}

func hasSample(did string) bool {
	for _, s := range loadSignalMap() {
		if s.ECU == "Main Body" && s.ID == did {
			return true
		}
	}
	return false
}
