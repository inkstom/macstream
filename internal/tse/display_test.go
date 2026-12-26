package tse

import (
	"math"
	"testing"
)

func TestSavedDisplay(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    Signal
		raw  int32
		want string
	}{
		{"signed decimal", Signal{Kind: 2, Last: 15, Scale: Scale{1, 3, 2, 1, 2}}, 65526, "-0.14"},
		{"positive decimal", Signal{Kind: 2, Last: 15, Scale: Scale{1, 3, 2, 1, 2}}, 82, " 1.24"},
		{"zero divisor", Signal{Kind: 2, Last: 7, Scale: Scale{0, 3, 0, 2, 0}}, 8, "26"},
		{"negative sign magnitude", Signal{Kind: 2, Last: 7, Scale: Scale{3, 1, 1, 0, 0}}, 129, "-1"},
		{"scaled state", Signal{Kind: 20, Last: 7, Scale: Scale{0, 3, 1, 5, 6}, labels: map[int32]string{1: "raw", 8: "scaled"}}, 1, "scaled"},
		{"empty match", Signal{Kind: 22, Last: 7, Scale: Scale{0, 1, 1, 0, 0}, labels: map[int32]string{1: ""}}, 1, noData},
		{"lower first", Signal{Kind: 13, Last: 7, References: []uint32{0, 3, 4}, labels: map[int32]string{0: "low", 1: "high"}}, 4, "low"},
		{"signed upper", Signal{Kind: 13, Last: 7, Scale: Scale{Sign: 1}, References: []uint32{0, 10, 245}, labels: map[int32]string{0: "low", 1: "high"}}, 10, "high"},
		{"light threshold", Signal{Kind: 24, Last: 15}, 3001, "1508"},
		{"clear angle bit", Signal{Kind: 25, Last: 7, Scale: Scale{0, 1, 1, 99, 0}}, 2, "2"},
		{"set angle bit", Signal{Kind: 25, Last: 7, Scale: Scale{0, 1, 1, 99, 0}}, 130, "97"},
		{"small hex", Signal{Kind: 3, Last: 2}, 0, "0"},
		{"reversed hex", Signal{Kind: 31, Last: 15}, 0xab12, "AB12"},
		{"float negative tie", Signal{Kind: 28, Last: 31, Scale: Scale{Places: 2}}, int32(math.Float32bits(-1.125)), "-1.13"},
		{"float negative zero", Signal{Kind: 28, Last: 31, Scale: Scale{Places: 2}}, math.MinInt32, "0.00"},
		{"float below zero", Signal{Kind: 28, Last: 31, Scale: Scale{Places: 2}}, int32(math.Float32bits(-0.0002)), "-0.00"},
		{"float NaN", Signal{Kind: 28, Last: 31}, 0x7fc00000, noData},
		{"float upper", Signal{Kind: 28, Last: 31}, 0x4f000000, noData},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := Sample{Raw: &tc.raw}
			x.format(&tc.s)
			if x.Display == nil || *x.Display != tc.want {
				t.Fatalf("got %+v, want %q", x, tc.want)
			}
		})
	}
}

func TestUnsupportedDisplay(t *testing.T) {
	for _, s := range []Signal{{Item: 337, Kind: 2}, {Item: 10000, Kind: 1}, {Kind: 2, Scale: Scale{Sign: 2}}, {Kind: 13, labels: map[int32]string{0: "low"}}, {Kind: 28, Scale: Scale{Places: 9}}, {Kind: 99}} {
		value := int32(42)
		x := Sample{Raw: &value}
		x.format(&s)
		if x.Display != nil || x.Reason == "" || *x.Raw != 42 {
			t.Fatalf("unverified display escaped: %+v", x)
		}
	}
}

func TestStoredPatternText(t *testing.T) {
	var data fixture
	data.add(make([]byte, 25), uint32(5))
	for _, p := range []struct {
		value uint32
		label string
	}{{1, "First"}, {1, "Second"}, {2, ""}, {3, "\x00"}, {4, ""}} {
		data.add(uint32(77), p.label, p.value, uint32(0))
	}
	c := cursor(data)
	var s Signal
	s.readScale(&c)
	c.done()
	if len(s.labels) != 4 || s.labels[1] != "First" || s.labels[2] != "Second" || s.labels[3] != "" || s.labels[4] != "" {
		t.Fatalf("bad pattern selection: %v", s.labels)
	}
}

func TestByteText(t *testing.T) {
	for _, tc := range []struct {
		kind      uint16
		src, want string
	}{
		{4, "41420058595a", "AB"}, {32, "41420058595a", "ZYX"}, {4, "0041", ""}, {32, "41ff", "\\xffA"},
	} {
		x := Sample{Source: tc.src}
		x.format(&Signal{Kind: tc.kind})
		if x.Display == nil || *x.Display != tc.want {
			t.Fatalf("bad byte text: %+v", x)
		}
	}
}
