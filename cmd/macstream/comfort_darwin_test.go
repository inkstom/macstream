package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"macstream/internal/diag"
	"macstream/internal/wican"
)

func comfortBus(t *testing.T, reply func(string) string) *wican.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var req struct{ Type, Init, Cmd string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if req.Type == "std" {
			fmt.Fprintf(w, `{"ok":true,"payload":%q}`, reply(req.Cmd))
			return
		}
		if req.Type != "specific" || !strings.HasPrefix(req.Init, "ATSH750;ATCEA40;ATCER40;ATCRA758;") {
			t.Errorf("unexpected route: %+v", req)
		}
		fmt.Fprintf(w, `{"ok":true,"raw":%q}`, reply(req.Cmd))
	}))
	t.Cleanup(server.Close)
	bus, err := wican.Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bus.Close)
	return bus
}

func TestLightingWriteRejectsBadData(t *testing.T) {
	for _, tc := range []struct {
		name, speed, rpm, current, back, write, reset string
		writes                                        int
	}{
		{name: "moving", speed: "03 41 0D 01"},
		{name: "speed missing", speed: "NO DATA"},
		{name: "running", rpm: "04 41 0C 00 01"},
		{name: "rpm missing", rpm: "NO DATA"},
		{name: "rpm malformed", rpm: "03 41 0C 00"},
		{name: "rpm oversized", rpm: "05 41 0C 00 00 00"},
		{name: "changed since confirmation", current: "758 40 04 62 22 1B 01"},
		{name: "unsupported", current: "758 40 03 7F 22 31"},
		{name: "wrong target", current: "758 41 04 62 22 1B 00"},
		{name: "wrong id", current: "758 40 04 62 22 75 00"},
		{name: "short", current: "758 40 03 62 22 1B"},
		{name: "long", current: "758 40 05 62 22 1B 00 00"},
		{name: "unknown", current: "758 40 04 62 22 1B FF"},
		{name: "readback mismatch", back: "758 40 04 62 22 1B 00", writes: 1},
		{name: "readback long", back: "758 40 05 62 22 1B 01 00", writes: 1},
		{name: "readback lost", back: "NO DATA", writes: 1},
		{name: "lost write reply", write: "NO DATA", back: "758 40 04 62 22 1B 01", writes: 1},
		{name: "write declined", write: "758 40 03 7F 2E 31", writes: 1},
		{name: "write echo wrong ID", write: "758 40 03 6E 22 75", back: "758 40 04 62 22 1B 01", writes: 1},
		{name: "write echo wrong target", write: "758 41 03 6E 22 1B", back: "758 40 04 62 22 1B 01", writes: 1},
		{name: "reset echo wrong session", reset: "758 40 06 50 03 00 32 01 F4", back: "758 40 04 62 22 1B 01", writes: 1},
		{name: "default session unconfirmed", reset: "NO DATA", back: "758 40 04 62 22 1B 01", writes: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writes, sessions := 0, 0
			bus := comfortBus(t, func(cmd string) string {
				switch cmd {
				case "010D":
					if tc.speed != "" {
						return tc.speed
					}
					return "03 41 0D 00"
				case "010C":
					if tc.rpm != "" {
						return tc.rpm
					}
					return "04 41 0C 00 00"
				case "22221B":
					if writes > 0 && tc.back != "" {
						return tc.back
					}
					if tc.current != "" {
						return tc.current
					}
					return "758 40 04 62 22 1B 00"
				case "1003":
					sessions++
					return "758 40 06 50 03 00 32 01 F4"
				case "2E221B01":
					writes++
					if tc.write != "" {
						return tc.write
					}
					return "758 40 03 6E 22 1B"
				case "1001":
					if tc.reset != "" {
						return tc.reset
					}
					return "758 40 06 50 01 00 32 01 F4"
				default:
					t.Errorf("unexpected command %q", cmd)
					return "NO DATA"
				}
			})
			_, _, err := writeSetting(diag.Session{Bus: bus, Address: 0x7E0}, bus, 449, 412, 1, "Disable")
			if err == nil || writes != tc.writes || sessions != tc.writes {
				t.Fatalf("writes=%d sessions=%d err=%v", writes, sessions, err)
			}
		})
	}
}

func TestLightingRequiresExtendedSessionEcho(t *testing.T) {
	bus := comfortBus(t, func(cmd string) string {
		switch cmd {
		case "010D":
			return "03 41 0D 00"
		case "010C":
			return "04 41 0C 00 00"
		case "22221B":
			return "758 40 04 62 22 1B 00"
		case "1003":
			return "758 40 06 50 01 00 32 01 F4"
		default:
			t.Errorf("unexpected command after session mismatch: %s", cmd)
			return "NO DATA"
		}
	})
	if _, _, err := writeSetting(diag.Session{Bus: bus, Address: 0x7E0}, bus, 449, 412, 1, "Disable"); err == nil {
		t.Fatal("wrong session accepted")
	}
}

func TestLightingReadIsStrict(t *testing.T) {
	replies := map[string]string{
		"22221B": "758 40 05 62 22 1B 01 00",
		"222275": "758 40 04 62 22 75 02",
		"222276": "758 40 04 62 22 76 04",
	}
	bus := comfortBus(t, func(cmd string) string { return replies[cmd] })
	read := readModule(bus, 449, []int{412, 457, 458}, nil, nil)
	if len(read.Rows) != 3 {
		t.Fatal(read)
	}
	for _, r := range read.Rows {
		if r.Status == "READ OK" || r.Value != "" {
			t.Errorf("accepted %+v", r)
		}
	}
}

func TestLightingBaselineAndRestore(t *testing.T) {
	var commands []string
	var delay byte = 3
	bus := comfortBus(t, func(cmd string) string {
		commands = append(commands, cmd)
		switch cmd {
		case "010D":
			return "03 41 0D 00"
		case "010C":
			return "04 41 0C 00 00"
		case "22221B":
			return "758 40 04 62 22 1B 00"
		case "222275":
			return "758 40 04 62 22 75 01"
		case "222276":
			return fmt.Sprintf("758 40 04 62 22 76 %02X", delay)
		case "222310":
			return "758 40 06 62 23 10 00 00 00"
		case "1003":
			return "758 40 06 50 03 00 32 01 F4"
		case "1001":
			return "758 40 06 50 01 00 32 01 F4"
		case "2E227600", "2E227603":
			delay = cmd[7] - '0'
			return "758 40 03 6E 22 76"
		default:
			t.Errorf("unexpected command %q", cmd)
			return "NO DATA"
		}
	})
	session := diag.Session{Bus: bus, Address: 0x7E0}
	state := viewState{Profile: "tundra", Connected: true, WiCAN: true}
	read := func(fields ...int) {
		result := readModule(bus, 449, fields, nil, nil)
		state.ModuleRead = &result
		state.rememberLighting()
	}
	read(412, 457, 458, 526)
	if b := state.LightingBaseline; len(b) != 3 || b[412] != "Disable" || b[457] != "Enable" || b[458] != "120sec" {
		t.Fatalf("baselines: %v", b)
	}
	apply := func(a action) {
		t.Helper()
		index, code, ok := state.confirmedSetting(a)
		if !ok {
			t.Fatalf("rejected %+v", a)
		}
		if _, _, err := writeSetting(session, bus, state.ModuleRead.Category, index, code, a.port); err != nil {
			t.Fatal(err)
		}
	}
	apply(action{"customize-write", "449", "458", "120sec", "0"})
	read(458)
	if state.LightingBaseline[458] != "120sec" || state.ModuleRead.Rows[0].Value != "30sec" {
		t.Fatal(state.ModuleRead, state.LightingBaseline)
	}
	restore := action{"customize-restore", "449", "458", "30sec", "120sec"}
	for _, invalid := range []action{
		{"customize-restore", "449", "458", "30sec", "60sec"},
		{"customize-restore", "449", "458", "120sec", "120sec"},
		{"customize-restore", "449", "526", "Normal", "Long"},
		{"customize-restore", "450", "458", "30sec", "120sec"},
		{"customize-write", "449", "458", "", "3"},
		{"customize-write", "449", "458", "30sec", "256"},
	} {
		if _, _, ok := state.confirmedSetting(invalid); ok {
			t.Errorf("accepted %+v", invalid)
		}
	}
	apply(restore)
	read(458)
	if got := state.ModuleRead.Rows[0].Value; got != "120sec" {
		t.Fatal(got)
	}
	if got := strings.Join(commands, " "); got != "22221B 222275 222276 222310 010D 010C 222276 1003 2E227600 1001 222276 222276 010D 010C 222276 1003 2E227603 1001 222276 222276" {
		t.Fatal(got)
	}
	state.LightingBaseline = nil
	if _, _, ok := state.confirmedSetting(action{"customize-restore", "449", "458", "120sec", "30sec"}); ok {
		t.Fatal("restore without baseline")
	}
}

func TestLightingGuards(t *testing.T) {
	read := moduleRead{Category: 449, Rows: []moduleReading{{Field: 412, Value: "Disable", Status: "READ OK"}, {Field: 526, Value: "Normal", Status: "READ OK"}}}
	s := viewState{Profile: "tundra", Connected: true, WiCAN: true, ModuleRead: &read}
	change := action{"customize-write", "449", "412", "Disable", "1"}
	if _, _, ok := s.confirmedSetting(change); ok {
		t.Error("no original value")
	}
	s.LightingBaseline = map[int]string{526: "Short"}
	if _, _, ok := s.confirmedSetting(action{"customize-restore", "449", "526", "Normal", "Short"}); ok {
		t.Error("restore outside lighting list")
	}
	s.rememberLighting()
	if _, _, ok := s.confirmedSetting(change); !ok {
		t.Fatal("missing change after live read")
	}
	for _, alter := range []func(*viewState){
		func(v *viewState) { v.Profile = "other" },
		func(v *viewState) { v.Demo = true }, func(v *viewState) { v.Connected = false }, func(v *viewState) { v.WiCAN = false }, func(v *viewState) { v.Busy = true },
		func(v *viewState) { v.ActiveTest = &activeTestRun{Running: true} }, func(v *viewState) { v.ModuleRead = nil },
	} {
		invalid := s
		alter(&invalid)
		if _, _, ok := invalid.confirmedSetting(change); ok {
			t.Error("change despite invalid session")
		}
	}
	read.Rows[0].Status = "UNCONFIRMED"
	if _, _, ok := s.confirmedSetting(change); ok {
		t.Error("retry after uncertainty without a fresh read")
	}
}

func TestDemoBodySwitches(t *testing.T) {
	rows := bodySwitches(nil, loadSignalMap())
	if len(rows) != 7 {
		t.Fatal(rows)
	}
	for _, row := range rows {
		if row.Reading != "ON" && row.Reading != "OFF" {
			t.Error(row)
		}
	}
}

func TestBodySwitchProbes(t *testing.T) {
	var commands []string
	bus := comfortBus(t, func(cmd string) string {
		commands = append(commands, cmd)
		switch cmd {
		case "22104E":
			return "758 40 04 62 10 4E 01"
		case "22104F":
			return "758 40 04 62 10 4F 00"
		case "221050":
			return "758 40 04 62 10 50 02"
		case "221051":
			return "758 40 05 62 10 51 01 00"
		case "22105B":
			return "758 40 03 7F 22 31"
		case "2211E6":
			return "758 40 04 62 11 E8 01"
		case "2211E8":
			return "NO DATA"
		}
		return "758 40 04 62 " + cmd[2:4] + " " + cmd[4:] + " 00"
	})
	rows := readMainBody(bus)
	if got := strings.Join(commands, " "); got != "22101A 221019 22101C 22101B 2211E5 221073 22104E 22104F 221050 221051 22105B 2211E6 2211E8" {
		t.Fatalf("Main Body reads = %s", got)
	}
	if len(rows) != 13 || rows[0].Reading != "Locked" || rows[6].Reading != "ON" || rows[7].Reading != "OFF" {
		t.Fatalf("snapshot = %+v", rows)
	}
	for _, row := range rows[8:] {
		if row.Reading != "Unavailable" {
			t.Errorf("invalid switch: %+v", row)
		}
	}
}
