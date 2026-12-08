package diag

import (
	"errors"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestDemoDiagnosticWorkflow(t *testing.T) {
	session := Session{Bus: Demo{Start: time.Now()}, Address: 0x7E0}
	if vin, err := session.VIN(); err != nil || vin != "JTDDEM00000000001" {
		t.Fatalf("VIN = %q, %v", vin, err)
	}
	signals, err := session.SupportedSignals()
	if err != nil || len(signals) != len(Signals) {
		t.Fatalf("signals = %v, %v", signals, err)
	}
	if value, err := session.ReadSignal(signals[2]); err != nil || value != 88 {
		t.Fatalf("coolant temperature = %v, %v", value, err)
	}
	if value, err := session.ReadSignal(signals[6]); err != nil || value != 60 {
		t.Fatalf("fuel level = %v, %v", value, err)
	}
	if value, err := session.ReadSignal(signals[7]); err != nil || math.Abs(value-13.7) > 1e-9 {
		t.Fatalf("control module voltage = %v, %v", value, err)
	}
	var modules []Module
	session.Scan(func(module Module) { modules = append(modules, module) })
	if len(modules) != 7 || len(modules[0].Codes) != 1 || modules[0].Codes[0].Code != "P0420" ||
		len(modules[3].Codes) != 1 || modules[3].Codes[0].Code != "C12087" || modules[5].Result != ErrNoReply.Error() {
		t.Fatalf("scan = %+v", modules)
	}
}

func TestIncompleteResponsesAreNotReportedAsNoCodes(t *testing.T) {
	if _, err := parseOBDCodes([]byte{0x43, 0x02, 0x04, 0x20}, 0x03, true, "Stored"); err == nil {
		t.Fatal("accepted a truncated CAN DTC reply")
	}
	if _, err := ParseUDSCodes([]byte{0x59, 0x02, 0xFF, 0xC1}); err == nil {
		t.Fatal("accepted a truncated UDS DTC reply")
	}
	if codes, err := parseOBDCodes([]byte{0x43, 0x04, 0x20, 0, 0}, 0x03, false, "Stored"); err != nil || len(codes) != 1 || codes[0].Code != "P0420" {
		t.Fatalf("K-line codes = %+v, %v", codes, err)
	}
}

func TestCodeDetails(t *testing.T) {
	for code, want := range map[string]string{
		"P0420": "Powertrain · SAE generic · auxiliary emission controls",
		"P0301": "Powertrain · SAE generic · ignition system or misfire",
		"P1604": "Powertrain · manufacturer specific",
		"B1234": "Body · manufacturer specific",
		"U0100": "Network · SAE generic",
		"P042":  "",
	} {
		if got := describe(code); got != want {
			t.Errorf("describe(%q) = %q, want %q", code, got, want)
		}
	}
	codes, err := ParseUDSCodes([]byte{0x59, 0x02, 0xFF, 0xC1, 0x20, 0x87, 0x09})
	if err != nil || len(codes) != 1 {
		t.Fatalf("UDS codes = %+v, %v", codes, err)
	}
	want := Code{Code: "C12087", Status: "UDS status 0x09 · test failed, confirmed",
		Detail: "U0120-87 · Network · SAE generic · failure type 0x87, bus signal or message failure"}
	if !reflect.DeepEqual(codes[0], want) {
		t.Fatalf("UDS code = %+v, want %+v", codes[0], want)
	}
	if statusFlags(0) != "" || statusFlags(0x80) != " · warning lamp requested" {
		t.Fatal("status flags")
	}
}

func TestReadinessAndClearCodes(t *testing.T) {
	demo := NewDemo()
	session := Session{Bus: demo, Address: 0x7E0}
	r, err := session.Readiness()
	if err != nil || !r.MIL || r.Codes != 1 || r.Ignition != "Spark ignition" || len(r.Monitors) != 7 {
		t.Fatalf("readiness = %+v, %v", r, err)
	}
	if err := session.ClearCodes(0x7E0); !errors.Is(err, ErrEngineRunning) {
		t.Fatalf("cleared with the engine running: %v", err)
	}
	demo.EngineOff = true
	session.Bus = demo
	for _, address := range []uint32{0x7E0, 0x7B0} {
		if err := session.ClearCodes(address); err != nil {
			t.Fatalf("clear 0x%X: %v", address, err)
		}
	}
	var codes int
	session.Scan(func(m Module) { codes += len(m.Codes) })
	if codes != 0 {
		t.Fatalf("%d codes after clearing", codes)
	}
	r, _ = session.Readiness()
	incomplete := 0
	for _, m := range r.Monitors {
		if !m.Complete {
			incomplete++
		}
	}
	if r.MIL || r.Codes != 0 || incomplete != 3 {
		t.Fatalf("readiness after clear = %+v", r)
	}
	if err := session.ClearCodes(0x7D2); err == nil {
		t.Fatal("cleared a module that doesn't answer")
	}
}

// Techstream 18.00.008's generic OBD catalog (CAN_CARB.ddb and PowerTrain_CARB.ddb, identical in every region) scales
// these PIDs as raw*m/d+o truncated toward zero, then shows dec decimal places. MacStream keeps full precision, so
// over every raw value it must agree with Techstream to within Techstream's last displayed digit.
func TestSignalsMatchTechstream(t *testing.T) {
	techstream := map[byte]struct{ m, d, o, dec int }{
		0x04: {200, 51, 0, 1}, 0x05: {1, 1, -40, 0}, 0x0C: {5, 2, 0, 1}, 0x0D: {1, 1, 0, 0},
		0x11: {200, 51, 0, 1}, 0x2F: {200, 51, 0, 1}, 0x42: {1, 100, 0, 1},
	}
	for _, s := range Signals {
		ts, ok := techstream[s.PID]
		if !ok {
			continue
		}
		delete(techstream, s.PID)
		step := math.Pow10(-ts.dec)
		for raw := 0; raw < 1<<(8*s.Width); raw++ {
			shown := float64(raw*ts.m/ts.d+ts.o) * step
			if got := float64(raw)*s.Scale + s.Offset; got < shown-1e-9 || got >= shown+step+1e-9 {
				t.Fatalf("%s raw %d = %v, Techstream shows %.*f", s.Name, raw, got, ts.dec, shown)
			}
		}
	}
	if len(techstream) != 0 {
		t.Errorf("PIDs in Techstream's crosswalk that MacStream does not read: %v", techstream)
	}
}
