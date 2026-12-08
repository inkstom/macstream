package diag

import (
	"encoding/binary"
	"math"
	"time"
)

// Demo simulates a Toyota on CAN. Cleared remembers which modules had codes cleared; it may be nil for read-only use.
type Demo struct {
	Start     time.Time
	Cleared   map[uint32]bool
	EngineOff bool // ignition on, engine stopped: engine speed and vehicle speed read 0
}

func NewDemo() Demo { return Demo{Start: time.Now(), Cleared: map[uint32]bool{}} }

func (d Demo) Close() {}

func (d Demo) Request(address uint32, p ...byte) ([]byte, error) {
	if len(p) > 0 && (p[0] == 0x04 || p[0] == 0x14) && d.Cleared != nil {
		if address != 0x7E0 && address != 0x7B0 && address != 0x780 && address != 0x7C0 {
			return nil, ErrNoReply
		}
		d.Cleared[address] = true
		return []byte{p[0] + 0x40}, nil
	}
	if address != 0x7E0 {
		switch address {
		case 0x7B0:
			if d.Cleared[0x7B0] {
				return []byte{0x59, 0x02, 0xFF}, nil
			}
			return []byte{0x59, 0x02, 0xFF, 0xC1, 0x20, 0x87, 0x09}, nil
		case 0x780, 0x7C0:
			return []byte{0x59, 0x02, 0xFF}, nil
		}
		return nil, ErrNoReply
	}
	switch p[0] {
	case 0x09:
		switch p[1] {
		case 0x02:
			return append([]byte{0x49, 0x02, 0x01}, "JTDDEM00000000001"...), nil
		case 0x04:
			return append([]byte{0x49, 0x04, 0x01}, "DEMOCAL000001\x00\x00\x00"...), nil
		case 0x06:
			return []byte{0x49, 0x06, 0x01, 0x1A, 0x2B, 0x3C, 0x4D}, nil
		}
	case 0x06:
		switch p[1] {
		case 0x00:
			return []byte{0x46, 0x00, 0, 0, 0, 1}, nil // only MIDs from 0x21 on
		case 0x20:
			return []byte{0x46, 0x20, 0x80, 0, 0, 0}, nil // MID 0x21, catalyst bank 1
		case 0x21:
			// Values from the Techstream map's Monitor Details examples.
			return []byte{0x46, 0x21, 0xA7, 0x8C, 0xFF, 0xE7, 0xFF, 0x9C, 0x00, 0x64, 0x21, 0xA1, 0x86, 0, 2, 0, 0, 0, 1}, nil
		}
	case 0x03:
		if d.Cleared[0x7E0] {
			return []byte{0x43, 0}, nil
		}
		return []byte{0x43, 1, 0x04, 0x20}, nil
	case 0x07, 0x0A:
		return []byte{p[0] + 0x40, 0}, nil
	case 0x01:
		swing := math.Sin(time.Since(d.Start).Seconds()/2) + 1
		switch p[1] {
		case 0x00:
			return []byte{0x41, 0x00, 0x98, 0x1A, 0x80, 1}, nil
		case 0x20:
			return []byte{0x41, 0x20, 0, 2, 0, 1}, nil
		case 0x40:
			return []byte{0x41, 0x40, 0x40, 0, 0, 0}, nil
		case 0x01:
			// MIL on with P0420 stored; after a clear the lamp is off and the catalyst, EVAP and O2 monitors must run again.
			if d.Cleared[0x7E0] {
				return []byte{0x41, 0x01, 0x00, 0x07, 0x65, 0x25}, nil
			}
			return []byte{0x41, 0x01, 0x81, 0x07, 0x65, 0x00}, nil
		case 0x04:
			return []byte{0x41, p[1], byte(55 + swing*10)}, nil
		case 0x05:
			return []byte{0x41, p[1], 128}, nil
		case 0x0C:
			if d.EngineOff {
				return []byte{0x41, p[1], 0, 0}, nil
			}
			return binary.BigEndian.AppendUint16([]byte{0x41, p[1]}, uint16(3000+swing*600)), nil
		case 0x0D:
			if d.EngineOff {
				return []byte{0x41, p[1], 0}, nil
			}
			return []byte{0x41, p[1], byte(swing * 15)}, nil
		case 0x0F:
			return []byte{0x41, p[1], 65}, nil
		case 0x11:
			return []byte{0x41, p[1], byte(24 + swing*11)}, nil
		case 0x2F:
			return []byte{0x41, p[1], 153}, nil
		case 0x42:
			return binary.BigEndian.AppendUint16([]byte{0x41, p[1]}, 13700), nil
		}
	}
	return nil, ErrNoReply
}
