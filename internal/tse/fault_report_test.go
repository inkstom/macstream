package tse

import (
	"encoding/binary"
	"encoding/json"
	"testing"
)

func TestEnhancedMarks(t *testing.T) {
	for prev := range uint32(8) {
		for mask := range uint32(256) {
			f := []Fault{{Packed: 0xffffffff, Type: prev}, {Packed: 1, Status: 7}, {Packed: 0xffffffff, Type: mask}}
			rows := enhancedRows(f)
			if len(rows) != 2 || rows[0].Packed != 1 || rows[0].Confirmed || rows[0].Pending || rows[0].Failed {
				t.Fatal("raw status must not supply type marks")
			}
			r := rows[1]
			bits := mask | prev
			if len(r.Indices) != 2 || r.Indices[0] != 0 || r.Indices[1] != 2 || r.Failed != (bits&1 != 0) || r.Confirmed != (bits&2 != 0) || r.Pending != (bits&4 != 0) {
				t.Fatalf("type %x after %x: %+v", mask, prev, r)
			}
		}
	}
}

func TestFaultBoundaries(t *testing.T) {
	for _, tc := range []struct {
		tag                uint32
		version, idx, flag int
		mask               byte
	}{
		{0xffffff06, 0x100c, 1, 0, 4}, {0xffffff26, 0x1027, 2, 3, 8}, {0xffffff31, 0x1027, 15, 4, 64},
	} {
		var section fixture
		section.add(uint32(0xffffffff), tc.tag, tc.version, 1, 3, "name", 16, make([]byte, 16), "empty")
		switch tc.idx {
		case 1:
			section.add(make([]byte, 16+2+8+6+16+80))
		case 2:
			section.add(make([]byte, 6+2+2+30+4+2+2+20))
		case 15:
			section.add(make([]byte, 7+2+2+4+2+2+20))
		}
		wrap := func(data fixture) fixture {
			head := historyEvent(nil, nil)
			head[8] = 1
			clear(head[len(head)-80:])
			head[len(head)-80+tc.flag] = tc.mask
			for i := tc.idx + 1; i < 17; i++ {
				binary.LittleEndian.PutUint32(head[30+14*16+2+16+i*16+12:], uint32(len(head)+len(data)))
			}
			setTestTail(head, len(data))
			return append(head, data...)
		}
		e, err := Parse(wrap(section))
		if err != nil || len(e.Faults) != 1 || e.Faults[0].Name != "name" || !e.HasContent() {
			t.Fatalf("empty %x: %v", tc.tag, err)
		}
		reject := func(data fixture) {
			t.Helper()
			if e, err := Parse(data); err == nil || e != nil {
				t.Fatalf("invalid report %x accepted", tc.tag)
			}
		}
		for i := 0; i < len(section); i++ {
			reject(wrap(section[:i]))
		}
		reject(wrap(append(section, 0)))
		good := wrap(section)
		base := len(good) - len(section)
		for _, i := range []int{base - 80 + tc.flag, base + 4, base + 8, base + 10} {
			bad := append(fixture(nil), good...)
			bad[i] = 0
			reject(bad)
		}
		if tc.idx == 1 {
			good[8] = 9
			reject(good)
		}
	}
}

func TestFixedSlotMetadata(t *testing.T) {
	var b fixture
	b.add(make([]byte, 12), "", uint32(0), "", uint32(0), "", make([]byte, 5), "", "", uint32(0), 0, uint32(0))
	for i := range 10 {
		if i == 3 {
			b.add(uint32(0))
		}
		if i == 4 {
			b.add(uint32(0), uint32(0))
		}
		b.add(0, uint32(0), "", uint32(0), "", make([]byte, 3))
		value := uint32(0)
		if i == 7 {
			value = 42
		}
		b.add(value, make([]byte, 13+2+16+2))
	}
	c := cursor(b)
	f := c.fault()
	if len(c) != 0 || len(f.Slots) != 1 || *f.Slots[0].Slot != 7 || f.Slots[0].Conversion[0] != 42 {
		t.Fatal("lost a conversion-only slot")
	}
}

func checkFaultReports(t *testing.T, read func(string) []byte) {
	parse := func(name string, want int) []FaultReport {
		t.Helper()
		e, err := Parse(read("synthetic-" + name + ".tse"))
		if err != nil || len(e.Faults) != want || !e.HasContent() {
			t.Fatalf("%s: %v", name, err)
		}
		return e.Faults
	}
	phase5 := func(reports []FaultReport) {
		for i, r := range reports {
			if r.Kind != "DTCP5" || r.ECU != [3]uint32{7, 7, 42}[i] || r.DirectoryIndex != i/2 || r.Index != i%2 || len(r.Faults) != [3]int{2, 0, 2}[i] {
				t.Fatal("mixed visits")
			}
		}
		a, b := reports[0], reports[2]
		if a.Faults[0].Code != "P001011" || a.Faults[1].Code != "P001012" || a.Faults[0].Detail == a.Faults[1].Detail || b.Faults[1].Code != a.Faults[0].Code {
			t.Fatal("code or detail lost")
		}
		if !a.Enhanced[0].Failed || a.Enhanced[0].Confirmed || !b.Enhanced[0].Confirmed || b.Enhanced[0].Indices[0] != 1 {
			t.Fatal("merged independent code states")
		}
		f := a.Faults[0]
		field := f.Fields[0]
		if field.ID != 21 || field.Unit != "counts" || len(field.Samples) != 2 || field.Samples[0].Raw != 10 || field.Samples[1] != (FaultSample{Raw: 17, Text: "At fault", Flag: 1, Extra: 71}) || field.Patterns[0].Text != "On" || *f.Slots[0].Slot != 2 {
			t.Fatal("incomplete sample history")
		}
	}
	phase5(parse("faults", 3))
	details := parse("fault-entry-details", 3)
	phase5(details)
	empty := details[1]
	if len(empty.Auxiliary[0].Groups) != 2 || len(empty.Auxiliary[1].Groups) != 1 || len(empty.Settings) != 1 || len(empty.Summaries) != 1 || empty.Summary[4] != 999001 || empty.Settings[0][7] != 0x2827262524232221 {
		t.Fatal("lost detail-only report")
	}
	lists := parse("fault-report-lists", 3)
	phase5(lists)
	p := lists[0].Permanent[0].Descriptors[0]
	if *p.DescriptorKey != 0x12340000 || p.Samples[0].Raw != 1001 || p.Samples[0].Text != "Fault sample" || len(lists[1].Permanent) != 2 || len(lists[0].Second.Codes) != 2 || len(lists[0].Custom) != 2 {
		t.Fatal("misaligned permanent or secondary lists")
	}
	for _, name := range []string{"legacy-faults", "legacy-faults-type4"} {
		reports := parse(name, 6)
		phase5(reports[3:])
		for i, r := range reports[:3] {
			if r.Kind != "DTCMon" || r.ECU != [3]uint32{7, 7, 42}[i] || len(r.First.Codes) != [3]int{2, 0, 1}[i] || len(r.Second.Codes) != [3]int{0, 1, 2}[i] {
				t.Fatalf("wrong collections in %s", name)
			}
		}
		if reports[0].First.Codes[1].Texts != [4]string{"A", "B", "C", "D"} || reports[1].Second.Codes[0].Code != "P1234" {
			t.Fatal("legacy status text")
		}
		if name == "legacy-faults-type4" {
			if len(reports[1].Type4[0][0].Descriptor.Values) != 2 || len(reports[1].Type4[1][0].Descriptor.Values) != 8 || *reports[0].Type4[1][0].DescriptorKey != 320 {
				t.Fatal("type 4 descriptor width")
			}
		} else if len(reports[0].Auxiliary[1].Items) != 2 {
			t.Fatal("legacy auxiliary lists")
		}
	}
	pred := parse("predictive", 4)
	if pred[0].Kind != "DTCP5" || pred[0].Faults[0].Fields[0].Samples[0].Text != "Ordinary detection" || pred[1].Kind != "PreFFD" || len(pred[1].Faults) != 2 || len(pred[2].Faults) != 0 || pred[3].ECU != 42 || pred[3].Faults[0].Fields[0].Samples[1].Text != "Predictive detection 2" {
		t.Fatal("predictive and ordinary histories must be independent")
	}
}

func checkFaultCatalog(t *testing.T, annotate func(*testing.T, *Event) []byte) {
	example := Fault{Code: "P001011", Packed: 4113, Name: "Saved name"}
	e := &Event{Selector: &Selector{ModelID: 12481}, Captures: []Capture{}, Faults: []FaultReport{
		{Kind: "DTCP5", ECU: 372, Faults: []Fault{example, {Code: "P001011", Packed: 4114}, {Code: "P001012", Packed: 4114}}},
		{Kind: "PreFFD", ECU: 449, Faults: []Fault{example}},
		{Kind: "DTCMon", ECU: 171, First: &FaultLists{Codes: []ReportCode{{Code: "C1711"}}}, Second: &FaultLists{}},
	}}
	type code struct {
		Name    string
		Matches []struct {
			Detail string `json:"detail_text"`
		} `json:"catalog_candidates"`
	}
	var result struct {
		Reports []struct {
			Faults []code
			First  struct{ Codes []code } `json:"first_collection"`
		} `json:"fault_reports"`
	}
	if err := json.Unmarshal(annotate(t, e), &result); err != nil {
		t.Fatal(err)
	}
	engine := result.Reports[0].Faults
	if engine[0].Name != "Saved name" || len(engine[0].Matches) != 1 || len(engine[1].Matches) != 0 || len(engine[2].Matches) != 1 || engine[0].Matches[0].Detail == engine[2].Matches[0].Detail {
		t.Fatal("incorrect catalog identity")
	}
	if len(result.Reports[1].Faults[0].Matches) != 0 || len(result.Reports[2].First.Codes[0].Matches) != 1 {
		t.Fatal("catalog crossed ECU or section")
	}
}
