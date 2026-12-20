package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"macstream/internal/diag"
	"macstream/internal/wican"
)

func TestScanTundraModules(t *testing.T) {
	var cmds []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		json.NewDecoder(r.Body).Decode(&request)
		if request["type"] == "std" { // engine speed 0 for the clear check
			io.WriteString(w, `{"ok":true,"payload":"04 41 0C 00 00"}`)
			return
		}
		if !strings.Contains(request["init"], "ATCEA40;") {
			io.WriteString(w, `{"ok":true,"raw":"NO DATA"}`)
			return
		}
		cmds = append(cmds, request["cmd"])
		replies := map[string]string{
			// B1036-1C, confirmed and failed now
			"1902FF": `758 40 10 07 59 02 FF 90 36 1C\r758 40 21 09`,
			// record 1 holds 0x101A (FL door lock, one byte) and 0x0103 (odometer record, four bytes as captured)
			"190490361CFF": `758 40 10 11 59 04 90 36 1C\r758 40 21 09 01 02 10 1A 00\r758 40 22 01 03 02 00 77 1D`,
			"14FFFFFF":     "758 40 01 54",
		}
		io.WriteString(w, `{"ok":true,"raw":"`+replies[request["cmd"]]+`"}`)
	}))
	defer server.Close()
	bus, err := wican.Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	temporaryScanSessions(t)
	session := diag.Session{Bus: loggedBus{bus}, Address: 0x7E0}
	state := viewState{Connected: true, WiCAN: true, Profile: "tundra", VIN: "known"}
	scan(session, &state)
	if len(state.Modules) != 3+len(tundraCheck) {
		t.Fatalf("%d modules, want powertrain and %d Tundra modules", len(state.Modules), len(tundraCheck))
	}
	modules := state.Modules[3:]
	var body diag.Module
	for _, m := range modules {
		if m.Address == "0x750 / 40" {
			body = m
		} else if m.Result != "no ECU response" {
			t.Fatalf("%s at %s: %q", m.Name, m.Address, m.Result)
		}
	}
	if body.Result != "1 reported" || len(body.Codes) != 1 {
		t.Fatalf("Main Body = %+v", body)
	}
	code := body.Codes[0]
	if code.Code != "90361C" || !strings.HasPrefix(code.Detail, "Toyota: Sub CPU AD Conversion · Circuit Voltage Out of Range") {
		t.Fatalf("code = %+v", code)
	}
	frame := strings.Join(code.FreezeFrame, "\n")
	if !strings.Contains(frame, "Record 1 · FL Door Lock Position Switch Status: Lock") || strings.Contains(frame, "and after") {
		t.Fatalf("freeze frame:\n%s", frame)
	}

	cmds = nil
	results := clearCodes(session, []diag.Module{body}, "other")
	if len(cmds) != 0 || len(results) != 1 || results[0].Result == "Cleared" {
		t.Fatalf("gateway clear outside Tundra: %+v, commands %v", results, cmds)
	}
	results = clearCodes(session, []diag.Module{body}, "tundra")
	if len(results) != 1 || results[0].Result != "Cleared" || strings.Join(cmds, " ") != "14FFFFFF" {
		t.Fatalf("clear = %+v, commands %v", results, cmds)
	}
}

func TestDecodeFreezeFrameUnknownLength(t *testing.T) {
	module, _ := moduleByFile([]string{"JBUnity_P5.ddb"})
	lines := decodeFreezeFrame([]byte{0x04, 0x90, 0x36, 0x1C, 0x09, 0x02, 0x01, 0xFE, 0xFE, 0xAA, 0xBB}, module, nil)
	if len(lines) != 1 || lines[0] != "Record 2 · 0xFEFE and after: AA BB" {
		t.Fatalf("lines = %q", lines)
	}
	if lines := decodeFreezeFrame([]byte{0x02}, module, nil); !strings.HasPrefix(lines[0], "Freeze frame reply not understood") {
		t.Fatalf("lines = %q", lines)
	}
}

func TestReadableModulesAreInCatalog(t *testing.T) {
	names := map[string]bool{}
	for _, m := range loadModules() {
		names[m.Name] = true
	}
	for _, name := range readableModules() {
		if !names[name] {
			t.Errorf("%q is not a catalog module", name)
		}
	}
	for _, c := range tundraCheck {
		for _, file := range c.Files {
			if _, ok := moduleByFile([]string{file}); !ok {
				t.Errorf("%s names unknown ECU file %s", c.Name, file)
			}
			if loadCodes()[file] == nil && file != "CentralGW_P5.ddb" && file != "PowIntegr_1_P5.ddb" {
				t.Errorf("no code names for %s", file)
			}
		}
	}
}

func TestReadSingleRouteModule(t *testing.T) {
	var cmds []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		json.NewDecoder(r.Body).Decode(&request)
		cmds = append(cmds, request["init"][:12]+" "+request["cmd"])
		io.WriteString(w, `{"ok":true,"raw":"NO DATA"}`)
	}))
	defer server.Close()
	bus, err := wican.Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	clear(foundRoutes)
	t.Cleanup(func() { clear(foundRoutes) })
	var smartKey catalogModule
	for _, m := range loadModules() {
		if m.Name == "Smart Key" {
			smartKey = m
		}
	}
	field := slices.IndexFunc(smartKey.Fields, func(f moduleField) bool { return f.DID != "" })
	read := readModule(bus, smartKey.Category, []int{field}, nil, nil)
	if read.Route != "0x750 / B5" || read.Total != 1 || len(cmds) != 1 || !strings.HasPrefix(cmds[0], "ATSH750;ATCE 22") {
		t.Fatalf("read = %+v, commands %q", read, cmds)
	}
}
