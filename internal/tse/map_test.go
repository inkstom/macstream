package tse

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

// The private map is optional. Exercise its original offline writer examples
// without checking recordings, catalogs or archive-supplied code into MacStream.
func TestLocalMap(t *testing.T) {
	path := os.Getenv("MACSTREAM_TECHSTREAM_MAP")
	if path == "" {
		t.Skip("set MACSTREAM_TECHSTREAM_MAP to the local map ZIP")
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	read := func(name string) []byte {
		f, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
		if err != nil {
			t.Fatal(err)
		}
		if len(b) > MaxSize {
			t.Fatal("oversized fixture")
		}
		return b
	}
	t.Run("Monitors", func(t *testing.T) { checkMonitorMap(t, read) })
	t.Run("FaultReports", func(t *testing.T) { checkFaultReports(t, read) })
	t.Run("Definitions", func(t *testing.T) { checkDefinitions(t, path) })
	t.Run("SavedHistory", func(t *testing.T) { checkHistoryMap(t, read) })
	t.Run("TimeStamp", func(t *testing.T) { checkTimeStampMap(t, read) })
	t.Run("Display", func(t *testing.T) { checkDisplayMap(t, read) })
	t.Run("Snapshot", func(t *testing.T) { checkSnapshotMap(t, read) })
	t.Run("Recordings", func(t *testing.T) {
		counts := map[string]int{}
		for _, f := range z.File {
			if !strings.HasSuffix(f.Name, ".tse") {
				continue
			}
			event, err := Parse(read(f.Name))
			if err != nil {
				if f.Name != "synthetic-two-ecu.tse" || !strings.Contains(err.Error(), "truncated record") {
					t.Errorf("%s: %v", f.Name, err)
				}
				counts["rejected"]++
				t.Logf("%s: %v", f.Name, err)
				continue
			}
			if event.HasContent() {
				counts["viewable"]++
			}
			counts["CAN reports"] += len(event.CAN)
			counts["operation reports"] += len(event.Operations)
			counts["time stamps"] += len(event.TimeStamps)
			counts["behavior reports"] += len(event.Behaviors)
			counts["error reports"] += len(event.Errors)
			for _, r := range event.Faults {
				counts[r.Kind]++
			}
			if len(event.Health) > 0 {
				counts["health events"]++
				counts["reports"] += len(event.Health)
			}
			if len(event.Captures) == 0 {
				counts["no recordings"]++
				continue
			}
			counts["decoded"]++
			for _, c := range event.Captures {
				counts[c.Kind]++
			}
		}
		want := map[string]int{
			"viewable": 83, "health events": 15, "reports": 16, "time stamps": 2,
			"FuelCon": 3, "Oscillo": 4, "behavior reports": 5, "error reports": 2,
			"DTCMon": 6, "DTCP5": 16, "PreFFD": 3,
			"CAN reports": 4, "operation reports": 3,
			"decoded": 56, "no recordings": 27, "rejected": 1,
			"DataList": 97, "DrvRec": 6, "DualData": 20, "ATest": 13, "ATestD": 3,
		}
		if !reflect.DeepEqual(counts, want) {
			t.Fatalf("recording inventory changed: %v, want %v", counts, want)
		}
		t.Logf("Recording inventory: %v", counts)
	})
	t.Run("SavedTest", func(t *testing.T) {
		e, err := Parse(read("synthetic-active-dual-session.tse"))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(e.Owners, []uint32{224, 162, 449}) || len(e.Captures) != 3 {
			t.Fatal("incorrect directory ownership")
		}
		for i, a := range e.Captures {
			if a.Kind != "ATestD" || a.Index != []int{0, 1, 0}[i] || a.DirectoryIndex == nil || *a.DirectoryIndex != []int{0, 0, 1}[i] || len(a.Systems) != 2 || a.Test == nil {
				t.Fatalf("capture %d: incorrect structure", i)
			}
			ids := []uint32{162, 224}
			display := []uint16{3, 8500, 85}
			if i == 0 {
				ids = []uint32{224, 162}
				display = []uint16{3, 34, 8500, 99}
			}
			for j, s := range a.Systems {
				if j == 1 {
					display = s.Selection
				}
				if s.Index != j || s.ECU != ids[j] || len(s.Signals) != 3 || !reflect.DeepEqual(s.DisplayIDs, display) {
					t.Fatalf("capture %d, system %d: unexpected selection", i, j)
				}
				for k, sig := range s.Signals {
					if sig.Ordinal != k || sig.Item != []uint16{34, 3, 34}[k] || len(sig.Samples) != 3 {
						t.Fatal("missing definition or samples")
					}
					for n, x := range sig.Samples {
						if x.Raw == nil || *x.Raw != []int32{514, 4, 518}[n] || x.Tick != [2][3]uint32{{1000, 1041, 1099}, {1017, 1064, 1142}}[j][n] {
							t.Fatalf("unexpected packet %d: capture %d system %d signal %d", n, i, j, k)
						}
					}
				}
			}
		}
	})
	annotate := func(t *testing.T, event *Event) []byte {
		t.Helper()
		input, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("python3", "../../script/techstream-recordings.py", path)
		cmd.Stdin = bytes.NewReader(input)
		cmd.Stderr = os.Stderr
		output, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}

		return output
	}
	t.Run("ScopeOwner", func(t *testing.T) {
		e, err := Parse(read("synthetic-scope-channel-samples.tse"))
		if err != nil {
			t.Fatal(err)
		}
		e.Selector = &Selector{ModelID: 12481}
		e.Captures[0].Systems[0].ECU = 372
		output := annotate(t, e)
		if !bytes.Contains(output, []byte(`"Engine"`)) || bytes.Contains(output, []byte(`"field_candidates"`)) {
			t.Fatal("scope must retain its owner without assigning ECU Data List fields to channels")
		}
	})
	t.Run("FaultCatalog", func(t *testing.T) {
		checkFaultCatalog(t, annotate)
	})
	t.Run("Health", func(t *testing.T) {
		report := func(name string) []HealthReport {
			t.Helper()
			e, err := Parse(read("synthetic-" + name + ".tse"))
			if err != nil {
				t.Fatal(err)
			}
			return e.Health
		}
		visits := report("health-check")
		if len(visits) != 2 || visits[0].Name != "Visit 1" || len(visits[0].Lists[0]) != 2 || visits[0].Lists[0][1].Text != "Main Body" || len(visits[1].Lists[0]) != 0 || len(visits[1].Lists[1]) != 1 || visits[1].Lists[1][0].Text != "ABS" {
			t.Fatal("incorrect visit order or row ownership")
		}
		for _, name := range []string{"permanent-reader", "permanent-writer"} {
			r := report(name)[0]
			if r.HasPermanent == nil || !*r.HasPermanent || len(r.Results) != 3 || r.Results[0].Permanent[1].Code != "P2345" || r.Results[0].Permanent[0].Code != r.Results[0].Faults[0].Code || r.Results[1].Permanent[0].Code != "P1234" {
				t.Fatalf("%s: incorrect permanent code associations", name)
			}
		}
		updates := report("health-calibrations")[0].Results
		if updates[0].Updates[0].Availability != "YES" || updates[0].Updates[1].Availability != "NA" || updates[1].Updates[0].Availability != "ERROR" {
			t.Fatal("incorrect calibration result")
		}
		e, err := Parse(read("synthetic-tundra-health-check.tse"))
		if err != nil {
			t.Fatal(err)
		}
		if e.Selector == nil || e.Selector.ModelID != 12481 {
			t.Fatal("wrong model")
		}
		rows := e.Health[0].Results
		if len(rows) != 3 || rows[0].Category != 449 || *rows[0].DirectoryIndex != 1 || rows[1].Category != 372 || *rows[1].DirectoryIndex != 0 || rows[2].Category != 999 || rows[2].DirectoryIndex != nil {
			t.Fatal("incorrect ECU ownership")
		}
		for _, r := range rows[:2] {
			if r.First[0].Code != "C1234" || r.Second[0].Code != "C1234" {
				t.Fatal("lost a code occurrence")
			}
		}
		fault := rows[0].Faults[0]
		if fault.Code != "P1234" || fault.Fields[0].ID != 21 || !reflect.DeepEqual(fault.Fields[0].Samples, []FaultSample{{Raw: 7, Text: "Before"}, {Raw: 8, Text: "At fault"}}) {
			t.Fatal("incorrect fault samples")
		}
		var mapped struct {
			Reports []struct {
				Results []struct {
					Modules []struct{ Module string } `json:"module_candidates"`
				} `json:"extended_results"`
			} `json:"health_checks"`
		}
		if err := json.Unmarshal(annotate(t, e), &mapped); err != nil {
			t.Fatal(err)
		}
		m := mapped.Reports[0].Results
		if m[0].Modules[0].Module != "Main Body" || m[1].Modules[0].Module != "Engine" || len(m[2].Modules) != 0 {
			t.Fatal("incorrect offline module names")
		}
	})
	t.Run("Substitution", func(t *testing.T) {
		e, err := Parse(read("synthetic-tundra-model-id.tse"))
		if err != nil {
			t.Fatal(err)
		}
		var report struct {
			Captures []struct {
				Systems []struct {
					ECU     int `json:"ecu_id"`
					Signals []struct {
						Item    int `json:"item_id"`
						Section int
						Rows    []int `json:"field_rows"`
					}
				}
			}
		}
		if err := json.Unmarshal(annotate(t, e), &report); err != nil {
			t.Fatal(err)
		}
		for _, c := range report.Captures {
			for _, s := range c.Systems {
				for _, sig := range s.Signals {
					if s.ECU == 372 && sig.Item == 8500 && sig.Section == 62 && reflect.DeepEqual(sig.Rows, []int{39}) {
						return
					}
				}
			}
		}
		t.Fatal("missing substituted engine field")
	})
	t.Run("Flags", func(t *testing.T) {
		e, err := Parse(read("synthetic-dual-snapshot-flags.tse"))
		if err != nil {
			t.Fatal(err)
		}
		if len(e.Captures) != 2 {
			t.Fatal("expected two captures")
		}
		for i, c := range e.Captures {
			p, err := NewPlayback(&c)
			if err != nil {
				t.Fatal(err)
			}
			if c.Systems[0].ECU != []uint32{7, 42}[i] || len(c.Flags) != 2 {
				t.Fatal("orientation or flags changed")
			}
			if i == 0 {
				for flag, right := range []uint32{1017, 1064} {
					f, err := p.Seek(0, flag)
					if err != nil || f.Count != 6 || f.Rows[0].Sample.Tick != 1041 || f.Rows[2].Sample.Tick != right || f.Rows[3].Sample != nil {
						t.Fatalf("flag %d: %+v, %v", flag, f, err)
					}
				}
			}
		}
	})
	t.Run("Dual", func(t *testing.T) {
		data := read("synthetic-tundra-dual-session.tse")
		event, err := Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range []int{0, 8, 25, len(data) / 2, len(data) - 1} {
			if got, err := Parse(data[:n]); err == nil || got != nil {
				t.Fatalf("accepted prefix of %d bytes", n)
			}
		}
		output := annotate(t, event)
		var actual, expected any
		if err := json.Unmarshal(output, &actual); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(read("tundra-dual-import-expected.json"), &expected); err != nil {
			t.Fatal(err)
		}
		compare(t, "event", expected, actual)
	})
}

func compare(t *testing.T, path string, want, got any) {
	t.Helper()
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			t.Fatalf("%s: expected object", path)
		}
		for k, v := range w {
			value, present := g[k]
			if !present {
				t.Fatalf("%s: missing %s", path, k)
			}
			compare(t, path+"."+k, v, value)
		}
	case []any:
		g, ok := got.([]any)
		if !ok || len(w) != len(g) {
			t.Fatalf("%s: want array of length %d, got %d", path, len(w), len(g))
		}
		for i, v := range w {
			compare(t, fmt.Sprintf("%s[%d]", path, i), v, g[i])
		}
	default:
		if !reflect.DeepEqual(want, got) {
			t.Fatalf("%s: got %v, want %v", path, got, want)
		}
	}
}
