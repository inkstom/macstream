package main

import (
	"strings"
	"testing"

	"macstream/internal/tse"
)

func TestSavedHistorySelection(t *testing.T) {
	member := tse.CANMember{Name: "Repeated"}
	r := tse.CANReport{
		First:   []tse.CANGroup{{Name: "Bus", Members: []tse.CANMember{member}}, {Name: "Bus", Members: []tse.CANMember{member, {Name: "Other"}}}},
		Systems: []tse.CommunicationSystem{{Name: "A", Faults: []tse.CommunicationFault{{Code: "U1234", Display: "Reported by A"}}}, {Name: "B", Faults: []tse.CommunicationFault{{Code: "U1234", Display: "Reported by B"}}}},
	}
	op := tse.OperationHistory{ECU: 449, Groups: []tse.OperationGroup{{Name: "Lock", Items: []tse.OperationItem{{Text: "First"}}}}, Extended: []tse.OperationGroup{{Name: "Lock", Items: []tse.OperationItem{{Text: "Second"}}}}}
	v := recordingViewer{event: &tse.Event{Health: []tse.HealthReport{{}}, TimeStamps: []tse.TimeStamp{{}}, CAN: []tse.CANReport{r, {}}, Operations: []tse.OperationHistory{op}}}
	if p := v.page(2, -1, -1); p.Layout != "bus" || len(p.Filters) != 3 || p.Filters[1] == p.Filters[2] || len(p.Report) != 6 {
		t.Fatalf("bus groups %+v", p)
	}
	if p := v.page(2, 0, 1); len(p.Report) != 3 || p.Report[2].Label != "Other" {
		t.Fatal("lost selected group")
	}
	if p := v.page(3, 0, 1); p.Layout != "communication" || len(p.Report) != 1 || p.Report[0].Source != "B" || p.Report[0].Label != "Reported by B" {
		t.Fatal("lost DTC ownership")
	}
	if p := v.page(3, 0, -1); len(p.Report) != 2 || p.Report[0].Source != "A" {
		t.Fatal("repeated codes lost on reset")
	}
	if p := v.page(5, -1, -1); len(p.Report) != 0 || !strings.Contains(p.Summary, "No saved communication codes") {
		t.Fatal("empty report")
	}
	if p := v.page(6, 0, 1); p.Layout != "operation" || len(p.Report) != 2 || p.Report[1].Detail != "Second" || !strings.Contains(p.Summary, "0449") {
		t.Fatal("wrong operation group")
	}
	if p := v.page(6, 0, 0); p.Report[1].Detail != "First" {
		t.Fatal("standard history filter")
	}
	if v.page(7, -1, -1).Error == "" {
		t.Fatal("unknown report")
	}
}

func TestReportFilterLimit(t *testing.T) {
	r := tse.CANReport{First: make([]tse.CANGroup, 1001)}
	p := busPage(&r, -1)
	if len(p.Filters) != 1001 || len(p.Report) != 1002 || !strings.Contains(p.Summary, "filters shown") {
		t.Fatal("filter bound must preserve the rows")
	}
}
