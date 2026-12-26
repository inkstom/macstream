package tse

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

type fixture []byte

func (f *fixture) add(items ...any) {
	for _, x := range items {
		switch v := x.(type) {
		case int:
			*f = binary.LittleEndian.AppendUint16(*f, uint16(v))
		case uint32:
			*f = binary.LittleEndian.AppendUint32(*f, v)
		case string:
			f.add(len(v))
			*f = append(*f, v...)
		case fixture:
			f.add(uint32(len(v)))
			*f = append(*f, v...)
		case []byte:
			*f = append(*f, v...)
		default:
			panic("unexpected test fixture type")
		}
	}
}

// Two definitions share one item. The ring begins three bytes before the end
// of storage and the packet clock wraps between the two readings.
func playback() fixture {
	var frames, def, table, ring, system fixture
	frames.add(2, 0, uint32(1), 7, make([]byte, 510), make([]byte, 14), 2, make([]byte, 496), uint32(2), uint32(21), uint32(1), uint32(21), uint32(2))
	def.add(4, 0, 21, 7, 3, 12, "Reading", "", "counts", 0, make([]byte, 25), uint32(0), make([]byte, 12))
	table.add(1, 0, uint32(2), def, def)
	ring.add(1, 0, uint32(0), 0, uint32(12), uint32(0), uint32(9), uint32(9), uint32(9), uint32(12), uint32(12),
		[]byte{255, 0x10, 0x11, 3, 0, 0, 0, 0x20, 0x21, 254, 255, 255})
	system.add(uint32(449), "Body", "Diagnosis", 1, 2, 21, 21, frames, table, ring, 0, 2, 21, uint32(88), 21, uint32(99))
	return system
}

func dualEvent() fixture {
	var dual, header fixture
	dual.add(uint32(0xffffffff), uint32(0xffffff19), 0x1027, 1, 0, "", 16, make([]byte, 16), "", uint32(0), 1, uint32(91), "Marker", 0, 0, make([]byte, 20), 1, []byte(playback()))
	header.add([]byte{0x9a, 0x53, 0xdb, 0x12, 'T', 'S', 'E', 0}, uint32(0), 0x102c, make([]byte, 12), "", "")
	start := uint32(len(header) + 14*16 + 2 + 4*16 + 80)
	record := func(tag string, offset uint32) {
		var name [12]byte
		copy(name[:], tag)
		header.add(name[:], offset)
	}
	offset := start
	for _, name := range []string{"IniCarInfo", "ConfCarInfo", "MultiPID", "FuncName", "HealthCheck", "TimeStamp", "ROBCommon", "MILMessage", "CanBus", "DualData", "DDRData", "OpeFFD", "ImgFFD", "ECUInfo"} {
		if name == "DDRData" {
			offset += uint32(len(dual))
		}
		record(name, offset)
	}
	header.add(0)
	for _, name := range []string{"MktMonRam", "MktMonRamSSR", "TMRRep", "ErrRep"} {
		record(name, offset)
	}
	header.add([]byte{0, 0, 4}, make([]byte, 77))
	return append(header, dual...)
}

// Replacing a synthetic event body also moves the four empty trailing
// sections. Their offsets precede the 80-byte flag array.
func setTestTail(header fixture, size int) {
	for i := 1; i <= 4; i++ {
		at := len(header) - 80 - 16*i + 12
		binary.LittleEndian.PutUint32(header[at:], uint32(len(header)+size))
	}
}

func TestDualData(t *testing.T) {
	data := dualEvent()
	event, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	a := event.Captures[0]
	s := a.Systems[0]
	if a.Kind != "DualData" || a.Flags[0] != (Marker{91, "Marker"}) || s.ECU != 449 || s.Group != "Diagnosis" || s.Alphabetical == nil || !*s.Alphabetical || len(s.Signals) != 2 || !slices.Equal(s.Selection, []uint16{21, 21}) {
		t.Fatalf("wrong capture: %+v", a)
	}
	for i, sig := range s.Signals {
		if sig.Ordinal != i || *sig.HelpEntry != 0 || *sig.HelpID != 88 || len(sig.Samples) != 2 {
			t.Fatalf("definition %d: %+v", i, sig)
		}
		x, y := sig.Samples[0], sig.Samples[1]
		if x.Tick != 0xfffffffe || y.Tick != 3 || y.Elapsed != 5 || x.Source != "1011" || y.Source != "2021" || *x.Raw != 513 || *y.Raw != 3 {
			t.Fatalf("bad wrapped samples: %+v", sig.Samples)
		}
	}
}

func TestRejectInvalidRecords(t *testing.T) {
	data := dualEvent()
	reject := func(b []byte) {
		t.Helper()
		if event, err := Parse(b); err == nil || event != nil {
			t.Fatal("accepted corrupt record")
		}
	}
	for i := range data {
		reject(data[:i])
	}
	for _, field := range []string{"DualData", "DDRData", "Reading"} {
		b := bytes.Clone(data)
		pos := bytes.Index(b, []byte(field))
		if field == "Reading" {
			binary.LittleEndian.PutUint16(b[pos-2:], 65535)
		} else {
			binary.LittleEndian.PutUint32(b[pos+12:], 0xffffffff)
		}
		reject(b)
	}
}

func TestRawKinds(t *testing.T) {
	for _, tc := range []struct {
		kind, last uint16
		want       int32
		status     string
	}{
		{0, 31, -2, ""}, {31, 31, -16777217, ""}, {4, 31, 0, "byte array"}, {32, 31, 0, "byte array"}, {0, 32, 0, "unsupported bit range"},
	} {
		var x Sample
		x.decode(&Signal{Kind: tc.kind, Last: tc.last}, []byte{255, 255, 255, 254}, 0)
		if x.Status != tc.status || (x.Raw == nil) != (tc.status != "") || (x.Raw != nil && *x.Raw != tc.want) {
			t.Errorf("%+v: %+v", tc, x)
		}
	}
}

func TestSavedSelection(t *testing.T) {
	s := System{Selection: []uint16{34, 3, 34}}
	s.DisplayIDs = slices.Clone(s.Selection)
	meta := RecordedTest{Substitute: 1, Original: 34, IncludeExtras: 1, ExtraIDs: []uint16{3, 99, 99}}
	meta.adjust(&s)
	if !slices.Equal(s.Selection, []uint16{34, 3, 34}) || !slices.Equal(s.DisplayIDs, []uint16{3, 34, 8500, 99}) {
		t.Fatalf("%+v", s)
	}
}

func FuzzEvent(f *testing.F) {
	f.Add([]byte(dualEvent()))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = Parse(b) })
}
