package wican

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"macstream/internal/diag"
)

func TestWiCANSession(t *testing.T) {
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/info":
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
		case r.Method == "POST" && (r.URL.Path == "/api/uds/request" || r.URL.Path == "/api/autopid/test"):
			reads.Add(1)
			var request map[string]string
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Errorf("decode request: %v", err)
				w.WriteHeader(400)
				return
			}
			if r.URL.Path == "/api/autopid/test" && request["type"] == "std" {
				switch request["cmd"] {
				case "0100":
					io.WriteString(w, `{"ok":true,"payload":"06 41 00 00 10 00 00"}`)
					return
				case "010C":
					io.WriteString(w, `{"ok":true,"payload":"04 41 0C 1A F8"}`)
					return
				}
			}
			if r.URL.Path == "/api/uds/request" && request["tx_id"] == "7B0" && request["rx_id"] == "7B8" && request["data"] == "19 02 FF" {
				io.WriteString(w, `{"ok":true,"positive":false,"response":"7F 19 11"}`)
				return
			}
			t.Errorf("unexpected request to %s: %v", r.URL.Path, request)
			w.WriteHeader(400)
		default:
			t.Errorf("unexpected endpoint: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()

	bus, err := Open(strings.TrimPrefix(server.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()
	if bus.Firmware != "6.0.0-beta.5" || reads.Load() != 0 {
		t.Fatal("connection should identify the adapter without a vehicle request")
	}
	session := diag.Session{Bus: bus, Address: 0x7E0}
	signals, err := session.SupportedSignals()
	if err != nil || len(signals) != 1 || signals[0].PID != 0x0C {
		t.Fatalf("signals = %v, %v", signals, err)
	}
	if rpm, err := session.ReadSignal(signals[0]); err != nil || rpm != 1726 {
		t.Fatalf("RPM = %v, %v", rpm, err)
	}
	if _, err := bus.Request(0x7B0, 0x19, 0x02, 0xFF); err == nil || !strings.Contains(err.Error(), "NRC 0x11") {
		t.Fatalf("negative response = %v", err)
	}
	if _, err := bus.Request(0x7E0, 0x04); err == nil || reads.Load() != 3 {
		t.Fatal("a clear-codes command must never reach the adapter")
	}
}

func TestMainBodySwitches(t *testing.T) {
	var status atomic.Uint32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil ||
			r.Method != "POST" || r.URL.Path != "/api/autopid/test" ||
			request["init"] != "ATSH750;ATCEA40;ATCER40;ATCRA758;" {
			t.Errorf("unexpected Main Body request: %v, %v", request, err)
			w.WriteHeader(400)
			return
		}
		did := request["cmd"]
		switch request["cmd"] {
		case "221019", "22101A", "22101B", "22101C", "2211E5", "221073",
			"221025", "221026", "221027", "221028", "22102C", "2211E4", "2211E9":
			did = did[2:]
		default:
			t.Errorf("unexpected Main Body request: %q", did)
			w.WriteHeader(400)
			return
		}
		value := status.Load()
		if value == 3 {
			did = "FFFF"
		}
		fmt.Fprintf(w, `{"ok":true,"payload":"40 04 62 %s %s %02X"}`, did[:2], did[2:], value)
	}))
	defer server.Close()
	bus, err := Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()
	check := func(name string, read func() (bool, error), setAt uint32) {
		t.Helper()
		for _, value := range []uint32{1, 0, 2, 3} {
			status.Store(value)
			got, err := read()
			if got != (value == setAt) || (err != nil) != (value >= 2) {
				t.Fatalf("%s value 0x%02X decoded as %t, err=%v", name, value, got, err)
			}
		}
	}
	for _, door := range []Door{FrontLeftDoor, FrontRightDoor, RearLeftDoor, RearRightDoor} {
		check(fmt.Sprintf("door 0x%04X", door), func() (bool, error) { return bus.DoorLocked(door) }, 0)
	}
	check("rear glass closed", bus.RearGlassClosed, 0)
	check("manual headlights selected", bus.ManualHeadlightsSelected, 1)
	checkRaw := func(name string, read func() (byte, error)) {
		t.Helper()
		for _, value := range []uint32{0, 1, 2, 3} {
			status.Store(value)
			got, err := read()
			if value < 2 && (err != nil || got != byte(value)) || value >= 2 && err == nil {
				t.Fatalf("%s value 0x%02X returned 0x%02X, err=%v", name, value, got, err)
			}
		}
	}
	for _, sensor := range []OpeningSensor{FrontRightAjar, FrontLeftAjar, RearRightAjar, RearLeftAjar, HoodAjar, TailgateAjar, TailgateLock} {
		checkRaw(fmt.Sprintf("opening 0x%04X", sensor), func() (byte, error) { return bus.OpeningValue(sensor) })
	}
	if _, err := bus.OpeningValue(0xFFFF); err == nil {
		t.Fatal("unknown opening sensor was accepted")
	}
}

func TestMainBodyEvidence(t *testing.T) {
	replies := map[string]string{
		"22101A": `{"ok":true,"payload":"40 04 62 10 1A 00 AA BB"}`,
		"22F181": `{"ok":true,"payload":"40 10 0A 62 F1 81 41 42"}`,
		"22F186": `{"ok":true,"payload":"40 04 62 F1 86 01"}`,
		"222820": `{"ok":false,"error":"negative response","raw":"40 03 7F 22 31"}`,
		"22221B": `{"ok":true,"payload":"40 05 62 22 1B 01 02 FF"}`,
		"22224A": `{"ok":true,"payload":"40 04 62 22 4A 00"}`,
		"22224C": `{"ok":false,"raw":"40 03 7F 22 31"}`,
		"22224D": `{"ok":true,"payload":"40 04 62 22 4D 01"}`,
		"222275": `{"ok":true,"payload":"40 04 62 22 75 00"}`,
		"222276": `{"ok":true,"payload":"40 04 62 22 76 03"}`,
		"222310": `{"ok":true,"payload":"40 10 07 62 23 10 01 02"}`,
		"2222B5": `{"ok":true,"payload":"40 04 62 22 B5 03"}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		err := json.NewDecoder(r.Body).Decode(&request)
		reply := replies[request["cmd"]]
		if err != nil || r.Method != "POST" || r.URL.Path != "/api/autopid/test" || reply == "" ||
			request["type"] != "specific" || request["init"] != "ATSH750;ATCEA40;ATCER40;ATCRA758;" {
			t.Errorf("unexpected evidence request: %v (%v)", request, err)
			w.WriteHeader(400)
			return
		}
		io.WriteString(w, reply)
	}))
	defer server.Close()
	bus, err := Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()

	got := bus.MainBodyEvidence()
	want := []MainBodyRecord{
		{ID: 0x101A, Data: []byte{0}},
		{ID: 0xF181, Err: ErrMainBodySegmented},
		{ID: 0xF186, Data: []byte{1}},
		{ID: 0x2820, Err: MainBodyNRC(0x31)},
		{ID: 0x221B, Data: []byte{1, 2}},
	}
	if len(got) != len(want) {
		t.Fatalf("record count = %d, want %d", len(got), len(want))
	}
	for i, expected := range want {
		record := got[i]
		if record.ID != expected.ID || !bytes.Equal(record.Data, expected.Data) || !errors.Is(record.Err, expected.Err) {
			t.Errorf("record %d = %+v, want %+v", i, record, expected)
		}
	}
	for id, expected := range map[uint16][]byte{
		0x221B: {1, 2},
		0x224A: {0},
		0x224D: {1},
		0x2275: {0},
		0x2276: {3},
		0x22B5: {3},
	} {
		data, err := bus.ReadCustomizeRecord(id)
		if err != nil || !bytes.Equal(data, expected) {
			t.Errorf("preference 0x%04X returned % X, %v", id, data, err)
		}
	}
	if _, err := bus.ReadCustomizeRecord(0x2310); !errors.Is(err, ErrMainBodySegmented) {
		t.Errorf("segmented preference: %v", err)
	}
	if _, err := bus.ReadCustomizeRecord(0x224C); !errors.Is(err, MainBodyNRC(0x31)) {
		t.Errorf("declined wireless window-close preference: %v", err)
	}
	if _, err := bus.ReadCustomizeRecord(0x2042); err == nil {
		t.Fatal("non-Main-Body preference accepted on the Main Body route")
	}
	for _, frame := range []string{"41 04 62 F1 81 01", "40 04 62 F1 86 01", "40 06 62 F1 81 01",
		"40 10 0A 62 F1 82 41 42", "40 03 7F 2F 31"} {
		var code MainBodyNRC
		if data, err := parseMainBodyReply(0x22, []byte{0xF1, 0x81}, frame); err == nil || errors.As(err, &code) ||
			errors.Is(err, ErrMainBodySegmented) || len(data) != 0 {
			t.Errorf("unrelated or malformed frame %q decoded as % X, %v", frame, data, err)
		}
	}
}

func TestSetMechanicalWindowClose(t *testing.T) {
	const off = `{"ok":true,"payload":"40 04 62 22 4A 00"}`
	const on = `{"ok":true,"payload":"40 04 62 22 4A 01"}`
	for _, test := range []struct {
		name, before, write, after string
		wantErr                    error
	}{
		{"enable", off, `{"ok":true,"payload":"40 03 6E 22 4A"}`, on, nil},
		{"already on", on, "", "", nil},
		{"unrecognized record", `{"ok":true,"payload":"40 05 62 22 4A 00 01"}`, "", "", errors.New("unexpected metal-key window-close record")},
		{"write declined", off, `{"ok":false,"raw":"40 03 7F 2E 33"}`, off, MainBodyNRC(0x33)},
	} {
		t.Run(test.name, func(t *testing.T) {
			type exchange struct{ cmd, reply string }
			steps := []exchange{{"22224A", test.before}}
			if test.write != "" {
				steps = append(steps, exchange{"1003", `{"ok":true,"payload":"40 06 50 03 00 32 01 F4"}`},
					exchange{"2E224A01", test.write}, exchange{"1001", `{"ok":true,"payload":"40 06 50 01 00 32 01 F4"}`},
					exchange{"22224A", test.after})
			}
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" && r.URL.Path == "/api/info" {
					io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
					return
				}
				index := int(requests.Add(1)) - 1
				var request map[string]string
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil || index >= len(steps) ||
					r.Method != "POST" || r.URL.Path != "/api/autopid/test" || request["cmd"] != steps[index].cmd ||
					request["type"] != "specific" || request["init"] != "ATSH750;ATCEA40;ATCER40;ATCRA758;" {
					t.Errorf("unexpected request %d: %v (%v)", index, request, err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				io.WriteString(w, steps[index].reply)
			}))
			defer server.Close()
			bus, err := Open(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			defer bus.Close()
			err = bus.SetMechanicalWindowClose(true)
			if !errors.Is(err, test.wantErr) && (err == nil || test.wantErr == nil || !strings.Contains(err.Error(), test.wantErr.Error())) {
				t.Errorf("setting result = %v, want %v", err, test.wantErr)
			}
			if count := int(requests.Load()); count != len(steps) {
				t.Errorf("requests = %d, want %d", count, len(steps))
			}
		})
	}
}
