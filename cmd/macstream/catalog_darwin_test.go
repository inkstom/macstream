package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCatalogCoverage(t *testing.T) {
	var highlights []struct{ Title, Status string }
	if err := json.Unmarshal([]byte(tundraCatalog), &highlights); err != nil || len(highlights) != 45 {
		t.Fatalf("highlights = %d, err = %v", len(highlights), err)
	}
	for _, want := range []struct{ profile, fields, customize, tests int }{
		{0, 14150, 429, 919}, {12479, 11809, 427, 869}, {12480, 11767, 427, 869}, {12481, 13378, 429, 915},
	} {
		for kind, count := range map[string]int{"Fields": want.fields, "Customize": want.customize, "Active Tests": want.tests} {
			page := searchCatalog("", kind, "", want.profile, 0, 0)
			if page.Total != count || len(page.Rows) != 25 {
				t.Errorf("profile %d %s = %d, page size %d", want.profile, kind, page.Total, len(page.Rows))
			}
		}
	}
	seen := map[string]bool{}
	modules := map[int]bool{}
	for offset := 0; ; offset += 25 {
		page := searchCatalog("", "", "", 0, 0, offset)
		if page.Previous != max(0, offset-25) || len(page.Rows) > 25 || (len(page.Rows) == 0 && offset < page.Total) {
			t.Fatal("bad page at", offset)
		}
		for _, row := range page.Rows {
			if seen[row.Key] || row.Title == "" {
				t.Fatalf("duplicate or empty row %+v", row)
			}
			seen[row.Key] = true
			modules[row.Category] = true
		}
		if offset+len(page.Rows) >= page.Total {
			break
		}
	}
	if len(seen) != 14150+919 || len(modules) != 57 {
		t.Fatalf("%d unique rows in %d modules", len(seen), len(modules))
	}
}

func TestCatalogSearch(t *testing.T) {
	for _, tc := range []struct {
		query, kind, scope string
		profile, category  int
		key, detail        string
	}{
		{"main BODY 101a FL position", "Fields", "", 12479, 449, "[449:F8]", "0x101A"},
		{"[372:F4]", "", "", 0, 0, "[372:F4]", "0x0103"},
		{"[372:F5]", "", "", 0, 0, "[372:F5]", "0x0103"},
		{"[372:F2067]", "Fields", "", 0, 0, "[372:F2067]", "Engine"}, // excluded from All Data
		{"door auto", "Fields", "", 0, 124, "[124:F0]", "No DID"},
		{"wireless 225a", "Customize", "", 0, 449, "[449:F440]", "Customize: Wireless Door Lock"},
		{"[450:F209] guest", "Customize", "", 0, 450, "[450:F209]", "Customize: Air Conditioner"},
		{"power window up 2841", "Active Tests", "", 0, 449, "[449:T21]", "Active Test"},
		{"2860", "Active Tests", "did", 0, 450, "[450:T25]", "0x2860"}, // no corresponding field
		{"hybrid control", "Fields", "module", 12481, 0, "[397:F0]", "12481"},
		{"hybrid control", "Fields", "module", 12480, 0, "", ""},
		{"101A", "Fields", "module", 0, 0, "", ""},
		{"", "Fields", "", 12481, 392, "", ""},
	} {
		p := searchCatalog(tc.query, tc.kind, tc.scope, tc.profile, tc.category, 0)
		if strings.HasPrefix(tc.query, "[") && p.Total != 1 {
			t.Errorf("%s returned %d results, want exactly one", tc.query, p.Total)
		}
		if tc.key == "" && p.Total == 0 {
			continue
		}
		if len(p.Rows) == 0 || p.Rows[0].Key != tc.key || !strings.Contains(p.Rows[0].Detail, tc.detail) {
			t.Errorf("%+v: %d results, first %v", tc, p.Total, p.Rows[:min(1, len(p.Rows))])
		}
	}
}
