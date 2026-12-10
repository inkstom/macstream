package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"macstream/internal/wican"
)

func TestParseDiscoveryRange(t *testing.T) {
	if from, to, err := parseDiscoveryRange("0x1000 - 10ff"); err != nil || from != 0x1000 || to != 0x10FF {
		t.Fatalf("got %X %X %v", from, to, err)
	}
	for _, bad := range []string{"10FF-1000", "1000-2000", "zz-1000", "1000"} {
		if _, _, err := parseDiscoveryRange(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, to, err := parseDiscoveryRange("F000-FFFF"); err != nil || to != 0xFFFF {
		t.Fatalf("top of the range: %X %v", to, err)
	}
}

// Main Body answers one record, locks one, refuses one in this session and lacks the rest; the sweep keeps three.
func TestDiscoverWiCAN(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		json.NewDecoder(r.Body).Decode(&request)
		if !strings.HasPrefix(request["cmd"], "22") || !strings.Contains(request["init"], "ATCEA40;") {
			t.Errorf("unexpected request %v", request)
		}
		replies := map[string]string{"221001": "758 40 04 62 10 01 2A", "221002": "758 40 03 7F 22 33",
			"221003": "758 40 03 7F 22 22"}
		reply, ok := replies[request["cmd"]]
		if !ok {
			reply = "758 40 03 7F 22 31"
		}
		io.WriteString(w, `{"ok":true,"raw":"`+reply+`"}`)
	}))
	defer server.Close()
	bus, err := wican.Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	updates := 0
	run := discover(bus, "Main Body", 0x1000, 0x101F, nil, func(discoveryRun) { updates++ })
	if run.Error != "" || run.Running || run.Done != 32 || run.Route != "0x750 / 40" || len(run.Rows) != 3 || updates == 0 {
		t.Fatalf("run = %+v", run)
	}
	if r := run.Rows[0]; r.Name != "0x1001" || r.Status != "READ OK" || !strings.HasSuffix(r.Detail, "· 2A") {
		t.Errorf("answered row = %+v", r)
	}
	if r := run.Rows[1]; r.Status != "NRC 0x33" || !strings.HasSuffix(r.Detail, "needs security access") {
		t.Errorf("locked row = %+v", r)
	}
	if r := run.Rows[2]; r.Status != "NRC 0x22" || !strings.Contains(r.Detail, "session or vehicle state") {
		t.Errorf("refused row = %+v", r)
	}
	if _, err := discoveryRoute("Smart Key"); err != nil {
		t.Errorf("single-candidate module has no route: %v", err)
	}
	if _, err := discoveryRoute("Four Wheel Drive"); err == nil {
		t.Error("an unsearched module got a route")
	}
}

// A sweep stops once the module goes quiet instead of reading the rest of the range into the void.
func TestDiscoverStopsWhenSilent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		io.WriteString(w, `{"ok":true,"raw":"NO DATA"}`)
	}))
	defer server.Close()
	bus, err := wican.Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	run := discover(bus, "Engine", 0x1000, 0x10FF, nil, nil)
	if run.Done != discoverySilence || !strings.Contains(run.Error, "no reply") {
		t.Fatalf("run = %+v", run)
	}
}

// Try Demo finds exactly the Signal Map records captured in the range, marked against the Techstream catalog.
func TestDiscoverDemo(t *testing.T) {
	samples := loadSignalMap()
	want := 0
	for _, s := range samples {
		if s.ECU == "Main Body" && s.DID >= 0x1000 && s.DID <= 0x10FF {
			want++
		}
	}
	run := discover(nil, "Main Body", 0x1000, 0x10FF, samples, nil)
	if want == 0 || len(run.Rows) != want || run.Done != 256 || run.Error != "" {
		t.Fatalf("rows = %d, want %d; run = %+v", len(run.Rows), want, run)
	}
	for _, r := range run.Rows {
		if !strings.HasPrefix(r.Detail, "In catalog · ") && !strings.HasPrefix(r.Detail, "Not in catalog · ") {
			t.Fatalf("row = %+v", r)
		}
	}
}
