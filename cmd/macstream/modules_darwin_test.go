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
