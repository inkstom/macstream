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
	// The engine reads 1726 rpm, so the clear stops after that read and 04 never reaches the adapter.
	if err := session.ClearCodes(0x7E0); !errors.Is(err, diag.ErrEngineRunning) || reads.Load() != 4 {
		t.Fatalf("clear with the engine running = %v after %d reads", err, reads.Load())
	}
	if _, err := bus.Request(0x7E0, 0x2E, 0x22, 0x4A, 0x01); err == nil || reads.Load() != 4 {
		t.Fatal("a write outside the allowed services must never reach the adapter")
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
		"22F181": `{"ok":true,"payload":"40 10 14 62 F1 81 01 38","raw":"758 40 10 14 62 F1 81 01 38\r758 40 21 39 32 32 46 30 43\r758 40 22 30 31 31 30 30 00\r758 40 23 00 00 00 00 00 00"}`,
		"22F186": `{"ok":true,"payload":"40 04 62 F1 86 01"}`,
		"222820": `{"ok":true,"raw":"NO DATA","error":"no payload in response"}`,
		"22221B": `{"ok":true,"payload":"40 05 62 22 1B 01 02 FF"}`,
		"2211E5": `{"ok":true,"payload":"40 04 62 11 E5 00"}`,
		"221073": `{"ok":true,"payload":"40 04 62 10 73 01"}`,
		"22224A": `{"ok":true,"payload":"40 04 62 22 4A 00"}`,
		"22224C": `{"ok":false,"raw":"758 40 03 7F 22 31"}`,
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
		cmd := request["cmd"]
		reply := replies[cmd]
		expectedInit := mainBodyInit + map[string]string{
			"22F181": "ATFCSH750;ATFCSD40300000;ATFCSM1;",
			"22F186": "ATFCSM0;ATAT0;ATSTFA;",
			"222820": "ATFCSM0;ATAT0;ATSTFA;",
		}[cmd]
		if cmd == "22221B" && request["init"] == mainBodyInit+"ATFCSM0;ATAT1;ATST32;" {
			expectedInit = request["init"]
		}
		if err != nil || r.Method != "POST" || r.URL.Path != "/api/autopid/test" || reply == "" ||
			request["type"] != "specific" || request["init"] != expectedInit {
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
	var logged []string
	bus.Log = func(command, raw string, err error) { logged = append(logged, command) }

	got := bus.MainBodyEvidence()
	if len(logged) < len(got) || !strings.Contains(logged[0], `"cmd":"22101A"`) {
		t.Fatalf("logged commands = %q", logged)
	}
	want := []MainBodyRecord{
		{ID: 0x101A, Data: []byte{0}},
		{ID: 0xF181, Data: []byte("\x018922F0C01100\x00\x00\x00\x00")},
		{ID: 0xF186, Data: []byte{1}},
		{ID: 0x2820, Err: diag.ErrNoReply},
		{ID: 0x221B, Data: []byte{1, 2}},
		{ID: 0x11E5, Data: []byte{0}},
		{ID: 0x1073, Data: []byte{1}},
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
	for _, frame := range []string{
		"41 04 62 F1 81 01", "40 04 62 F1 86 01", "40 06 62 F1 81 01",
		"40 10 0A 62 F1 82 41 42", "40 03 7F 2F 31",
		"40 10 0A 62 F1 81 41 42 40 22 43 44 45 46 47 00",
		"40 10 0A 62 F1 81 41 42 41 21 43 44 45 46 47 00",
	} {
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

func TestISOTPPayload(t *testing.T) {
	for _, test := range []struct {
		name, raw, rx string
		extended      bool
		want          string
		err           error
	}{
		{"main body single", "758 40 04 62 10 1A 01", "758", true, "62101A01", nil},
		{"engine single", "708 05 62 1F 0C 0B CD", "708", false, "621F0C0BCD", nil},
		{"pending then reply", "708 03 7F 22 78\r708 04 62 1F 0D 00", "708", false, "621F0D00", nil},
		{"multi frame", "758 40 10 0F 62 10 ED 01\n758 40 21 01 00 01 00 00\n758 40 22 00 00 00 00 00\n758 40 23 00 00", "758", true,
			"6210ED010100010000000000000000", nil},
		{"lost frame", "758 40 10 0F 62 10 ED 01\n758 40 21 01 00 01 00 00", "758", true, "", ErrMainBodySegmented},
		{"no data", "NO DATA", "708", false, "", diag.ErrNoReply},
		{"other module ignored", "7E8 03 41 0D 00", "708", false, "", diag.ErrNoReply},
	} {
		got, err := isoTPPayload(test.raw, test.rx, Route{Gateway: test.extended, Target: 0x40})
		if test.err != nil {
			if !errors.Is(err, test.err) {
				t.Errorf("%s: got error %v, want %v", test.name, err, test.err)
			}
			continue
		}
		if err != nil || fmt.Sprintf("%X", got) != test.want {
			t.Errorf("%s: got %X, %v; want %s", test.name, got, err, test.want)
		}
	}
}

func TestReadDataID(t *testing.T) {
	var inits []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		json.NewDecoder(r.Body).Decode(&request)
		inits = append(inits, request["init"])
		switch request["cmd"] {
		case "221026":
			io.WriteString(w, `{"ok":true,"raw":"758 40 04 62 10 26 01"}`)
		case "221F0C":
			io.WriteString(w, `{"ok":true,"raw":"708 05 62 1F 0C 0B CD"}`)
		default:
			io.WriteString(w, `{"ok":true,"raw":"708 03 7F 22 31"}`)
		}
	}))
	defer server.Close()
	client, err := Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := client.ReadDataID(MainBodyECU, 0x1026); err != nil || !bytes.Equal(data, []byte{1}) {
		t.Fatalf("main body read: %X, %v", data, err)
	}
	if data, err := client.ReadDataID(EngineECU, 0x1F0C); err != nil || !bytes.Equal(data, []byte{0x0B, 0xCD}) {
		t.Fatalf("engine read: %X, %v", data, err)
	}
	var code MainBodyNRC
	if _, err := client.ReadDataID(EngineECU, 0x1234); !errors.As(err, &code) || code != 0x31 {
		t.Fatalf("unsupported read: %v", err)
	}
	if _, err := client.ReadDataID("Seat", 0x1000); err == nil {
		t.Fatal("unknown module accepted")
	}
	client.ReadRouteDataID(Route{Gateway: true, Target: 0xA7}, 0x2021)
	client.ReadRouteDataID(Route{Request: 0x7B3}, 0x2021)
	client.ReadDataID(AirConditionerECU, 0x1001)
	want := []string{
		"ATSH750;ATCEA40;ATCER40;ATCRA758;ATFCSH750;ATFCSD40300000;ATFCSM1;",
		"ATCEA;ATCER;ATFCSM0;ATCRA708;ATSH700;",
		"ATCEA;ATCER;ATFCSM0;ATCRA708;ATSH700;",
		"ATSH750;ATCEAA7;ATCERA7;ATCRA758;ATFCSH750;ATFCSDA7300000;ATFCSM1;",
		"ATCEA;ATCER;ATFCSM0;ATCRA7BB;ATSH7B3;",
		"ATCEA;ATCER;ATFCSM0;ATCRA7CC;ATSH7C4;",
	}
	if strings.Join(inits, "\n") != strings.Join(want, "\n") {
		t.Fatalf("init sequences %q, want %q", inits, want)
	}
}

// An Active Test is extended session, 0x2F short-term adjustment, tester present, return control, default session.
// A refused control command still hands control back and leaves the extended session.
func TestActiveTest(t *testing.T) {
	var cmds []string
	refuse := false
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
		if refuse && request["cmd"] == "2F28200301" {
			replies["2F28200301"] = "758 40 03 7F 2F 33"
		}
		io.WriteString(w, `{"ok":true,"raw":"`+replies[request["cmd"]]+`"}`)
	}))
	defer server.Close()
	client, err := Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	body := Route{Gateway: true, Target: 0x40}
	if err := client.StartActiveTest(body, 0x2820, []byte{1}); err != nil {
		t.Fatal(err)
	}
	if err := client.TesterPresent(body); err != nil {
		t.Fatal(err)
	}
	if err := client.StopActiveTest(body, 0x2820); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cmds, " "); got != "1003 2F28200301 3E00 2F282000 1001" {
		t.Fatalf("commands %s", got)
	}
	cmds, refuse = nil, true
	var code MainBodyNRC
	if err := client.StartActiveTest(body, 0x2820, []byte{1}); !errors.As(err, &code) || code != 0x33 {
		t.Fatalf("refused test: %v", err)
	}
	if got := strings.Join(cmds, " "); got != "1003 2F28200301 2F282000 1001" {
		t.Fatalf("refused test commands %s", got)
	}
}
