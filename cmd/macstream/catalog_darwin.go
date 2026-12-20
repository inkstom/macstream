package main

import "C"

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// A section 68 row references an existing field for its caption and DID when both match uniquely.
// These are display records only, never inputs to loadActiveTests.
type catalogTest struct {
	field      int
	did, label string
}

type catalogRow struct {
	Key, Title, Detail, Kind string
	Category                 int
	text, did, module        string
	profiles                 []int
}

type catalogPage struct {
	Total, Previous int
	Rows            []catalogRow
}

var catalogRows = sync.OnceValue(func() []catalogRow {
	// loadModules already owns the fields and groups. Only the profile menus are missing.
	var menus struct {
		Profiles []struct {
			ID      int
			Modules []int
		}
	}
	if err := json.Unmarshal([]byte(tundraModules), &menus); err != nil {
		panic(err)
	}
	var categories []int
	profiles := map[int][]int{}
	for _, p := range menus.Profiles {
		for _, category := range p.Modules {
			if profiles[category] == nil {
				categories = append(categories, category)
			}
			profiles[category] = append(profiles[category], p.ID)
		}
	}
	var rows []catalogRow
	for _, category := range categories {
		m := loadModules()[category]
		var ids []string
		for _, id := range profiles[category] {
			ids = append(ids, strconv.Itoa(id))
		}
		profileIDs := strings.Join(ids, ", ")
		module := strings.ToLower(m.Name)
		add := func(key, label, did, kind, facts string) {
			identifier := did
			if identifier == "" {
				identifier = "No DID"
			}
			detail := fmt.Sprintf("%s · %s · %s%s · %s · %s", m.Name, identifier, key, facts, m.File, profileIDs)
			rows = append(rows, catalogRow{Key: key, Title: label, Detail: detail, Category: category,
				Kind: kind, text: strings.ToLower(label + " " + detail), did: strings.ToLower(did), module: module, profiles: profiles[category]})
		}
		groups := map[int][]string{}
		for _, g := range m.Groups {
			if !strings.HasPrefix(g.Name, "Customize: ") {
				continue
			}
			for _, r := range g.Members {
				if !slices.Contains(groups[r.F], g.Name) {
					groups[r.F] = append(groups[r.F], g.Name)
				}
			}
		}
		for i, f := range m.Fields {
			kind := "Fields"
			var facts string
			if len(groups[i]) != 0 {
				kind = "Customize"
				facts = " · " + strings.Join(groups[i], " · ")
			}
			if f.Unit != "" {
				facts += " · " + f.Unit
			}
			if len(f.Bits) == 2 {
				if f.Bits[0] == f.Bits[1] {
					facts += fmt.Sprintf(" · bit %d", f.Bits[0])
				} else {
					facts += fmt.Sprintf(" · bits %d–%d", f.Bits[0], f.Bits[1])
				}
			}
			add(fmt.Sprintf("[%d:F%d]", category, i), f.Label, f.DID, kind, facts)
		}
		for i, t := range catalogTests[category] {
			if t.label == "" {
				f := m.Fields[t.field]
				t.label, t.did = f.Label, f.DID
			}
			add(fmt.Sprintf("[%d:T%d]", category, i), t.label, t.did, "Active Tests", " · Active Test (catalog only)")
		}
	}
	return rows
})

func searchCatalog(query, kind, scope string, profile, category, offset int) catalogPage {
	const limit = 25
	page := catalogPage{Previous: max(0, offset-limit)}
	words := strings.Fields(strings.ToLower(query))
rows:
	for _, row := range catalogRows() {
		if category != 0 && row.Category != category || profile != 0 && !slices.Contains(row.profiles, profile) {
			continue
		}
		if kind != "" && row.Kind != kind && !(kind == "Fields" && row.Kind == "Customize") {
			continue
		}
		text := row.text
		switch scope {
		case "did":
			text = row.did
		case "module":
			text = row.module
		}
		for _, word := range words {
			if !strings.Contains(text, word) {
				continue rows
			}
		}
		if page.Total >= offset && len(page.Rows) < limit {
			page.Rows = append(page.Rows, row)
		}
		page.Total++
	}
	return page
}

//export macstream_catalog_search
func macstream_catalog_search(query, kind, scope *C.char, profile, category, offset C.int) *C.char {
	page := searchCatalog(C.GoString(query), C.GoString(kind), C.GoString(scope), int(profile), int(category), int(offset))
	text, _ := json.Marshal(page)
	return C.CString(string(text))
}
