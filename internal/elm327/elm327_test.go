package elm327

import (
	"errors"
	"strings"
	"testing"
	"time"

	"macstream/internal/diag"
)

type fakeAdapter struct {
	sent    []string
	replies map[string]string
}

func (f *fakeAdapter) Command(line string, _ time.Duration) (string, error) {
	f.sent = append(f.sent, line)
	if reply, ok := f.replies[line]; ok {
		return reply, nil
	}
	if strings.HasPrefix(line, "AT") {
		return "OK\r\r", nil
	}
	return "NO DATA\r\r", nil
}

func (f *fakeAdapter) Close() {}

func TestSessionOverELM327(t *testing.T) {
	adapter := &fakeAdapter{replies: map[string]string{
		"ATZ": "\r\rELM327 v1.4b\r\r",
		"ATI": "ELM327 v1.4b\r\r",
		// Multi-frame VIN, with another ECU's frame filtered out by header.
		"0902": "7E8 10 14 49 02 01 35 54 46\r7E8 21 44 59 35 46 31 31\r7E8 22 50 58 30 30 30 30\r7E9 03 7F 09 11\r7E8 23 30 31 00 00 00 00\r\r",
		"0100": "7E8 06 41 00 00 18 00 00\r\r",
		// Response pending, then the real reply.
		"010C":     "7E8 03 7F 01 78\r7E8 04 41 0C 1A F8\r\r",
		"03":       "7E8 04 43 01 04 20\r\r",
		"190202FF": "",
	}}
	bus, err := Open(adapter)
	if err != nil || bus.Version != "ELM327 v1.4b" {
		t.Fatalf("open = %v, %v", bus, err)
	}
	session := diag.Session{Bus: bus, Address: 0x7E0}
	if vin, err := session.VIN(); err != nil || vin != "5TFDY5F11PX000001" {
		t.Fatalf("VIN = %q, %v", vin, err)
	}
	signals, err := session.SupportedSignals()
	if err != nil || len(signals) != 2 || signals[0].PID != 0x0C || signals[1].PID != 0x0D {
		t.Fatalf("signals = %v, %v", signals, err)
	}
	if rpm, err := session.ReadSignal(signals[0]); err != nil || rpm != 1726 {
		t.Fatalf("rpm = %v, %v", rpm, err)
	}
	var modules []diag.Module
	session.Scan(func(m diag.Module) { modules = append(modules, m) })
	if len(modules) != 7 || len(modules[0].Codes) != 1 || modules[0].Codes[0].Code != "P0420" ||
		modules[1].Result != diag.ErrNoReply.Error() {
		t.Fatalf("scan = %+v", modules)
	}
	// Header and receive filter are set once per ECU, not per request.
	headers := 0
	for _, line := range adapter.sent {
		if line == "ATSH7E0" {
			headers++
		}
	}
	if headers != 1 {
		t.Fatalf("ATSH7E0 sent %d times: %v", headers, adapter.sent)
	}
}

func TestParseRejectsBadReplies(t *testing.T) {
	if _, err := parse("7E8 03 7F 22 31\r", 0x7E8, 0x22); err == nil || !strings.Contains(err.Error(), "NRC 0x31") {
		t.Fatalf("negative response: %v", err)
	}
	if _, err := parse("7E8 10 14 49 02 01 35 54 46\r", 0x7E8, 0x09); err == nil {
		t.Fatal("accepted a truncated multi-frame reply")
	}
	if _, err := parse("CAN ERROR\r", 0x7E8, 0x01); err == nil || !strings.Contains(err.Error(), "CAN ERROR") {
		t.Fatalf("adapter error: %v", err)
	}
	if _, err := parse("NO DATA\r", 0x7E8, 0x01); !errors.Is(err, diag.ErrNoReply) {
		t.Fatalf("no data: %v", err)
	}
	bus := &Bus{transport: &fakeAdapter{}}
	if _, err := bus.Request(0x7E0, 0x2E, 0x22, 0x4A, 0x01); err == nil {
		t.Fatal("sent a write service")
	}
}
