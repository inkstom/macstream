package tse

import (
	"slices"
	"testing"
)

func clockSystem(id uint32, ticks ...uint32) System {
	sig := Signal{Item: 34, Label: "Duplicate"}
	for i, tick := range ticks {
		sig.Samples = append(sig.Samples, Sample{Packet: i, Tick: tick, Elapsed: tick - ticks[0]})
	}
	return System{ECU: id, Signals: []Signal{sig}}
}

func TestPlaybackFlagSeek(t *testing.T) {
	a, b := clockSystem(224, 1000, 1041, 1099), clockSystem(162, 1017, 1064, 1142)
	p, err := NewPlayback(&Capture{Systems: []System{a, b}, Flags: []Marker{{1041, "onset"}, {1063, "between"}, {1142, "late"}, {1, "outside"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		step, flag        int
		tick, left, right uint32
		outside           []int
	}{
		{0, -1, 1000, 1000, 0, nil},
		{0, 0, 1041, 1041, 1017, nil},
		{0, 1, 1063, 1041, 1017, nil},
		{0, 2, 1142, 1041, 1142, []int{0}},
		{0, 3, 1, 1041, 1142, []int{0, 1}},
		{3, -1, 1064, 1041, 1064, nil},
		{5, -1, 1142, 1099, 1142, nil},
		{0, -1, 1000, 1000, 0, nil},
	} {
		f, err := p.Seek(tc.step, tc.flag)
		if err != nil || f.Count != 6 || f.Tick != tc.tick || !slices.Equal(f.Outside, tc.outside) || len(f.Rows) != 2 {
			t.Fatalf("%+v: %+v %v", tc, f, err)
		}
		for i, want := range []uint32{tc.left, tc.right} {
			row := f.Rows[i]
			if row.System != i || row.ECU != []uint32{224, 162}[i] || (row.Sample == nil) != (want == 0) || (row.Sample != nil && row.Sample.Tick != want) {
				t.Fatalf("%+v: row %d = %+v sample %+v", tc, i, row, row.Sample)
			}
		}
	}
	if _, err := p.Seek(6, -1); err == nil {
		t.Fatal("accepted invalid step")
	}
	if _, err := p.Seek(0, 4); err == nil {
		t.Fatal("accepted invalid marker")
	}
}

func TestPlaybackClockEdges(t *testing.T) {
	a := clockSystem(1, 0xfffffffe, 0xfffffffe, 3)
	a.Signals = append(a.Signals, Signal{Item: 34, Ordinal: 1})
	p, err := NewPlayback(&Capture{Systems: []System{a, clockSystem(2, 0xffffffff, 3)}})
	if err != nil {
		t.Fatal(err)
	}
	for i, tick := range []uint32{0xfffffffe, 0xfffffffe, 0xffffffff, 3} {
		f, err := p.Seek(i, -1)
		if err != nil || f.Count != 4 || f.Tick != tick || f.Rows[0].Sample.Packet != []int{0, 1, 1, 2}[i] || f.Rows[1].Sample != nil || f.DelayMS != []int64{0, 1, 4, 0}[i] {
			t.Fatalf("step %d: %+v %v", i, f, err)
		}
	}
	for _, s := range []System{clockSystem(0), clockSystem(1, 100, 150, 104), clockSystem(1, 0, 1<<31)} {
		if _, err := NewPlayback(&Capture{Systems: []System{s}}); err == nil {
			t.Fatal("accepted empty or ambiguous clock")
		}
	}
}
