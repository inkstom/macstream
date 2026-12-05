package main

import "testing"

func TestCompareEvidence(t *testing.T) {
	previous := []evidenceReading{
		{Name: "Rear sliding glass", Status: "READ OK", Detail: "Data length 1 · 00"},
		{Name: "Interior lamps", Status: "NO REPLY"},
		{Name: "Headlight switch", Status: "READ OK", Detail: "Data length 1 · 01"},
	}
	current := []evidenceReading{
		{Name: "Headlight switch", Status: "READ OK", Detail: "Data length 1 · 01"},
		{Name: "Rear sliding glass", Status: "READ OK", Detail: "Data length 1 · 01"},
		{Name: "Interior lamps", Status: "READ OK", Detail: "Data length 1 · 00"},
		{Name: "New record", Status: "READ OK"},
	}
	if changes := compareEvidence(nil, current); changes != 0 {
		t.Fatalf("initial capture reported %d changes", changes)
	}
	if changes := compareEvidence(previous, current); changes != 2 {
		t.Fatalf("reported %d changes, want 2", changes)
	}
	for i, want := range []string{"", "Data changed · previous Data length 1 · 00", "Reply changed · NO REPLY → READ OK", ""} {
		if current[i].Change != want {
			t.Errorf("%s: got %q, want %q", current[i].Name, current[i].Change, want)
		}
	}
}

func TestSignalMapDemo(t *testing.T) {
	entries := loadSignalMap()
	engine := false
	for _, entry := range entries {
		switch entry.ECU {
		case "Engine":
			engine = true
		case "Main Body":
			if engine {
				t.Fatalf("%s follows engine entries; engine reads must come last to reset flow control", entry.ID)
			}
		default:
			t.Fatalf("unknown module %q", entry.ECU)
		}
	}
	first := readSignalMap(nil, entries, false)
	if changes := compareEvidence(nil, first); changes != 0 || len(first) != len(entries) || first[0].Status != "READ OK" {
		t.Fatalf("first demo read: %d rows, %d changes, %+v", len(first), changes, first[0])
	}
	decoded := false
	for _, row := range first {
		if row.Name == "0x101A · FL Door Lock Position Switch Status" {
			decoded = row.Module == "Main Body" && row.Evidence == "VERIFIED" && row.Detail == "Unlocked · 01"
		}
	}
	if !decoded {
		t.Error("driver door lock did not decode as a verified Main Body reading")
	}
	second := readSignalMap(nil, entries, true)
	if changes := compareEvidence(first, second); changes != 1 {
		t.Fatalf("second demo read reported %d changes, want 1", changes)
	}
}
