package tse

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"strconv"
)

// FuelValue keeps IEEE-754 payloads for non-finite observations. They
// cannot be represented as JSON numbers and must not become a fake zero.
type FuelValue uint64

func (v FuelValue) Finite() bool {
	x := math.Float64frombits(uint64(v))
	return !math.IsNaN(x) && !math.IsInf(x, 0)
}

func (v FuelValue) String() string {
	x := math.Float64frombits(uint64(v))
	if !v.Finite() {
		return hex.EncodeToString(binary.LittleEndian.AppendUint64(nil, uint64(v)))
	}
	return strconv.FormatFloat(x, 'g', -1, 64)
}

func (v FuelValue) MarshalJSON() ([]byte, error) {
	x := math.Float64frombits(uint64(v))
	if !v.Finite() {
		return json.Marshal(struct {
			Bits string `json:"bits_le_hex"`
		}{v.String()})
	}
	return json.Marshal(x)
}

type MonitorDescriptor struct {
	Word  uint16    `json:"word"`
	Texts [3]string `json:"texts"`
	Last  uint16    `json:"last_word"`
}
type FuelMonitor struct {
	Number uint32            `json:"monitor_number"`
	First  MonitorDescriptor `json:"first_descriptor"`
	Series [2][]FuelValue    `json:"series"`
	Second MonitorDescriptor `json:"second_descriptor"`
	Values [5]uint32         `json:"descriptor_values"`
	Pairs  [][2]uint32       `json:"pairs"`
	Words  []uint16          `json:"words"`
	Final  [8]byte           `json:"final_bytes"`
}

func (c *cursor) monitorDescriptor() MonitorDescriptor {
	return MonitorDescriptor{c.word(), [3]string{c.text(), c.text(), c.text()}, c.word()}
}

func (c *cursor) idPairs() [][2]uint32 {
	var pairs [][2]uint32
	for range c.word() {
		pairs = append(pairs, [2]uint32{uint32(c.word()), c.long()})
	}
	return pairs
}

func (c *cursor) monitorCapture(ecu uint32, index int, b *limits) Capture {
	a := Capture{Index: index, Name: c.text(), Time: c.timestamp(), Text: c.text()}
	s := System{ECU: ecu}
	a.Flags = c.recordingBody(&s, b)
	a.Systems = []System{s}
	f := &FuelMonitor{Number: c.long(), First: c.monitorDescriptor()}
	for i := range f.Series {
		n := int(c.word())
		check(n <= len(*c)/8 && n <= b.samples, "invalid fuel series size")
		b.samples -= n
		f.Series[i] = make([]FuelValue, n)
		for j := range f.Series[i] {
			f.Series[i][j] = FuelValue(binary.LittleEndian.Uint64(c.take(8)))
		}
	}
	f.Second = c.monitorDescriptor()
	f.Values = c.summaryWords()
	f.Pairs = c.idPairs()
	f.Words = c.ids()
	copy(f.Final[:], c.take(8))
	a.Fuel = f
	return a
}

type ScopeCapture struct {
	Word        uint16        `json:"word"`
	Number      uint32        `json:"number"`
	Labels      []ScopeLabel  `json:"labels"`
	Descriptors []string      `json:"descriptor_rows_hex"`
	Settings    [][5]uint32   `json:"settings_rows"`
	Values      [5]uint32     `json:"settings_values"`
	Details     []ScopeDetail `json:"details"`
	Ranges      [4]ScopeRange `json:"channel_graph_ranges"`
}

type ScopeLabel struct {
	Number uint32 `json:"number"`
	Name   string `json:"text"`
}
type ScopeDetail struct {
	Number  uint32      `json:"number"`
	Name    string      `json:"text"`
	Text    string      `json:"second_text"`
	Word    uint16      `json:"word"`
	First   []uint16    `json:"first_words"`
	Second  []uint16    `json:"second_words"`
	Pairs   [][2]uint32 `json:"pairs"`
	Buffers [3]Extent   `json:"buffers"`
}

type Extent struct {
	Offset int `json:"file_offset"`
	Length int `json:"byte_length"`
}

type ScopeRange struct {
	Channel    int    `json:"channel"`
	Value      uint32 `json:"stored_value"`
	Preference int    `json:"matching_preference_code,omitempty"`
	Item       int    `json:"matching_catalog_item_key,omitempty"`
	Minimum    int    `json:"graph_minimum,omitempty"`
	Maximum    int    `json:"graph_maximum,omitempty"`
	Unit       string `json:"graph_unit,omitempty"`
}

// The graph range is a viewer preference. Sample conversion comes from
// the stored channel definition, even if its range setting is unknown.
func scopeRange(channel int, value uint32) ScopeRange {
	r := ScopeRange{Channel: channel, Value: value}
	for i, v := range [...]uint32{20, 50, 100, 200, 500, 1000, 2000, 5000, 10000, 20000} {
		if v != value {
			continue
		}
		r.Preference = 11 - i
		r.Item = 4*r.Preference + channel
		r.Maximum, r.Unit = int(v)*10, "mV"
		if v >= 1000 {
			r.Maximum, r.Unit = int(v)/100, "V"
		}
		r.Minimum = -r.Maximum
		break
	}
	return r
}

func (c *cursor) scopeCapture(ecu uint32, index, end int, b *limits) Capture {
	scope := &ScopeCapture{Word: c.word()}
	a := Capture{Index: index, Name: c.text(), Time: c.timestamp(), Text: c.text(), Scope: scope, Systems: []System{}}
	scope.Number = c.long()
	for range c.word() {
		scope.Labels = append(scope.Labels, ScopeLabel{c.long(), c.text()})
	}
	for range c.word() {
		scope.Descriptors = append(scope.Descriptors, hex.EncodeToString(c.take(88)))
	}
	for range c.word() {
		scope.Settings = append(scope.Settings, c.summaryWords())
	}
	scope.Values = c.summaryWords()
	for i := range int(c.word()) {
		d := ScopeDetail{Number: c.long(), Name: c.text(), Text: c.text(), Word: c.word(), First: c.ids()}
		peek := *c
		for j := range d.Buffers {
			size := int(peek.long())
			d.Buffers[j] = Extent{end - len(peek), size}
			peek.take(size)
		}
		s := System{Index: i, ECU: ecu}
		s.readBuffers(c, b)
		a.Systems = append(a.Systems, s)
		d.Second = c.ids()
		d.Pairs = c.idPairs()
		scope.Details = append(scope.Details, d)
	}
	for j := range scope.Ranges {
		scope.Ranges[j] = scopeRange(j+1, c.long())
	}
	return a
}

func (a Capture) RecordedAt() string { return recordedAt(a.Time) }
