package main

import (
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"macstream/internal/diag"
)

func TestSessionsSaveCompareAndExport(t *testing.T) {
	dir := t.TempDir()
	sessionDir = func() (string, error) { return dir, nil }

	state := viewState{VIN: "JTDDEM00000000001", Adapter: "Simulated Toyota · CAN", Demo: true}
	record(&state, savedSession{Kind: "signal-map", Time: "2026-12-05T13:00:00-05:00", Rows: []evidenceReading{
		{Module: "Main Body", Name: "0x101A · Door", Status: "READ OK", Detail: "00"},
		{Module: "Main Body", Name: "0x1019 · Door", Status: "READ OK", Detail: "01"},
	}})
	older := state.Saved["signal-map"]
	// Same second again: must not overwrite the first file.
	record(&state, savedSession{Kind: "signal-map", Time: "2026-12-05T13:00:00-05:00", Rows: []evidenceReading{
		{Module: "Main Body", Name: "0x101A · Door", Status: "READ OK", Detail: "01"},
		{Module: "Engine", Name: "0x1040 · Fuel cut", Status: "READ OK", Detail: "00"},
	}})
	newer := state.Saved["signal-map"]
	if state.SaveError != "" || older == "" || newer == older {
		t.Fatalf("saved %q and %q, error %q", older, newer, state.SaveError)
	}
	record(&state, savedSession{Kind: "scan", Time: "2026-12-05T14:00:00-05:00", Modules: []diag.Module{
		{Name: "Stored powertrain codes", Address: "0x7E0", Result: "1 reported", Codes: []diag.Code{{Code: "P0420", Status: "Stored", Detail: "Powertrain"}}},
	}})

	list := listSessions()
	if len(list) != 3 || list[0].Kind != "scan" || list[0].Summary != "1 module · 1 trouble code" || list[0].Rows != nil {
		t.Fatalf("list = %+v", list)
	}

	compared, err := viewSession(newer, older)
	if err != nil {
		t.Fatal(err)
	}
	changes := map[string]string{}
	for _, row := range compared.Rows {
		changes[row.Name] = row.Change
	}
	if compared.Changes != 3 || changes["0x101A · Door"] != "Data changed · previous 00" ||
		changes["0x1040 · Fuel cut"] != "New in this session" || changes["0x1019 · Door"] != "Gone · was READ OK" {
		t.Fatalf("compare = %d %v", compared.Changes, changes)
	}
	if _, err := viewSession(newer, list[0].File); err == nil {
		t.Fatal("compared a Signal Map read with a health check")
	}

	if err := renameSession(list[0].File, "  Before   battery swap "); err != nil {
		t.Fatal(err)
	}
	if renamed := listSessions(); len(renamed) != 3 || renamed[0].Name != "Before battery swap" || renamed[0].Summary != list[0].Summary {
		t.Fatalf("after rename = %+v", renamed)
	}
	if report, _ := exportSession(list[0].File, "report"); !strings.HasPrefix(report, "MacStream · Before battery swap · Health Check\n") {
		t.Fatalf("report = %q", report)
	}
	if renameSession("../escape.json", "x") == nil {
		t.Fatal("renamed a file outside the sessions folder")
	}

	csv, _ := exportSession(list[0].File, "csv")
	if !strings.Contains(csv, "Stored powertrain codes,P0420,,Stored,Powertrain,") {
		t.Fatalf("csv = %q", csv)
	}
	report, _ := exportSession(list[0].File, "report")
	if !strings.Contains(report, "VIN: JTDDEM00000000001") || !strings.Contains(report, "  P0420 · Stored\n      Powertrain\n") {
		t.Fatalf("report = %q", report)
	}

	for _, name := range []string{"../escape.json", "/etc/passwd", "notes.txt", ""} {
		if _, err := loadSession(name); err == nil {
			t.Fatalf("loaded %q", name)
		}
	}
}

func TestPublicReportRemovesVehicleIdentity(t *testing.T) {
	const full = "5TFDY5F11PX000001"
	vinHex := strings.ToUpper(hex.EncodeToString([]byte(full)))
	report := publicReport(savedSession{Title: "ECU Evidence", Name: "Grandpa's truck", VIN: full, Adapter: "WiCAN Pro", Time: "2026-12-05T13:42:07-05:00",
		Rows: []evidenceReading{
			{Module: "Engine", Name: "0xF190 · VIN", Status: "READ OK", Detail: fmt.Sprintf("% X", []byte(full))},
			{Module: "Engine", Name: "Mode 09 VIN", Status: "READ OK", Detail: full, Evidence: vinHex},
			{Module: "Main Body", Name: "0x101A · Door", Status: "READ OK", Detail: "01"},
		}})
	for _, leak := range []string{full, "000001", "Grandpa", "13:42", "35 54 46"} {
		if strings.Contains(report, leak) {
			t.Errorf("public report contains %q:\n%s", leak, report)
		}
	}
	for _, want := range []string{"VIN: 5TFDY5F11PX******\n", "Time: 2026-12-05\n", "0x101A · Door\n      READ OK · 01"} {
		if !strings.Contains(report, want) {
			t.Errorf("public report lacks %q:\n%s", want, report)
		}
	}
}
