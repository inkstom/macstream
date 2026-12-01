package diag

import (
	"math"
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
	if _, err := parseUDSCodes([]byte{0x59, 0x02, 0xFF, 0xC1}); err == nil {
		t.Fatal("accepted a truncated UDS DTC reply")
	}
	if codes, err := parseOBDCodes([]byte{0x43, 0x04, 0x20, 0, 0}, 0x03, false, "Stored"); err != nil || len(codes) != 1 || codes[0].Code != "P0420" {
		t.Fatalf("K-line codes = %+v, %v", codes, err)
	}
}
