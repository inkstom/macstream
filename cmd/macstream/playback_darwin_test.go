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

func TestTimeStampView(t *testing.T) {
	r := tse.TimeStamp{Name: "Saved", Time: [8]uint16{2024, 12, 0, 9, 13, 14, 15, 0}, Systems: []tse.StampSystem{{Name: "Engine", Codes: []tse.StampCode{{Code: "C1000"}}, Faults: []tse.Fault{{Code: "P1234", Fields: []tse.FaultField{{ID: 9, Samples: []tse.FaultSample{{Raw: 21, Text: "Captured"}}}}}}}}}
	v := recordingViewer{event: &tse.Event{Health: []tse.HealthReport{{}}, TimeStamps: []tse.TimeStamp{r, {}}}, selected: -1}
	p := v.page(1, -1, -1)
	if !strings.Contains(p.Summary, "Report time 12/09/2024 13:14:15") || len(p.Report) != 5 || p.Report[1].Label != "Engine" || p.Report[2].Code != "C1000" || p.Report[4].Code != "P1234" || p.Report[4].Detail != "Captured" || p.Report[4].Value != "21" || p.Report[4].ECU != "" {
		t.Fatalf("report = %+v", p)
	}
	if p := v.page(2, -1, -1); p.Summary != "Saved Time Stamp" || len(p.Report) != 1 {
		t.Fatal("missing time should remain unknown")
	}
	if v.page(3, -1, -1).Error == "" {
		t.Fatal("accepted nonexistent report")
	}
}
