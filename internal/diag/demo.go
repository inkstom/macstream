package diag

import (
	"encoding/binary"
	"math"
	"time"
)

type Demo struct{ Start time.Time }

func (d Demo) Close() {}

func (d Demo) Request(address uint32, p ...byte) ([]byte, error) {
	if address != 0x7E0 {
		switch address {
		case 0x7B0:
			return []byte{0x59, 0x02, 0xFF, 0xC1, 0x20, 0x87, 0x09}, nil
		case 0x780, 0x7C0:
			return []byte{0x59, 0x02, 0xFF}, nil
		}
		return nil, ErrNoReply
	}
	switch p[0] {
	case 0x09:
		return append([]byte{0x49, 0x02, 0x01}, "JTDDEM00000000001"...), nil
	case 0x03:
		return []byte{0x43, 1, 0x04, 0x20}, nil
	case 0x07, 0x0A:
		return []byte{p[0] + 0x40, 0}, nil
	case 0x01:
		swing := math.Sin(time.Since(d.Start).Seconds()/2) + 1
		switch p[1] {
		case 0x00:
			return []byte{0x41, 0x00, 0x18, 0x1A, 0x80, 1}, nil
		case 0x20:
			return []byte{0x41, 0x20, 0, 2, 0, 1}, nil
		case 0x40:
			return []byte{0x41, 0x40, 0x40, 0, 0, 0}, nil
		case 0x04:
			return []byte{0x41, p[1], byte(55 + swing*10)}, nil
		case 0x05:
			return []byte{0x41, p[1], 128}, nil
		case 0x0C:
			return binary.BigEndian.AppendUint16([]byte{0x41, p[1]}, uint16(3000+swing*600)), nil
		case 0x0D:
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
