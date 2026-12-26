package tse

import (
	"encoding/binary"
	"testing"
)

func stampEvent(section fixture) fixture {
	head := dualEvent()[:30+14*16+2+4*16+80]
	head[len(head)-79] = 2
	head[len(head)-78] = 0
	for i := 6; i < 14; i++ {
		binary.LittleEndian.PutUint32(head[30+16*i+12:], uint32(len(head)+len(section)))
	}
	setTestTail(head, len(section))
	return append(head, section...)
}

func TestTimeStampBoundaries(t *testing.T) {
	var b fixture
	b.add(uint32(0xffffffff), uint32(0xffffff12), 0x1027, 1)
	b.add(7, "visit", 16, 2026, 5, 0, 3, 9, 12, 3, 45, "note")
	for i := range 2 {
		b.add(uint32(1), uint32(2), uint32(3), i, "a", "b", "c", []byte{2, 3}, make([]byte, 17))
		b.add(1, uint32(4), "item", uint32(55), uint32(66), []byte{77}, make([]byte, 16))
		b.add(1, uint32(5), "entry", []byte{8})
	}
	b.add(0, 0, make([]byte, 80))
	event, err := Parse(stampEvent(b))
	if err != nil || !event.HasContent() || len(event.TimeStamps) != 1 {
		t.Fatalf("missing report: %v", err)
	}
	r := event.TimeStamps[0]
	d := r.Pair[1].Detail
	if r.RecordedAt() != "05/03/2026 09:12:03" || r.Time[7] != 45 || d.Word != 1 || d.Items[0].Values != [3]uint32{55, 66, 77} || d.Entries[0].Byte != 8 {
		t.Fatal("report lost its time or nested details")
	}
	invalid := func(data fixture) {
		t.Helper()
		if e, err := Parse(data); err == nil || e != nil {
			t.Fatal("invalid Time Stamp was accepted")
		}
	}
	for i := 0; i < len(b); i++ {
		invalid(stampEvent(b[:i]))
	}
	invalid(stampEvent(append(b, 0)))
	off := stampEvent(b)
	off[len(off)-len(b)-79] = 0
	invalid(off)
	b[8] = 0
	invalid(stampEvent(b))
	b[8] = 0x27
	b[10] = 2
	invalid(stampEvent(b))
}

func checkTimeStampMap(t *testing.T, read func(string) []byte) {
	e, err := Parse(read("synthetic-time-stamp.tse"))
	if err != nil || len(e.TimeStamps) != 2 || len(e.Captures)+len(e.Health) != 0 {
		t.Fatalf("Time Stamp reports: %v", err)
	}
	for i, r := range e.TimeStamps {
		if r.Time[6] != uint16(i) || len(r.Groups) != 1 || r.Groups[0][11].Texts[0] != "Detail 11" || len(r.Systems) != 1 {
			t.Fatalf("report %d", i)
		}
		s := r.Systems[0]
		if s.Name != [2]string{"Engine", "Main Body"}[i] || len(s.Codes) != 1 || s.Codes[0].Code != "C1234" || len(s.Codes[0].Entries) != 1 || len(s.Faults) != 1 {
			t.Fatalf("system %d", i)
		}
		f := s.Faults[0]
		if f.Code != [2]string{"P001011", "C000087"}[i] || len(f.Fields) != 1 || len(f.Fields[0].Samples) != 1 || f.Fields[0].Samples[0] != (FaultSample{Raw: uint32(10 + i), Text: "At fault"}) {
			t.Fatalf("fault %d", i)
		}
	}
}
