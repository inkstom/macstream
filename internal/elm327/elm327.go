// Package elm327 runs MacStream's diagnostic reads through an ELM327-style adapter such as the
// Veepeak OBDCheck BLE. It talks 11-bit ISO 15765-4 CAN at 500 kbit/s with headers on and
// reassembles ISO-TP frames itself, so replies match the other drivers' payload layout.
package elm327

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"macstream/internal/diag"
)

// Transport sends one command line and returns the reply text up to the '>' prompt.
type Transport interface {
	Command(line string, timeout time.Duration) (string, error)
	Close()
}

type Bus struct {
	transport Transport
	header    uint32
	Version   string
}

func Open(transport Transport) (*Bus, error) {
	b := &Bus{transport: transport}
	if _, err := transport.Command("ATZ", 5*time.Second); err != nil {
		transport.Close()
		return nil, err
	}
	// Echo and linefeeds off, spaces and headers on (headers keep the ISO-TP PCI byte), CAN 11/500.
	for _, command := range []string{"ATE0", "ATL0", "ATS1", "ATH1", "ATSP6", "ATCAF1"} {
		if err := b.at(command); err != nil {
			transport.Close()
			return nil, err
		}
	}
	b.Version = "ELM327"
	if reply, err := transport.Command("ATI", 2*time.Second); err == nil {
		if lines := strings.Fields(strings.ReplaceAll(reply, "\r", "\n")); len(lines) > 0 {
			b.Version = strings.Join(lines, " ")
		}
	}
	return b, nil
}

func (b *Bus) Close() { b.transport.Close() }

func (b *Bus) at(command string) error {
	reply, err := b.transport.Command(command, 2*time.Second)
	if err != nil {
		return err
	}
	if !strings.Contains(reply, "OK") {
		return fmt.Errorf("adapter rejected %s: %.40q", command, reply)
	}
	return nil
}

func (b *Bus) Request(address uint32, payload ...byte) ([]byte, error) {
	// The services diag.Session uses: live data, codes, test results and vehicle info, plus clearing codes (04, 14),
	// which MacStream sends only after its confirmation sheet.
	if len(payload) == 0 || !bytes.ContainsRune([]byte{0x01, 0x03, 0x04, 0x06, 0x07, 0x09, 0x0A, 0x14, 0x19}, rune(payload[0])) {
		return nil, errors.New("request is outside the supported diagnostic services")
	}
	if address != b.header {
		b.header = 0
		if err := b.at(fmt.Sprintf("ATSH%03X", address)); err != nil {
			return nil, err
		}
		if err := b.at(fmt.Sprintf("ATCRA%03X", address+8)); err != nil {
			return nil, err
		}
		b.header = address
	}
	reply, err := b.transport.Command(fmt.Sprintf("%X", payload), 5*time.Second)
	if err != nil {
		return nil, err
	}
	return parse(reply, address+8, payload[0])
}

var adapterErrors = []string{"CAN ERROR", "BUS ERROR", "BUS BUSY", "UNABLE TO CONNECT", "STOPPED",
	"BUFFER FULL", "DATA ERROR", "RX ERROR", "FB ERROR", "LV RESET", "ACT ALERT", "?"}

// parse reassembles the ISO-TP message from `7E8 10 14 49 02 …` frames sent by rx and checks it
// answers service. "Response pending" (7F xx 78) messages are skipped.
func parse(text string, rx uint32, service byte) ([]byte, error) {
	id := fmt.Sprintf("%03X", rx)
	var message []byte
	total := -1
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\r' || r == '\n' }) {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != id {
			continue
		}
		frame, err := hex.DecodeString(strings.Join(fields[1:], ""))
		if err != nil || len(frame) < 2 {
			continue
		}
		switch frame[0] >> 4 {
		case 0:
			total, message = int(frame[0]&0x0F), frame[1:]
		case 1:
			total, message = int(frame[0]&0x0F)<<8|int(frame[1]), frame[2:]
		case 2:
			if total < 0 {
				continue
			}
			message = append(message, frame[1:]...)
		default:
			continue
		}
		if total < 0 || len(message) < total {
			continue
		}
		message = message[:total]
		if len(message) >= 3 && message[0] == 0x7F && message[2] == 0x78 {
			total, message = -1, nil
			continue
		}
		if len(message) >= 3 && message[0] == 0x7F && message[1] == service {
			return nil, fmt.Errorf("ECU declined service (NRC 0x%02X)", message[2])
		}
		if len(message) == 0 || message[0] != service+0x40 {
			return nil, fmt.Errorf("unexpected ECU reply % X", message)
		}
		return message, nil
	}
	if total >= 0 {
		return nil, errors.New("incomplete multi-frame reply from adapter")
	}
	for _, e := range adapterErrors {
		if strings.Contains(text, e) {
			return nil, fmt.Errorf("adapter reported %s", e)
		}
	}
	return nil, diag.ErrNoReply
}
