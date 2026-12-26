package main

import (
	"strings"
	"testing"

	"macstream/internal/tse"
)

func TestLegacyStatusCells(t *testing.T) {
	c := tse.ReportCode{Code: "C1234", Texts: [4]string{"a\x00extra", "b", "c", "d"}}
	r := tse.FaultReport{Kind: "DTCMon", First: &tse.FaultLists{Codes: []tse.ReportCode{c, c}}, Second: &tse.FaultLists{Codes: []tse.ReportCode{c}}}
	p := faultPage(&r, -1)
	if p.Layout != "enhanced4" || len(p.Report) != 2 || p.Report[0].Status1 != "a" || p.Report[1].Status2 != "b" || p.Report[0].Status3 != "" {
		t.Fatal("legacy Enhanced cells")
	}
	p = faultPage(&r, 0)
	if p.Layout != "generic4" || len(p.Report) != 1 || p.Report[0].Status1 != "a" || p.Report[0].Status2 != "c" || p.Report[0].Status3 != "d" {
		t.Fatal("legacy Generic cells")
	}
	r.First.Codes = nil
	if p := faultPage(&r, -1); p.Layout != "generic4" || len(p.Report) != 1 {
		t.Fatal("should default to the populated list")
	}
}

func TestSavedFaultSelections(t *testing.T) {
	first := tse.Fault{Code: "P1234", Name: "Saved", Fields: []tse.FaultField{
		{ID: 1, Label: "Changed", Unit: "counts", Samples: []tse.FaultSample{{Raw: 0}, {Raw: 1}}},
		{ID: 2, Label: "Same", Samples: []tse.FaultSample{{Raw: 1}, {Raw: 1, Flag: 2}}},
		{ID: 3, Label: "Empty"},
	}}
	next := tse.Fault{Code: "P1234", Fields: []tse.FaultField{{ID: 1, Label: "Changed text", Samples: []tse.FaultSample{{Text: "A"}, {Text: "B"}}}}}
	r := tse.FaultReport{ECU: 7, Kind: "DTCP5", Faults: []tse.Fault{first, next}, Enhanced: []tse.EnhancedRow{{Indices: []int{0, 1}, Pending: true, Failed: true}}}
	e := &tse.Event{Operations: []tse.OperationHistory{{}}, Faults: []tse.FaultReport{r, {ECU: 42, Kind: "PreFFD", Faults: []tse.Fault{next}}}}
	v := recordingViewer{event: e, selected: -1}
	p := v.page(1, -1, -1)
	if p.Layout != "enhanced5" || len(p.Report) != 1 || p.Report[0].Value != "2" || p.Report[0].Status1 != "" || p.Report[0].Status2 != "X" || p.Report[0].Status3 != "X" || p.Filters[4] == p.Filters[5] {
		t.Fatal("grouped status or distinct occurrences lost")
	}
	p = v.page(1, 0, 0)
	if len(p.Report) != 7 || p.Report[0].Value != "0" || p.Report[0].Unit != "counts" || p.Report[4].Detail != "No sample" || p.Report[4].Value != "" {
		t.Fatal("zero and missing observation must differ")
	}
	p = v.page(1, 0, 1)
	if len(p.Report) != 4 || p.Report[2].Detail != "A" || p.Report[2].Source != "2 · 1" {
		t.Fatal("changed field comparison crossed occurrences")
	}
	if p = v.page(1, 0, 4); len(p.Report) != 2 || p.Report[1].Detail != "B" {
		t.Fatal("occurrence selection")
	}
	if p = v.page(2, -1, -1); p.Layout != "freeze" || len(p.Report) != 2 || !strings.Contains(p.Summary, "0042") {
		t.Fatal("predictive view ownership")
	}
	if p = v.page(1, 0, 200); p.Error == "" {
		t.Fatal("invalid occurrence filter")
	}
}

func TestReportWithoutOrdinaryCodes(t *testing.T) {
	r := tse.FaultReport{Kind: "DTCP5", Permanent: []tse.ReportCode{{Code: "C0123", Descriptors: []tse.FaultField{{ID: 12, Samples: []tse.FaultSample{{Text: "Sample", Raw: 8}}}}}}}
	p := faultPage(&r, -1)
	if p.Layout != "faultDetails" || len(p.Report) != 3 || p.Report[2].Code != "C0123" || p.Report[2].Value != "8" {
		t.Fatalf("permanent data missing: %+v", p)
	}
}
