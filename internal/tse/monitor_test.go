package tse

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
)

func TestSpecialFuelValues(t *testing.T) {
	v := FuelValue(0x7ff8000000000001)
	if v.Finite() || v.String() != "010000000000f87f" {
		t.Fatal("payload lost")
	}
	b, err := json.Marshal([]FuelValue{FuelValue(math.Float64bits(-1.25)), 0, v})
	if err != nil || string(b) != `[-1.25,0,{"bits_le_hex":"010000000000f87f"}]` {
		t.Fatalf("fuel values: %s, %v", b, err)
	}
}

func TestScopeScaleAndSteps(t *testing.T) {
	for i, v := range []uint32{20, 50, 100, 200, 500, 1000, 2000, 5000, 10000, 20000} {
		for ch := 1; ch <= 4; ch++ {
			r := scopeRange(ch, v)
			want := []int{200, 500, 1000, 2000, 5000, 10, 20, 50, 100, 200}[i]
			if r.Maximum != want || r.Minimum != -want || r.Preference != 11-i || r.Item != 4*(11-i)+ch || (r.Unit == "V") != (i >= 5) {
				t.Fatalf("range: %+v", r)
			}
		}
	}
	if r := scopeRange(3, 1234); r.Unit != "" || r.Value != 1234 || r.Item != 0 {
		t.Fatalf("guessed range: %+v", r)
	}
	a, b := clockSystem(1, 10, 10, 12), clockSystem(1, 11, 12, 12)
	for _, s := range []System{a, b} {
		for i := range s.Signals[0].Samples {
			v := int32(i + 1)
			s.Signals[0].Samples[i].Raw = &v
		}
	}
	p, err := NewPlayback(&Capture{Scope: &ScopeCapture{}, Systems: []System{a, b}})
	if err != nil {
		t.Fatal(err)
	}
	for j, want := range [][3]float64{{0, 1, 3}, {2, 3, 4}} {
		tr := p.Trace(j, 0)
		if tr.StepCount != 5 || tr.DurationMS != 2 || len(tr.Points) != 3 {
			t.Fatalf("trace: %+v", tr)
		}
		for i, x := range want {
			if tr.Points[i][0] != x {
				t.Fatal("coincident sample lost")
			}
		}
	}
}

// A section at the end of an event with no module directory. All
// attachment offsets are absolute, including those for zero-length files.
func TestAttachmentInventory(t *testing.T) {
	h := dualEvent()[:30+14*16+2+4*16+80]
	clear(h[len(h)-80:])
	h[len(h)-80] = 1
	for i := 0; i < 14; i++ {
		binary.LittleEndian.PutUint32(h[30+16*i+12:], uint32(len(h)))
	}
	setTestTail(h, 0)
	section := fixture{}
	section.add(uint32(0xffffffff), uint32(0xffffffff), 0x2009, 1, uint32(17))
	tag := func(name string) int {
		var label [12]byte
		copy(label[:], name)
		section.add(label[:], uint32(0))
		return len(section) - 4
	}
	vim, country := tag("VimLog"), tag("CountryInfo")
	section.add("Report", "", make([]byte, 16+4+8+2))
	mode := len(section)
	section.add(uint32(0), 1, "../example", fixture("PRIVATE-BODY"), uint32(12))
	length := len(section) - 4
	for range 3 {
		section.add("", fixture{}, uint32(0))
	}
	binary.LittleEndian.PutUint32(section[vim:], uint32(len(h)+len(section)))
	section.add("log", fixture{}, uint32(0), 0, make([]byte, 4+14+22+24+14+6+32))
	binary.LittleEndian.PutUint32(section[country:], uint32(len(h)+len(section)))
	section.add(make([]byte, 2+4+80+116))
	wrap := func(x fixture) fixture { return append(h[:len(h):len(h)], x...) }
	good := wrap(section)
	e, err := Parse(good)
	if err != nil || len(e.Errors) != 1 || !e.HasContent() {
		t.Fatalf("attachment: %v", err)
	}
	a := e.Errors[0].Screenshots[0]
	data, err := json.Marshal(e)
	if err != nil || string(good[a.Offset:a.Offset+a.Length]) != "PRIVATE-BODY" || bytes.Contains(data, []byte("PRIVATE-BODY")) || bytes.Contains(data, []byte("UFJJVkFURS1CT0RZ")) {
		t.Fatal("attachment offset or data disclosure")
	}
	reject := func(data []byte) {
		t.Helper()
		if e, err := Parse(data); err == nil || e != nil {
			t.Fatal("bad error report accepted")
		}
	}
	for i := range len(section) {
		reject(wrap(section[:i]))
	}
	for _, at := range []int{4, 8, 10, vim, country, mode, length, vim - 12, country - 12} {
		b := wrap(section)
		b[len(h)+at] ^= 1
		reject(b)
	}
	reject(wrap(append(section, 0)))
	good[len(h)-80] = 0
	reject(good)
}

func checkMonitorMap(t *testing.T, read func(string) []byte) {
	t.Run("DamagedSections", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			tag  byte
		}{
			{"fuel-consumption", 0x11},
			{"scope-channel-samples", 0x20},
			{"behavior-history", 0x15},
			{"behavior-history", 0x14},
		} {
			data := read("synthetic-" + tc.name + ".tse")
			pos := bytes.Index(data, []byte{0xff, 0xff, 0xff, 0xff, tc.tag, 0xff, 0xff, 0xff})
			if pos < 0 || pos+12 > len(data) {
				t.Fatalf("%s missing section %x", tc.name, tc.tag)
			}
			for _, offset := range []int{8, 10} {
				bad := bytes.Clone(data)
				binary.LittleEndian.PutUint16(bad[pos+offset:], 0xffff)
				if _, err := Parse(bad); err == nil {
					t.Fatalf("%s accepted corrupt section %x at +%d", tc.name, tc.tag, offset)
				}
			}
		}
	})
	parse := func(name string) *Event {
		t.Helper()
		b := read("synthetic-" + name + ".tse")
		e, err := Parse(b)
		if err != nil || !e.HasContent() {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := json.Marshal(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	fuel := parse("fuel-consumption").Captures
	if len(fuel) != 3 {
		t.Fatal("fuel count")
	}
	for i, c := range fuel {
		f := c.Fuel
		if c.Index != i%2 || c.Systems[0].ECU != [3]uint32{7, 7, 42}[i] || len(f.Series[0]) != 2 || len(f.Series[1]) != 1 || math.Float64frombits(uint64(f.Series[0][1])) != float64(i)-3.25 || f.Pairs[0][1] != 0x12345678 {
			t.Fatalf("fuel capture %d", i)
		}
	}
	if *fuel[0].Systems[0].Signals[0].Samples[1].Raw != -4 {
		t.Fatal("fuel packet conversion")
	}
	scopes := parse("oscilloscope").Captures
	if len(scopes) != 3 || len(scopes[0].Systems) != 2 || len(scopes[1].Systems) != 0 || scopes[2].Scope.Ranges[3].Unit != "" || scopes[2].Systems[0].ECU != 449 {
		t.Fatal("lost scope detail or empty capture")
	}
	c := parse("scope-channel-samples").Captures[0]
	if c.Scope.Details[0].Buffers[2] != (Extent{2288, 102}) {
		t.Fatal("wrong packet extent")
	}
	bad := bytes.Clone(read("synthetic-scope-channel-samples.tse"))
	binary.LittleEndian.PutUint32(bad[c.Scope.Details[0].Buffers[2].Offset-4:], 0xffffffff)
	if _, err := Parse(bad); err == nil {
		t.Fatal("accepted scope packets beyond the end of the section")
	}
	p, err := NewPlayback(&c)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][4]int32{{0, 64, 128, 255}, {128, 128, 255, 0}, {255, 1, 0, 0}, {1, 255, 64, 128}} {
		s := c.Systems[0].Signals[i]
		if int(s.Item) != c.Scope.Ranges[i].Item || len(s.Samples) != 4 || *s.Samples[0].Display != [4]string{"-50.00", " 0.00", " 9.92", "-198.44"}[i] {
			t.Fatalf("scope channel %d", i)
		}
		tr := p.Trace(0, i)
		for k, v := range want {
			if *s.Samples[k].Raw != v || s.Samples[k].Tick != uint32(1000+k/2) || tr.Points[k][0] != float64(k) {
				t.Fatalf("channel %d sample %d", i, k)
			}
		}
	}
	errors := parse("error-reports").Errors
	if len(errors) != 2 || len(errors[0].Screenshots) != 2 || errors[0].Screenshots[1].Length != 0 || errors[1].Log.Extent != (Extent{2646, 11}) || errors[0].Number != 40 || errors[1].Number != 41 {
		t.Fatal("error inventory")
	}
	r := parse("behavior-history").Behaviors
	if len(r) != 5 || r[0].DirectoryIndex != nil || len(r[0].Pairs) != 2 || r[1].DirectoryIndex != nil || len(r[1].Pairs) != 0 {
		t.Fatal("common history")
	}
	for i, x := range r[2:] {
		if x.ECU != [3]uint32{372, 372, 449}[i] || *x.DirectoryIndex != i/2 || x.Index != i%2 || x.Codes[0].Code != "X1010" || x.Tables[0].Rows[0].Groups[0].Number != 324 {
			t.Fatal("mixed occurrence history")
		}
	}
	if len(r[2].Codes[0].Fields[1].Values) != 0 || r[4].Codes[0].Fields[0].Values[1].Text != "2.1 units" || r[4].Codes[0].Fields[0].Descriptor.Texts[0] != "Output Current" {
		t.Fatal("behavior field history")
	}
}
