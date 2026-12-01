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
	m.Result = result(m.Codes, err)
	return m
}

func (s Session) Scan(report func(Module)) {
	report(s.powertrain(0x03, "Stored powertrain codes"))
	report(s.powertrain(0x07, "Pending powertrain codes"))
	if s.KLine {
		return
	}
	report(s.powertrain(0x0A, "Permanent powertrain codes"))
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
			m.Codes, err = parseUDSCodes(reply)
		}
		m.Result = result(m.Codes, err)
		report(m)
	}
}

func result(codes []Code, err error) string {
	if err != nil {
		return err.Error()
	}
	if len(codes) == 0 {
		return "No codes reported"
	}
	return fmt.Sprintf("%d reported", len(codes))
}

func dtc(a, b byte) string {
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
			codes = append(codes, Code{dtc(data[i], data[i+1]), status})
		}
	}
	return codes, nil
}

func parseUDSCodes(reply []byte) ([]Code, error) {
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
		codes = append(codes, Code{
			fmt.Sprintf("%02X%02X%02X", data[i], data[i+1], data[i+2]),
			fmt.Sprintf("UDS status 0x%02X", status),
		})
	}
	return codes, nil
}
