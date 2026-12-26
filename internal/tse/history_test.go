package tse

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os/exec"
	"testing"
)

// Build one event with a vehicle-level CAN report followed by one
// per-module history. The sections must not consume each other's bytes.
func historyEvent(bus, operations fixture) fixture {
	var b fixture
	b.add([]byte{0x9a, 0x53, 0xdb, 0x12, 'T', 'S', 'E', 0}, uint32(0), 0x102c, make([]byte, 12), "", "")
	start := uint32(len(b) + 14*16 + 2 + 18*16 + 4*16 + 80)
	tag := func(text string, offset uint32) {
		var name [12]byte
		copy(name[:], text)
		b.add(name[:], offset)
	}
	off := start
	for _, name := range []string{"IniCarInfo", "ConfCarInfo", "MultiPID", "FuncName", "HealthCheck", "TimeStamp", "ROBCommon", "MILMessage", "CanBus", "DualData", "DDRData", "OpeFFD", "ImgFFD", "ECUInfo"} {
		if name == "DualData" {
			off += uint32(len(bus))
		}
		tag(name, off)
	}
	b.add(1)
	tag("EcuData0449", off)
	for _, name := range []string{"DataList", "DTCMon", "DTCP5", "ATest", "ATestD", "DrvRec", "SysChk", "FuelCon", "OpeHis", "ROB", "Oscillo", "ABSHis", "ICSHis", "AFO2Sn", "PSDHis", "PreFFD", "OpeInope"} {
		if name == "ROB" {
			off += uint32(len(operations))
		}
		tag(name+"0449", off)
	}
	for _, name := range []string{"MktMonRam", "MktMonRamSSR", "TMRRep", "ErrRep"} {
		tag(name, off)
	}
	b.add([]byte{0, 1, 0x20}, make([]byte, 77), []byte(bus), []byte(operations))
	return b
}

func TestSavedHistoryBoundaries(t *testing.T) {
	var bus, op fixture
	bus.add(uint32(0xffffffff), uint32(0xffffff16), 0x1005, 1, 1, "scan", 16, make([]byte, 16), "", 0, 0, 0, 0, 1)
	bus.add(uint32(901), "Reporter", 3)
	for _, flag := range []uint32{0, 1, 2} {
		bus.add("U0012", "label", flag, "note")
	}
	// A blank detail contains 47 bytes, preceded by three uint32 values.
	bus.add(make([]byte, 2*(12+47)), 0, 0, uint32(12), uint32(13))
	op.add(uint32(0xffffffff), uint32(0xffffff13), 0x1004, 1, "visit", 16, make([]byte, 16), "", make([]byte, 13), 0)
	op.add(1, make([]byte, 9), "A", 1, uint32(9), []byte{0}, "x", "y", uint32(0), "z", 8)
	op.add(0, make([]byte, 2*(12+47)+4+47), 0, make([]byte, 80))
	good := historyEvent(bus, op)
	e, err := Parse(good)
	if err != nil || !e.HasContent() || len(e.Operations) != 1 || len(e.CAN) != 1 {
		t.Fatalf("mixed history: %v", err)
	}
	for i, want := range []string{"label", "label note", "label"} {
		if f := e.CAN[0].Systems[0].Faults[i]; f.Display != want || f.Suffix != "note" {
			t.Fatalf("fault %d: %+v", i, f)
		}
	}
	if h := e.Operations[0]; h.ECU != 449 || h.Groups[0].Items[0].Value == nil || *h.Groups[0].Items[0].Value != 0 {
		t.Fatal("lost owner or raw zero")
	}
	reject := func(data fixture) {
		t.Helper()
		if e, err := Parse(data); e != nil || err == nil {
			t.Fatal("accepted invalid history section")
		}
	}
	for i := 0; i < len(bus); i++ {
		reject(historyEvent(bus[:i], op))
	}
	for i := 0; i < len(op); i++ {
		reject(historyEvent(bus, op[:i]))
	}
	reject(historyEvent(append(bus, 0), op))
	reject(historyEvent(bus, append(op, 0)))
	base := len(good) - len(bus) - len(op)
	for _, i := range []int{base - 79, base - 78, base + 8, base + 10, base + len(bus) + 8, base + len(bus) + 10} {
		bad := append(fixture(nil), good...)
		bad[i] = 0
		reject(bad)
	}
	// OpeHis starts after ROB.
	binary.LittleEndian.PutUint32(good[30+14*16+2+10*16+12:], uint32(base))
	reject(good)
}

func checkHistoryMap(t *testing.T, read func(string) []byte) {
	for _, name := range []string{"synthetic-can-bus.tse", "synthetic-communication-check.tse"} {
		e, err := Parse(read(name))
		if err != nil || len(e.CAN) != 2 || len(e.Owners) != 0 || !e.HasContent() {
			t.Fatalf("%s: %v", name, err)
		}
		for i, r := range e.CAN {
			if len(r.First) != 2-i || len(r.First[0].Members) != 2 || r.First[0].Members[0].Flag != byte(4+i) || r.Second[0].Members[0].Text != "Stored label" || r.Third[0].Values[1] != 83 || len(r.Pairs) != 1 || r.Final[1] != uint32(222+i) {
				t.Fatalf("lost CAN collections in %s scan %d", name, i)
			}
			if i == 0 && r.First[1].Members[0] != r.First[0].Members[0] {
				t.Fatal("lost repeated member")
			}
			s := r.Systems[0]
			f := s.Faults[0]
			if name == "synthetic-communication-check.tse" {
				want := "Lost Communication with TCM"
				if i == 0 {
					want += " Sample detail"
				}
				if s.Name != "Engine" || f.Code != "U010187" || f.Display != want || f.Suffix != "Sample detail" {
					t.Fatalf("communication fault: %+v", s)
				}
			} else if f.Code != "Alpha" || f.Display != "Beta" {
				t.Fatal("filtered a saved row by live rules")
			}
		}
	}
	e, err := Parse(read("synthetic-operation-history.tse"))
	if err != nil || len(e.Operations) != 3 || !e.HasContent() {
		t.Fatalf("operation history: %v", err)
	}
	for i, r := range e.Operations {
		if r.ECU != [3]uint32{7, 7, 42}[i] || r.DirectoryIndex != i/2 || r.Index != i%2 || r.Time[6] != uint16(i) || len(r.Metadata) != 2 || len(r.Sets) != 1 || len(r.Groups) != 1 || len(r.Extended) != 1 {
			t.Fatalf("history %d lost ownership or metadata", i)
		}
		for j, g := range []OperationGroup{r.Groups[0], r.Extended[0]} {
			if len(g.Items) != 2 {
				t.Fatal("lost entries")
			}
			for k, x := range g.Items {
				if x.Text != fmt.Sprintf("Event %d.%d.%d", i, j, k) || (x.Value == nil) != (j == 1) || (x.Details != nil) != (j == 1) {
					t.Fatalf("entry %d/%d/%d", i, j, k)
				}
			}
		}
	}
}

func checkDefinitions(t *testing.T, path string) {
	cmd := exec.Command("python3", "../../script/techstream-recordings.py", path, "--definitions", "12481")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Modules []struct {
			Category int `json:"category_key"`
			Factors  []struct {
				Key int    `json:"factor_key"`
				ID  string `json:"display_id"`
			} `json:"operation_factors"`
			Behaviors []struct {
				Kind string `json:"kind"`
			} `json:"behavior_definitions"`
			Codes []struct {
				Code string `json:"code_text"`
			} `json:"communication_candidates"`
		} `json:"module_definitions"`
	}
	if err := json.Unmarshal(out, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Modules) != 56 {
		t.Fatalf("module definitions: %d", len(d.Modules))
	}
	found := map[int]bool{}
	for _, m := range d.Modules {
		switch m.Category {
		case 372:
			counts := map[string]int{}
			for _, b := range m.Behaviors {
				counts[b.Kind]++
			}
			if counts["code"] != 174 || counts["data"] != 578 {
				t.Fatalf("wrong Engine behavior catalog: %v", counts)
			}
			for _, code := range m.Codes {
				if code.Code == "U010187" {
					found[m.Category] = true
				}
			}
		case 440, 449, 459:
			if len(m.Factors) != map[int]int{440: 15, 449: 28, 459: 10}[m.Category] {
				t.Fatalf("factor count for %d", m.Category)
			}
			for _, f := range m.Factors {
				if (m.Category == 440 && f.ID == "X0A13") || (m.Category == 449 && f.ID == "X2300") || (m.Category == 459 && f.Key == 5123 && f.ID == "") {
					found[m.Category] = true
				}
			}
		}
	}
	if len(found) != 4 {
		t.Fatalf("definition checks: %v", found)
	}
}
