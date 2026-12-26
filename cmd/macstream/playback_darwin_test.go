package main

import (
	"strings"
	"testing"

	"macstream/internal/tse"
)

func TestOfflineRecordingAndHealthViews(t *testing.T) {
	c := tse.Capture{Kind: "DataList", Flags: []tse.Marker{{Tick: 100, Memo: "event"}}, Systems: []tse.System{
		{ECU: 449, Signals: []tse.Signal{{Item: 21, Samples: []tse.Sample{{Tick: 100}, {Tick: 110, Elapsed: 10}}}}},
	}}
	r := tse.HealthReport{}
	r.Lists[1] = []tse.ResultRow{{Text: "Only in second list"}}
	r.Results = []tse.ECUResult{{Category: 999, Faults: []tse.Fault{{Code: "P1234", Fields: []tse.FaultField{
		{ID: 21, Label: "Switch", Samples: []tse.FaultSample{{Raw: 7, Text: "Before"}, {Raw: 8, Text: "At fault"}}},
	}}}}}
	v := recordingViewer{event: &tse.Event{Captures: []tse.Capture{c}, Health: []tse.HealthReport{r}}, selected: -1}
	first := v.page(0, -1, -1)
	if first.SnapshotNumber != 1 || len(first.Flags) != 1 || first.Tick != 100 || first.Rows[0].ECU != 449 {
		t.Fatalf("capture: %+v", first)
	}
	if next := v.page(0, 1, -1); next.Tick != 110 || next.Flags != nil {
		t.Fatalf("next: %+v", next)
	}
	visit := v.page(1, -1, -1)
	if len(visit.Report) != 5 || visit.Report[1].Source != "Unmatched ECU" || visit.Report[3].Value != "7" || visit.Report[4].Detail != "At fault" || visit.Rows != nil || !strings.Contains(visit.Summary, "1 list entry") || strings.Contains(visit.Summary, "indicator") {
		t.Fatalf("report: %+v", visit)
	}
	if reset := v.page(0, -1, -1); reset.Tick != 100 || len(reset.Flags) != 1 || reset.Report != nil {
		t.Fatal("capture not reset")
	}
	if bad := v.page(2, -1, -1); bad.Error == "" {
		t.Fatal("accepted nonexistent report")
	}
}

func TestHealthReportDisplayLimit(t *testing.T) {
	report := tse.HealthReport{}
	report.Lists[0] = make([]tse.ResultRow, 10001)
	page := healthPage(report)
	if len(page.Report) != 10000 || !strings.Contains(page.Summary, "macstream-tse") || len(report.Lists[0]) != 10001 {
		t.Fatal("report must show the display limit and preserve source data")
	}
}
