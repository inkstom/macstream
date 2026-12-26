package tse

import (
	"encoding/binary"
	"testing"
)

// A minimal mode-1 visit with only a second result list and a mode-0
// follow-up with a calibration result and no matching directory ECU.
func visitSection() fixture {
	var b fixture
	b.add(uint32(0xffffffff), uint32(0xffffff03), 0x1027, 2)
	for _, mode := range []uint32{1, 0} {
		b.add(0, "visit", 16, make([]byte, 16), "", uint32(0), 16, make([]byte, 16), mode, make([]byte, 5))
		if mode == 1 {
			b.add(make([]byte, 24), 0, 1, []byte{1, 2}, "brakes", []byte{3}, make([]byte, 17), uint32(21), "detail")
		}
		b.add("", "", "", uint32(0), "", 0, 0)
		if mode == 0 {
			b.add(1, make([]byte, 8), "module", uint32(233), uint32(0), "", make([]byte, 3+32), 0, 99)
			b.add(2, "id1", "DCM A", "id2", "DCM B", 0, 1, "false", "")
			b.add("", "", 0, 16, make([]byte, 16+12))
		} else {
			b.add(0)
		}
		b.add(make([]byte, 6+28+80))
	}
	return b
}

func TestVisits(t *testing.T) {
	data := visitSection()
	list := healthChecks(cursor(data), []uint32{449})
	if len(list) != 2 || len(list[0].Lists[0]) != 0 || len(list[0].Lists[1]) != 1 || list[0].HasPermanent == nil || *list[0].HasPermanent || list[1].HasPermanent != nil {
		t.Fatal("visits or mode-dependent flags merged")
	}
	x := list[0].Lists[1][0]
	if x.Text != "brakes" || x.DetailNumber != 21 || x.Bytes != [3]byte{1, 2, 3} {
		t.Fatalf("row: %+v", x)
	}
	r := list[1].Results[0]
	if r.DirectoryIndex != nil || r.ResponseWord != 1 || r.CalibrationWord != 99 || r.Updates[0].Availability != "NO" || r.Updates[1].Result != nil || r.Updates[1].Availability != "NA" {
		t.Fatalf("unmatched module: %+v", r)
	}
	matched := healthChecks(cursor(data), []uint32{449, 233, 233})
	if *matched[1].Results[0].DirectoryIndex != 1 {
		t.Fatal("first matching directory entry was lost")
	}
}

func TestHealthSectionIntegrity(t *testing.T) {
	section := visitSection()
	// Replace the dual section of a synthetic event and update all later offsets.
	head := dualEvent()[:26+4+14*16+2+4*16+80]
	head[len(head)-80] = 0x40
	head[len(head)-78] = 0
	for i := 5; i < 14; i++ {
		binary.LittleEndian.PutUint32(head[30+16*i+12:], uint32(len(head)+len(section)))
	}
	setTestTail(head, len(section))
	b := append(head, section...)
	if e, err := Parse(b); err != nil || len(e.Health) != 2 || len(e.Captures) != 0 {
		t.Fatalf("valid event: %v", err)
	}
	reject := func() {
		t.Helper()
		if e, err := Parse(b); e != nil || err == nil {
			t.Fatal("accepted invalid Health Check")
		}
	}
	head[len(head)-80] = 0
	reject()
	head[len(head)-80] = 0x40
	b[len(head)+8] = 0
	reject()
	b[len(head)+8] = 0x27
	b[len(head)+10] = 1
	reject()
	b[len(head)+10] = 3
	reject()
}
