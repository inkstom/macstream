package diag

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

var ErrNoReply = errors.New("no ECU response")

type Bus interface {
	Request(address uint32, payload ...byte) ([]byte, error)
	Close()
}

type Code struct {
	Code, Status string
	Detail       string   // structural meaning from the code format; MacStream adds Toyota's name for 2023 Tundra modules
	FreezeFrame  []string `json:",omitempty"` // readings the module stored with the code, one "Label: value" per line
}

type Module struct {
	Name, Address, Result string
	Codes                 []Code
}

type Signal struct {
	Name, Unit string
	PID        byte
	Width      int
	Scale      float64
	Offset     float64
}

var Signals = []Signal{
	{"Engine speed", "rpm", 0x0C, 2, 0.25, 0},
	{"Vehicle speed", "km/h", 0x0D, 1, 1, 0},
	{"Coolant temperature", "°C", 0x05, 1, 1, -40},
	{"Intake air temperature", "°C", 0x0F, 1, 1, -40},
	{"Calculated engine load", "%", 0x04, 1, 100.0 / 255, 0},
	{"Throttle position", "%", 0x11, 1, 100.0 / 255, 0},
	{"Fuel level", "%", 0x2F, 1, 100.0 / 255, 0},
	{"Control module voltage", "V", 0x42, 2, 0.001, 0},
}

type Session struct {
	Bus     Bus
	KLine   bool
	Address uint32
}

func payload(reply, prefix []byte, width int) ([]byte, error) {
	if len(reply) < len(prefix)+width || !bytes.HasPrefix(reply, prefix) {
		return nil, fmt.Errorf("unexpected ECU reply % X", reply)
	}
	return reply[len(prefix):], nil
}

func (s Session) VIN() (string, error) {
	reply, err := s.Bus.Request(s.Address, 0x09, 0x02)
	if err != nil {
		return "", err
	}
	data, err := payload(reply, []byte{0x49, 0x02, 0x01}, 17)
	if err != nil {
		return "", err
	}
	for _, b := range data[:17] {
		if !strings.ContainsRune("0123456789ABCDEFGHJKLMNPRSTUVWXYZ", rune(b)) {
			return "", errors.New("ECU returned an invalid VIN")
		}
	}
	return string(data[:17]), nil
}

func (s Session) SupportedSignals() ([]Signal, error) {
	var available []Signal
	for base := byte(0); base <= 0x40; base += 0x20 {
		reply, err := s.Bus.Request(s.Address, 0x01, base)
		var data []byte
		if err == nil {
			data, err = payload(reply, []byte{0x41, base}, 4)
		}
		if err != nil {
			if base == 0 {
				return nil, err
			}
			break
		}
		bitmap := binary.BigEndian.Uint32(data)
		for _, signal := range Signals {
			offset := int(signal.PID) - int(base)
			if offset > 0 && offset <= 32 && bitmap&(1<<(32-offset)) != 0 {
				available = append(available, signal)
			}
		}
		if bitmap&1 == 0 {
			break
		}
	}
	return available, nil
}

func (s Session) ReadSignal(signal Signal) (float64, error) {
	reply, err := s.Bus.Request(s.Address, 0x01, signal.PID)
	if err != nil {
		return 0, err
	}
	data, err := payload(reply, []byte{0x41, signal.PID}, signal.Width)
	if err != nil {
		return 0, err
	}
	value := int(data[0])
	if signal.Width == 2 {
		value = int(binary.BigEndian.Uint16(data))
	}
	return float64(value)*signal.Scale + signal.Offset, nil
}

func (s Session) powertrain(mode byte, name string) Module {
	m := Module{Name: name, Address: fmt.Sprintf("0x%X", s.Address)}
	reply, err := s.Bus.Request(s.Address, mode)
	if err == nil {
		m.Codes, err = parseOBDCodes(reply, mode, !s.KLine, name)
	}
	m.Result = Result(m.Codes, err)
	return m
}

func (s Session) Scan(report func(Module)) {
	s.ScanPowertrain(report)
	if s.KLine {
		return
	}
	// shortcut: fixed Toyota CAN address candidates, use a vehicle-specific map when available.
	for _, ecu := range []struct {
		name    string
		address uint32
	}{
		{"ABS / stability control", 0x7B0},
		{"SRS airbag", 0x780},
		{"Hybrid control", 0x7D2},
		{"Combination meter", 0x7C0},
	} {
		m := Module{Name: ecu.name, Address: fmt.Sprintf("0x%03X", ecu.address)}
		reply, err := s.Bus.Request(ecu.address, 0x19, 0x02, 0xFF)
		if err == nil {
			m.Codes, err = ParseUDSCodes(reply)
		}
		m.Result = Result(m.Codes, err)
		report(m)
	}
}

// ScanPowertrain reads the OBD-II stored, pending and, on CAN, permanent code lists.
func (s Session) ScanPowertrain(report func(Module)) {
	report(s.powertrain(0x03, "Stored powertrain codes"))
	report(s.powertrain(0x07, "Pending powertrain codes"))
	if !s.KLine {
		report(s.powertrain(0x0A, "Permanent powertrain codes"))
	}
}

// Result is a module's one-line scan outcome.
func Result(codes []Code, err error) string {
	if err != nil {
		return err.Error()
	}
	if len(codes) == 0 {
		return "No codes reported"
	}
	return fmt.Sprintf("%d reported", len(codes))
}

// DTC formats the two code bytes of a trouble code as its five-character text, such as P0420.
func DTC(a, b byte) string {
	return fmt.Sprintf("%c%01X%01X%02X", "PCBU"[a>>6], (a>>4)&3, a&15, b)
}

func parseOBDCodes(reply []byte, mode byte, can bool, status string) ([]Code, error) {
	data, err := payload(reply, []byte{mode + 0x40}, 0)
	if err != nil {
		return nil, err
	}
	if can {
		if len(data) == 0 || len(data[1:]) != int(data[0])*2 {
			return nil, errors.New("incomplete OBD-II code response")
		}
		data = data[1:]
	}
	if len(data)%2 != 0 {
		return nil, errors.New("incomplete OBD-II code response")
	}
	var codes []Code
	for i := 0; i < len(data); i += 2 {
		if data[i] != 0 || data[i+1] != 0 {
			code := DTC(data[i], data[i+1])
			codes = append(codes, Code{Code: code, Status: status, Detail: describe(code)})
		}
	}
	return codes, nil
}

// ParseUDSCodes reads a 0x59 0x02 reply to a read-codes-by-status request.
func ParseUDSCodes(reply []byte) ([]Code, error) {
	data, err := payload(reply, []byte{0x59, 0x02}, 1)
	if err != nil {
		return nil, err
	}
	mask, data := data[0], data[1:]
	if len(data)%4 != 0 {
		return nil, errors.New("incomplete UDS code response")
	}
	var codes []Code
	for i := 0; i < len(data); i += 4 {
		status := data[i+3] & mask
		code := DTC(data[i], data[i+1])
		detail := fmt.Sprintf("%s-%02X · %s", code, data[i+2], describe(code))
		if category, ok := failureTypes[data[i+2]>>4]; ok {
			detail += fmt.Sprintf(" · failure type 0x%02X, %s", data[i+2], category)
		}
		codes = append(codes, Code{
			Code:   fmt.Sprintf("%02X%02X%02X", data[i], data[i+1], data[i+2]),
			Status: fmt.Sprintf("UDS status 0x%02X%s", status, statusFlags(status)),
			Detail: detail,
		})
	}
	return codes, nil
}

var systems = map[byte]string{'P': "Powertrain", 'C': "Chassis", 'B': "Body", 'U': "Network"}

// SAE J2012 subsystem groups for P0 codes, keyed by the third character.
var powertrainGroups = map[byte]string{
	'0': "fuel and air metering, auxiliary emission controls", '1': "fuel and air metering", '2': "fuel and air metering",
	'3': "ignition system or misfire", '4': "auxiliary emission controls", '5': "vehicle speed, idle control and auxiliary inputs",
	'6': "computer and output circuits", '7': "transmission", '8': "transmission", '9': "transmission", 'A': "hybrid propulsion",
}

// SAE J2012 / ISO 15031-6 failure type byte categories, keyed by its high nibble.
var failureTypes = map[byte]string{
	0x0: "general failure information", 0x1: "general electrical failure", 0x2: "general signal failure",
	0x3: "FM or PWM failure", 0x4: "system internal failure", 0x5: "system programming failure",
	0x6: "algorithm-based failure", 0x7: "mechanical failure", 0x8: "bus signal or message failure", 0x9: "component failure",
}

// describe states what a five-character DTC's format establishes: system, who defines it and, for P0 codes, the subsystem.
func describe(code string) string {
	if len(code) != 5 {
		return ""
	}
	parts := []string{systems[code[0]]}
	switch code[1] {
	case '0':
		parts = append(parts, "SAE generic")
	case '1':
		parts = append(parts, "manufacturer specific")
	}
	if code[0] == 'P' && code[1] == '0' {
		if group, ok := powertrainGroups[code[2]]; ok {
			parts = append(parts, group)
		}
	}
	return strings.Join(parts, " · ")
}

// ISO 14229-1 DTC status bits, lowest bit first.
var statusBits = []string{
	"test failed", "failed this cycle", "pending", "confirmed",
	"not completed since clear", "failed since clear", "not completed this cycle", "warning lamp requested",
}

func statusFlags(status byte) string {
	var flags []string
	for bit, name := range statusBits {
		if status&(1<<bit) != 0 {
			flags = append(flags, name)
		}
	}
	if len(flags) == 0 {
		return ""
	}
	return " · " + strings.Join(flags, ", ")
}
