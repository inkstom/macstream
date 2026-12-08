package diag

import (
	"reflect"
	"testing"
	"time"
)

func TestMonitorTestsAndCalibrations(t *testing.T) {
	session := Session{Bus: Demo{Start: time.Now()}, Address: 0x7E0}
	tests, err := session.MonitorTests()
	if err != nil {
		t.Fatal(err)
	}
	// The Techstream map's examples: −25, −100 and 100 at scaling 8C are −0.25 V, −1.00 V and 1.00 V;
	// at scaling 86 a value of 2 and an upper limit of 1 both convert to 0.000, so the inclusive check passes.
	want := []MonitorTest{
		{Monitor: "Catalyst Efficiency", Name: "O2 LEN B1 A", ID: "MID 21 · TID A7 · SID 8C",
			Value: "-0.25", Minimum: "-1.00", Maximum: "1.00", Unit: "V", Result: "Pass"},
		{Monitor: "Catalyst Efficiency", Name: "CAT B1 A A", ID: "MID 21 · TID A1 · SID 86",
			Value: "0.000", Minimum: "0.000", Maximum: "0.000", Result: "Pass"},
	}
	if !reflect.DeepEqual(tests, want) {
		t.Fatalf("tests = %+v", tests)
	}
	calibrations, err := session.CalibrationIDs()
	if err != nil || !reflect.DeepEqual(calibrations, []Calibration{{ID: "DEMOCAL000001", CVN: "1A2B3C4D"}}) {
		t.Fatalf("calibrations = %+v, %v", calibrations, err)
	}
}

func TestParseMonitorTestsUnknownAndFail(t *testing.T) {
	tests, err := ParseMonitorTests([]byte{0x46,
		0x21, 0xA7, 0x8C, 0x00, 0x65, 0xFF, 0x9C, 0x00, 0x64, // 1.01 V above a 1.00 V limit
		0xEE, 0x01, 0x01, 0x00, 0x05, 0x00, 0x00, 0x00, 0x0A}) // not in the catalog
	if err != nil {
		t.Fatal(err)
	}
	if tests[0].Value != "1.01" || tests[0].Result != "Fail" {
		t.Fatalf("over limit = %+v", tests[0])
	}
	if want := (MonitorTest{Monitor: "Monitor 0xEE", Name: "Test 0x01", ID: "MID EE · TID 01 · SID 01",
		Value: "0x0005", Minimum: "0x0000", Maximum: "0x000A"}); tests[1] != want {
		t.Fatalf("unknown = %+v", tests[1])
	}
	if _, err := ParseMonitorTests([]byte{0x46, 0x21, 0xA7}); err == nil {
		t.Fatal("short reply accepted")
	}
}
