package tse

import (
	"slices"
	"testing"
)

func TestTraceTimeAndScale(t *testing.T) {
	a, b := clockSystem(1, 1000, 1041, 1099), clockSystem(2, 1017, 1064, 1064, 1142)
	sig := &b.Signals[0]
	sig.Kind, sig.Last, sig.Unit = 2, 15, "V"
	sig.Scale = Scale{1, 3, 2, 1, 2}
	for i, v := range []int32{82, 65526, 0, 1} {
		sig.Samples[i].Raw = &v
	}
	p, err := NewPlayback(&Capture{Systems: []System{a, b}})
	if err != nil {
		t.Fatal(err)
	}
	trace := p.Trace(1, 0)
	if trace.DurationMS != 142 || trace.Basis != "V" || !slices.Equal(trace.Points, [][2]float64{{17, 1.24}, {64, -0.14}, {64, 0.01}, {142, 0.02}}) {
		t.Fatalf("bad trace: %+v", trace)
	}
	for ms, want := range map[int64]int{-1: 0, 16: 0, 17: 1, 41: 2, 64: 4, 200: 6} {
		if got := p.IndexAt(ms); got != want {
			t.Errorf("%d ms: got %d, want %d", ms, got, want)
		}
	}
	if len(p.Trace(0, 0).Points) != 0 || len(p.Trace(1, -1).Points) != 0 {
		t.Fatal("graphed missing data")
	}
}

func TestTraceExtrema(t *testing.T) {
	s := Signal{Kind: 3}
	for i := range 20000 {
		var v int32
		switch i {
		case 901:
			v = 128
		case 902:
			v = -129
		}
		s.Samples = append(s.Samples, Sample{Packet: i, Tick: uint32(i), Elapsed: uint32(i), Raw: &v})
	}
	p, err := NewPlayback(&Capture{Systems: []System{{Signals: []Signal{s}}}})
	if err != nil {
		t.Fatal(err)
	}
	points := p.Trace(0, 0).Points
	high := slices.Index(points, [2]float64{901, 128})
	low := slices.Index(points, [2]float64{902, -129})
	if len(points) > 4*720 || high < 0 || high >= low || p.IndexAt(901) != 901 || points[len(points)-1][0] != 19999 {
		t.Fatalf("lost peak or time order: %d points, high=%d low=%d", len(points), high, low)
	}
}
