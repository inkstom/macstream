package tse

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"testing"
)

// Use native integer results from the local archive, independent of its Python tools.
func checkDisplayMap(t *testing.T, read func(string) []byte) {
	t.Helper()
	numbers := func(name string, visit func([]int64)) {
		r := csv.NewReader(bytes.NewReader(read(name)))
		rows, err := r.ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows[1:] {
			values := make([]int64, len(row))
			for i, cell := range row {
				values[i], err = strconv.ParseInt(cell, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
			}
			visit(values)
		}
	}
	checked := 0
	numbers("numeric-conversion-checks.csv", func(n []int64) {
		scale := Scale{uint8(n[1]), int32(n[2]), int32(n[3]), int32(n[4]), 0}
		if got := scale.integer(uint32(n[5]), int(n[0])); got != int32(n[6]) {
			t.Fatalf("numeric %v: got %d", n, got)
		}
		checked++
	})
	if checked != 432 {
		t.Fatalf("checked %d standard scales", checked)
	}
	checked = 0
	numbers("special-conversion-checks.csv", func(n []int64) {
		if n[0] != 6 && n[0] != 24 {
			return
		}
		sig := Signal{Kind: uint16(n[0]), Last: 15, Scale: Scale{0, int32(n[1]), int32(n[2]), int32(n[3]), 0}}
		raw := int32(n[4])
		x := Sample{Raw: &raw}
		x.format(&sig)
		if x.Display == nil || *x.Display != fmt.Sprint(n[5]) {
			t.Fatalf("special %v: %+v", n, x)
		}
		checked++
	})
	if checked != 72 {
		t.Fatalf("checked %d light conversions", checked)
	}
	// Spot-check packet extraction through display, including missing and
	// repeated labels, signed values, threshold text and both byte orders.
	for _, tc := range []struct {
		name    string
		capture int
		want    [][]string
	}{
		{"switch-states", 1, [][]string{{"Unlock", "Lock", "Unlock"}, {"Open", "Close", "Open"}}},
		{"state-formatter", 1, [][]string{{"First", noData, "First"}, {noData, "Five", noData}}},
		{"decimal-playback", 1, [][]string{{" 1.24", "-0.14", " 0.01"}, {"124", "-14", "1"}}},
		{"hex-playback", 1, [][]string{{"000A", "12AB", "FEDC"}, {"0A00", "AB12", "DCFE"}, {"00A", "2AB", "EDC"}}},
		{"byte-text", 1, [][]string{{"ABC123", "AB", ""}, {"321CBA", "ZYX", "\\xffDCBA"}}},
		{"range-playback", 0, [][]string{{"0", "10", "2540", "Unknown"}}},
		{"float-playback", 0, [][]string{{"1.13", "-1.13", "0.00", noData}}},
	} {
		event, err := Parse(read("synthetic-" + tc.name + ".tse"))
		if err != nil {
			t.Fatal(err)
		}
		signals := event.Captures[tc.capture].Systems[0].Signals
		if len(signals) != len(tc.want) {
			t.Fatalf("%s: %d definitions", tc.name, len(signals))
		}
		for i, want := range tc.want {
			got := signals[i].Samples
			if len(got) != len(want) {
				t.Fatalf("%s signal %d: %d samples", tc.name, i, len(got))
			}
			for j, text := range want {
				if got[j].Display == nil || *got[j].Display != text {
					t.Fatalf("%s signal %d sample %d: want %q, got %+v", tc.name, i, j, text, got[j])
				}
			}
		}
	}
}
