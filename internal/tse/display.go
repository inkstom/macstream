package tse

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

type Scale struct {
	Sign       uint8  `json:"sign_mode"`
	Multiplier int32  `json:"multiplier"`
	Divisor    int32  `json:"divisor"`
	Offset     int32  `json:"offset"`
	Places     uint16 `json:"decimal_places"`
}

func (s *Signal) readScale(d *cursor) {
	d.word()
	s.Scale = Scale{d.take(1)[0], int32(d.long()), int32(d.long()), int32(d.long()), d.word()}
	d.take(8)
	var previous string
	for range d.long() {
		d.long()
		// A zero-length field reuses the previous string. A stored NUL clears it.
		if size := int(d.word()); size > 0 {
			raw := d.take(size)
			first, _, _ := bytes.Cut(raw, []byte{0})
			previous = strings.ToValidUTF8(string(first), "�")
		}
		value := int32(d.long())
		d.long()
		if s.labels == nil {
			s.labels = make(map[int32]string)
		}
		if _, found := s.labels[value]; !found {
			s.labels[value] = previous
		}
	}
}

func (s Scale) valid() bool { return s.Sign == 0 || s.Sign == 1 || s.Sign == 3 }

func (s Scale) signed(raw uint32, width int) int64 {
	sign := uint32(1) << (width - 1)
	if raw&sign != 0 {
		switch s.Sign {
		case 1:
			return int64(raw&(sign-1)) - int64(sign)
		case 3:
			return -int64(raw & (sign - 1))
		}
	}
	return int64(raw)
}

func (s Scale) integer(raw uint32, width int) int32 {
	product := s.signed(raw, width) * int64(s.Multiplier)
	if s.Divisor != 0 {
		product /= int64(s.Divisor)
	}
	return int32(product + int64(s.Offset))
}

func decimal(value int32, places uint16) string {
	if places == 0 {
		return strconv.FormatInt(int64(value), 10)
	}
	sign := " "
	// Preserve the native 32-bit negate, including the INT_MIN formatting quirk.
	if value < 0 {
		sign = "-"
		value = -value
	}
	base := int32(math.Pow10(int(places)))
	return fmt.Sprintf("%s%d.%0*d", sign, value/base, places, value%base)
}

const noData = "-No Data-"

func floatText(raw uint32, places uint8) string {
	value := float64(math.Float32frombits(raw))
	if math.IsNaN(value) || value < math.MinInt32 || value >= 1<<31 {
		return noData
	}
	sign := ""
	if value < 0 {
		sign = "-"
	}
	// The exact product fits in 53 significant bits for binary32 and 0–8 places.
	base := int64(math.Pow10(int(places)))
	n := int64(math.Round(math.Abs(value) * float64(base)))
	if places == 0 {
		return sign + strconv.FormatInt(n, 10)
	}
	return fmt.Sprintf("%s%d.%0*d", sign, n/base, places, n%base)
}

func (s *Signal) threshold(raw uint32, width int) (string, bool) {
	value, upper, lower := int64(raw), int64(s.References[1]), int64(s.References[2])
	if s.Kind == 13 && s.Scale.Sign != 0 {
		value = int64(int32(s.Scale.signed(raw, width)))
		upper = int64(int32(s.Scale.signed(s.References[1], width)))
		lower = int64(int32(s.Scale.signed(s.References[2], width)))
	}
	var code int32
	switch {
	case value <= lower:
		code = 0
	case value >= upper:
		code = 1
	default:
		return "", false
	}
	label, ok := s.labels[code]
	return label, ok
}

func illumination(raw uint32) int32 {
	if raw == 0 {
		return 0
	}
	q := 30000 / raw
	if q > 622 {
		return int32(240000/raw) - 4400
	}
	return max(0, int32(q)-50)
}

func (x *Sample) format(s *Signal) {
	if s.Item == 0x151 || s.Item == 0x2710 {
		x.Reason = "special item"
		return
	}
	if s.Kind == 4 || s.Kind == 32 {
		b, err := hex.DecodeString(x.Source)
		if err != nil || len(b) == 0 {
			x.Reason = "missing byte text"
			return
		}
		if s.Kind == 32 {
			slices.Reverse(b)
		}
		var buf strings.Builder
		for _, v := range b {
			if v == 0 {
				break
			}
			if v > 127 {
				fmt.Fprintf(&buf, "\\x%02x", v)
			} else {
				buf.WriteByte(v)
			}
		}
		label := buf.String()
		x.Display = &label
		return
	}
	if x.Raw == nil || s.Last < s.First {
		x.Reason = "missing scalar"
		return
	}
	raw := uint32(*x.Raw)
	width := int(s.Last) - int(s.First) + 1
	scale := s.Scale
	if s.Kind <= 2 && scale.valid() && scale.Places <= 6 {
		n := scale.integer(raw, width)
		x.Snapshot = strconv.FormatFloat(float64(n)/math.Pow10(int(scale.Places)), 'f', 6, 64)
	}
	var text string
	switch s.Kind {
	case 3, 31:
		text = fmt.Sprintf("%0*X", width/4, raw)
	case 28:
		places := uint8(scale.Places)
		if places > 8 {
			x.Reason = "unsupported precision"
			return
		}
		text = floatText(raw, places)
		x.Snapshot = text
	case 1, 20, 22:
		if !scale.valid() {
			x.Reason = "unsupported sign mode"
			return
		}
		var found bool
		text, found = s.labels[scale.integer(raw, width)]
		if !found {
			x.Reason = "no matching pattern"
		} else if text == "" {
			x.Reason = "empty matching label"
		}
		if text == "" {
			text = noData
		}
	case 2, 6, 13, 24, 25:
		if s.Kind != 6 && !scale.valid() {
			x.Reason = "unsupported sign mode"
			return
		}
		if (s.Kind == 13 || s.Kind == 24) && len(s.labels) > 0 {
			if len(s.References) < 3 {
				x.Reason = "missing thresholds"
				return
			}
			if label, ok := s.threshold(raw, width); ok {
				x.Display = &label
				return
			}
		}
		if scale.Places > 8 {
			x.Reason = "unsupported precision"
			return
		}
		var n int32
		switch s.Kind {
		case 6:
			n = illumination(raw)
		case 24:
			if raw <= 3000 {
				n = int32(raw / 2)
			} else {
				n = int32(raw*8 - 22500)
			}
		case 25:
			bit := uint32(1) << (width - 1)
			if raw&bit == 0 {
				scale.Offset = 0
			} else {
				raw = bit - raw
			}
			n = scale.integer(raw, width)
		default:
			n = scale.integer(raw, width)
		}
		text = decimal(n, scale.Places)
	default:
		x.Reason = "unverified display kind"
		return
	}
	x.Display = &text
}
