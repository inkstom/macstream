package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"macstream/internal/diag"
	"macstream/internal/wican"
)

func TestActiveTestList(t *testing.T) {
	tests := loadActiveTests()
	labels := map[string]activeTest{}
	for _, test := range tests {
		labels[test.Module+"|"+test.Label] = test
	}
	if lamp := labels["Main Body|Illuminated Entry System"]; lamp.DID != "0x2820" || lamp.on != 1 {
		t.Errorf("illuminated entry = %+v", lamp)
	}
	if heater := labels["Air Conditioner|Front Left Seat Heater"]; heater.DID != "0x2812" || heater.on != 1 {
		t.Errorf("seat heater = %+v", heater)
	}
	for _, risky := range []string{"Main Body|Vehicle Horn", "Main Body|Door Unlock", "Main Body|D Door Power Window UP",
		"Main Body|Front Wiper Lo Operation", "Air Conditioner|Electrical Fan", "Air Conditioner|High Voltage Electric Heater"} {
		if _, ok := labels[risky]; ok {
			t.Errorf("%s is offered", risky)
		}
	}
	if blower := labels["Air Conditioner|Blower Level"]; blower.DID != "0x2801" || blower.Levels != 31 {
		t.Errorf("blower = %+v", blower)
	}
	if len(tests) != 74 { // 50 Main Body lamps and indicators, 23 A/C heaters and seat blowers, the front blower
		t.Errorf("%d tests, want 74", len(tests))
	}
}

// speedBus answers the OBD vehicle speed request the parked check makes.
type speedBus struct{ kmh byte }

func (b speedBus) Request(address uint32, payload ...byte) ([]byte, error) {
	return []byte{0x41, 0x0D, b.kmh}, nil
}
func (speedBus) Close() {}

func TestStartActiveTest(t *testing.T) {
	var cmds []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		json.NewDecoder(r.Body).Decode(&request)
		cmds = append(cmds, request["cmd"])
		replies := map[string]string{
			"1003": "758 40 06 50 03 00 32 01 F4", "1001": "758 40 06 50 01 00 32 01 F4", "3E00": "758 40 02 7E 00",
			"2F28200301": "758 40 05 6F 28 20 03 01", "2F282000": "758 40 05 6F 28 20 00 00",
		}
		if request["cmd"] == "222820" { // the status field follows the output
			replies["222820"] = "758 40 04 62 28 20 00"
			if strings.Count(strings.Join(cmds, " "), "2F28200301") > strings.Count(strings.Join(cmds, " "), "2F282000") {
				replies["222820"] = "758 40 04 62 28 20 01"
			}
		}
		io.WriteString(w, `{"ok":true,"raw":"`+replies[request["cmd"]]+`"}`)
	}))
	defer server.Close()
	bus, err := wican.Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	index := -1
	for i, test := range loadActiveTests() {
		if test.Label == "Illuminated Entry System" {
			index = i
		}
	}
	if run := startActiveTest(diag.Session{Bus: speedBus{12}, Address: 0x7E0}, bus, index, 0); run.Running || !strings.Contains(run.Error, "12 km/h") || len(cmds) != 0 {
		t.Fatalf("moving truck: %+v, sent %v", run, cmds)
	}
	run := startActiveTest(diag.Session{Bus: speedBus{0}, Address: 0x7E0}, bus, index, 0)
	if !run.Running || run.Readback != "ON" || run.Error != "" || run.Ends == "" {
		t.Fatalf("start = %+v", run)
	}
	if err := keepActiveTest(bus, run); err != nil {
		t.Fatal(err)
	}
	run = stopActiveTest(bus, run, "Stopped")
	if run.Running || run.Readback != "OFF" || run.Error != "" || run.Status != "Stopped" {
		t.Fatalf("stop = %+v", run)
	}
	if got := strings.Join(cmds, " "); got != "1003 2F28200301 222820 3E00 2F282000 1001 222820" {
		t.Fatalf("commands %s", got)
	}
}

func TestStartBlowerLevel(t *testing.T) {
	var cmds []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		json.NewDecoder(r.Body).Decode(&request)
		cmds = append(cmds, request["cmd"])
		replies := map[string]string{
			"1003": "7CC 06 50 03 00 32 01 F4", "2F2801030C": "7CC 05 6F 28 01 03 0C", "222801": "7CC 04 62 28 01 0C",
		}
		io.WriteString(w, `{"ok":true,"raw":"`+replies[request["cmd"]]+`"}`)
	}))
	defer server.Close()
	bus, err := wican.Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	index := -1
	for i, test := range loadActiveTests() {
		if test.Label == "Blower Level" {
			index = i
		}
	}
	parked := diag.Session{Bus: speedBus{0}, Address: 0x7E0}
	if run := startActiveTest(parked, bus, index, 32); run.Running || !strings.Contains(run.Error, "0 to 31") || len(cmds) != 0 {
		t.Fatalf("level 32: %+v, sent %v", run, cmds)
	}
	run := startActiveTest(parked, bus, index, 12)
	if !run.Running || run.Status != "Level 12" || run.Readback != "12" || run.Error != "" {
		t.Fatalf("level 12 = %+v", run)
	}
	if got := strings.Join(cmds, " "); got != "1003 2F2801030C 222801" {
		t.Fatalf("commands %s", got)
	}
}
