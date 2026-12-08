package diag

import (
	"errors"
	"fmt"
)

// Monitor is one OBD-II readiness monitor from mode 01 PID 01.
type Monitor struct {
	Name     string
	Complete bool
}

type Readiness struct {
	MIL      bool // malfunction indicator lamp commanded on
	Codes    int  // emissions-related codes the ECU counts
	Ignition string
	Monitors []Monitor // supported monitors only
}

// SAE J1979 PID 01 byte C (supported) / byte D (incomplete) bit names, lowest bit first.
var sparkMonitors = []string{"Catalyst", "Heated catalyst", "Evaporative system", "Secondary air system",
	"A/C refrigerant", "Oxygen sensor", "Oxygen sensor heater", "EGR or VVT system"}
var compressionMonitors = []string{"NMHC catalyst", "NOx/SCR aftertreatment", "", "Boost pressure",
	"", "Exhaust gas sensor", "Particulate filter", "EGR or VVT system"}

func (s Session) Readiness() (Readiness, error) {
	reply, err := s.Bus.Request(s.Address, 0x01, 0x01)
	if err != nil {
		return Readiness{}, err
	}
	data, err := payload(reply, []byte{0x41, 0x01}, 4)
	if err != nil {
		return Readiness{}, err
	}
	a, b, c, d := data[0], data[1], data[2], data[3]
	r := Readiness{MIL: a&0x80 != 0, Codes: int(a & 0x7F), Ignition: "Spark ignition"}
	// Byte B: bits 0–2 say which common monitors exist, bits 4–6 which of them are still incomplete.
	for bit, name := range []string{"Misfire", "Fuel system", "Comprehensive components"} {
		if b&(1<<bit) != 0 {
			r.Monitors = append(r.Monitors, Monitor{name, b&(1<<(bit+4)) == 0})
		}
	}
	names := sparkMonitors
	if b&0x08 != 0 {
		r.Ignition, names = "Compression ignition", compressionMonitors
	}
	for bit, name := range names {
		if name != "" && c&(1<<bit) != 0 {
			r.Monitors = append(r.Monitors, Monitor{name, d&(1<<bit) == 0})
		}
	}
	return r, nil
}

// Voltage reads the control module supply voltage (PID 0x42).
func (s Session) Voltage() (float64, error) {
	for _, signal := range Signals {
		if signal.PID == 0x42 {
			return s.ReadSignal(signal)
		}
	}
	return 0, errors.New("no voltage signal")
}

// ErrEngineRunning stops a code clear; the caller shows it as the reason.
var ErrEngineRunning = errors.New("the engine is running")

// EngineOff refuses with ErrEngineRunning while the powertrain ECU reports engine speed.
func (s Session) EngineOff() error {
	if rpm, err := s.ReadSignal(Signals[0]); err == nil && rpm > 0 {
		return fmt.Errorf("%w (%.0f rpm). Turn it off, leave the ignition on and try again", ErrEngineRunning, rpm)
	}
	return nil
}

// ClearCodes erases trouble codes in one module: OBD-II mode 04 for the session's powertrain ECU,
// UDS 0x14 for all DTC groups elsewhere. It refuses while the powertrain ECU reports engine speed.
func (s Session) ClearCodes(address uint32) error {
	if err := s.EngineOff(); err != nil {
		return err
	}
	request := []byte{0x14, 0xFF, 0xFF, 0xFF}
	if address == s.Address {
		request = []byte{0x04}
	}
	reply, err := s.Bus.Request(address, request...)
	if err != nil {
		return err
	}
	if len(reply) == 0 || reply[0] != request[0]+0x40 {
		return fmt.Errorf("unexpected ECU reply % X", reply)
	}
	return nil
}
