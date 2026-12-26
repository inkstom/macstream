// Package tse reads saved Techstream recordings offline. It has no adapter dependency.
package tse

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

const MaxSize = 64 << 20

type Event struct {
	Errors     []ErrorReport      `json:"error_reports,omitempty"`
	Behaviors  []BehaviorReport   `json:"behavior_history,omitempty"`
	Type       uint32             `json:"event_type"`
	Faults     []FaultReport      `json:"fault_reports,omitempty"`
	CAN        []CANReport        `json:"can_bus,omitempty"`
	Operations []OperationHistory `json:"operation_history,omitempty"`
	TimeStamps []TimeStamp        `json:"time_stamps,omitempty"`
	Health     []HealthReport     `json:"health_checks"`
	Owners     []uint32           `json:"directory_ecus,omitempty"`
	Revision   uint16             `json:"revision"`
	Selector   *Selector          `json:"profile,omitempty"`
	Captures   []Capture          `json:"captures"`
}

func (e *Event) HasContent() bool {
	return len(e.Captures)+len(e.Health)+len(e.TimeStamps)+len(e.CAN)+len(e.Operations)+len(e.Faults)+len(e.Errors)+len(e.Behaviors) > 0
}

type Selector struct {
	Index   uint16 `json:"selector_index"`
	ModelID uint16 `json:"model_id"`
}

type Capture struct {
	Name           string        `json:"text,omitempty"`
	Text           string        `json:"second_text,omitempty"`
	Fuel           *FuelMonitor  `json:"fuel_monitor,omitempty"`
	Scope          *ScopeCapture `json:"oscilloscope,omitempty"`
	Time           [8]uint16     `json:"time_words"`
	Test           *RecordedTest `json:"recorded_test,omitempty"`
	Kind           string        `json:"kind"`
	Index          int           `json:"capture_index"`
	DirectoryIndex *int          `json:"directory_index,omitempty"`
	Flags          []Marker      `json:"flags,omitempty"`
	Systems        []System      `json:"systems"`
}

type Marker struct {
	Tick uint32 `json:"marker_word"`
	Memo string `json:"memo"`
}

type System struct {
	Index        int         `json:"system_index"`
	ECU          uint32      `json:"ecu_id"`
	Group        string      `json:"saved_group"`
	Alphabetical *bool       `json:"alphabetical"`
	DisplayIDs   []uint16    `json:"display_ids,omitempty"`
	Selection    []uint16    `json:"saved_selection"`
	Hidden       []uint16    `json:"hidden,omitempty"`
	Help         [][2]uint32 `json:"saved_help_pairs"`
	Signals      []Signal    `json:"signals"`
}

// Stop at the first invalid field, including inside a nested length-delimited block.
// Only format errors are caught at the API boundary. Programming errors propagate.
type formatError string

func check(ok bool, message string) {
	if !ok {
		panic(formatError(message))
	}
}

type cursor []byte

func (c *cursor) take(n int) []byte {
	check(n >= 0 && n <= len(*c), "truncated record")
	b := (*c)[:n]
	*c = (*c)[n:]
	return b
}
func (c *cursor) word() uint16  { return binary.LittleEndian.Uint16(c.take(2)) }
func (c *cursor) long() uint32  { return binary.LittleEndian.Uint32(c.take(4)) }
func (c *cursor) block() cursor { return c.take(int(c.long())) }
func (c *cursor) text() string {
	b := bytes.TrimRight(c.take(int(c.word())), "\x00")
	return strings.ToValidUTF8(string(b), "�")
}
func (c *cursor) ids() []uint16 {
	n := int(c.word())
	check(n <= len(*c)/2, "truncated selection")
	ids := make([]uint16, n)
	for i := range ids {
		ids[i] = c.word()
	}
	return ids
}
func (c *cursor) tag() string { return string(bytes.TrimRight(c.take(12), "\x00")) }
func (c *cursor) entries(names, suffix string) map[string]int {
	out := map[string]int{}
	for _, key := range strings.Fields(names) {
		check(c.tag() == key+suffix, "unexpected event directory tag")
		out[key] = int(c.long())
	}
	return out
}
func (c *cursor) header(id uint32, version uint16) {
	check(c.long() == 0xffffffff && c.long() == id && c.word() == version, "unsupported section header")
}
func (c *cursor) done() { check(len(*c) == 0, "unexpected trailing data") }

type module struct {
	id      uint32
	offsets map[string]int
}
type limits struct{ samples, signals, systems, text int }

// Read loads a single local event without accepting an unbounded stream.
func Read(r io.Reader) (*Event, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

func Parse(data []byte) (event *Event, err error) {
	var context = "directory"
	defer func() {
		if v := recover(); v != nil {
			if reason, ok := v.(formatError); ok {
				event = nil
				err = fmt.Errorf("TSE %s: %s", context, reason)
			} else {
				panic(v)
			}
		}
	}()
	check(len(data) <= MaxSize, "event exceeds 64 MiB")
	c := cursor(data)
	h := c.take(26)
	check(string(h[:8]) == "\x9aS\xdb\x12TSE\x00", "invalid signature")
	event = &Event{Type: binary.LittleEndian.Uint32(h[8:]), Revision: binary.LittleEndian.Uint16(h[12:]), Captures: []Capture{}}
	trailing := map[uint16]string{0x102a: "MktMonRam ErrRep", 0x102b: "MktMonRam TMRRep ErrRep", 0x102c: "MktMonRam MktMonRamSSR TMRRep ErrRep"}[event.Revision]
	check(trailing != "", "unsupported directory revision")
	c.text()
	c.text()
	shared := c.entries("IniCarInfo ConfCarInfo MultiPID FuncName HealthCheck TimeStamp ROBCommon MILMessage CanBus DualData DDRData OpeFFD ImgFFD ECUInfo", "")
	var modules []module
	for range c.word() {
		tag := c.tag()
		check(len(tag) == 11 && strings.HasPrefix(tag, "EcuData"), "invalid ECU tag")
		suffix := tag[7:]
		id, e := strconv.ParseUint(suffix, 10, 16)
		check(e == nil, "invalid ECU number")
		event.Owners = append(event.Owners, uint32(id))
		c.long()
		offsets := c.entries("DataList DTCMon DTCP5 ATest ATestD DrvRec SysChk FuelCon OpeHis ROB Oscillo ABSHis ICSHis AFO2Sn PSDHis PreFFD OpeInope", suffix)
		modules = append(modules, module{uint32(id), offsets})
	}
	tail := c.entries(trailing, "")
	flags := c.take(80)
	floor := len(data) - len(c)
	section := func(start, end int) cursor {
		check(floor <= start && start <= end && end <= len(data), "invalid section offsets")
		return data[start:end]
	}
	if flags[0]&0x80 != 0 {
		context = "vehicle selector"
		v := section(shared["IniCarInfo"], shared["ConfCarInfo"])
		v.header(0xffffff01, 0x1000)
		v.text()
		for _, width := range []int{8, 2, 2} {
			for range v.word() {
				v.take(width)
				v.text()
			}
		}
		event.Selector = &Selector{v.word(), v.word()}
		v.take(80)
		v.done()
	}
	context = "ErrRep"
	errors := section(tail["ErrRep"], len(data))
	if flags[0]&1 != 0 {
		event.Errors = errorReports(errors, len(data))
	} else {
		errors.done()
	}
	context = "ROBCommon"
	common := section(shared["ROBCommon"], shared["MILMessage"])
	if flags[2]&0x80 != 0 {
		common.header(0xffffff15, 0x1007)
		for i := range int(common.word()) {
			event.Behaviors = append(event.Behaviors, common.behaviorReport(0, nil, i))
		}
		common.take(80)
	}
	common.done()
	context = "HealthCheck"
	reports := section(shared["HealthCheck"], shared["TimeStamp"])
	if flags[0]&0x40 != 0 {
		event.Health = healthChecks(reports, event.Owners)
	} else {
		reports.done()
	}
	context = "TimeStamp"
	stamps := section(shared["TimeStamp"], shared["ROBCommon"])
	if flags[1]&2 != 0 {
		event.TimeStamps = timeStamps(stamps)
	} else {
		stamps.done()
	}
	budget := limits{samples: 1000000, signals: 65536, systems: 4096}
	context = "CanBus"
	bus := section(shared["CanBus"], shared["DualData"])
	if flags[2]&0x20 != 0 {
		event.CAN = canReports(bus)
	} else {
		bus.done()
	}
	context = "DualData"
	d := section(shared["DualData"], shared["DDRData"])
	if flags[2]&4 != 0 {
		d.header(0xffffff19, 0x1027)
		for i := range int(d.word()) {
			context = fmt.Sprintf("DualData capture %d", i)
			event.Captures = append(event.Captures, d.dual(i, &budget))
		}
	}
	d.done()
	for _, kind := range []struct {
		name, end string
		flagByte  int
		flag      byte
		version   uint16
		id        uint32
	}{
		{"DTCMon", "DTCP5", 0, 4, 0x100c, 0xffffff06},
		{"DTCP5", "ATest", 3, 8, 0x1027, 0xffffff26},
		{"PreFFD", "OpeInope", 4, 0x40, 0x1027, 0xffffff31},
		{"ROB", "Oscillo", 2, 0xc0, 0x1007, 0xffffff14},
		{"FuelCon", "OpeHis", 1, 4, 0x1021, 0xffffff11},
		{"Oscillo", "ABSHis", 2, 2, 0x1027, 0xffffff20},
		{"OpeHis", "ROB", 1, 1, 0x1004, 0xffffff13},
		{"DataList", "DTCMon", 0, 0x10, 0x1021, 0xffffff05},
		{"DrvRec", "SysChk", 0, 8, 0x1021, 0xffffff08},
		{"ATest", "ATestD", 0, 2, 0x1021, 0xffffff07},
		{"ATestD", "DrvRec", 2, 1, 0x1027, 0xffffff21},
	} {
		previous := floor
		if kind.name == "ROB" {
			previous = shared["MILMessage"]
		}
		for j, m := range modules {
			context = fmt.Sprintf("%s ECU %04d", kind.name, m.id)
			start, end := m.offsets[kind.name], m.offsets[kind.end]
			check(start >= previous, "overlapping module sections")
			previous = end
			r := section(start, end)
			if flags[kind.flagByte]&kind.flag != 0 {
				// The synthetic Health Check writer leaves only a revision and zero count here.
				if kind.name == "DataList" && flags[0]&0x40 != 0 && bytes.Equal(r, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0x21, 0x10, 0, 0}) {
					continue
				}
				r.header(kind.id, kind.version)
				for i := range int(r.word()) {
					if kind.name == "DTCMon" || kind.name == "DTCP5" || kind.name == "PreFFD" {
						event.Faults = append(event.Faults, r.faultReport(kind.name, event.Type, m.id, j, i))
						continue
					}
					if kind.name == "ROB" {
						event.Behaviors = append(event.Behaviors, r.behaviorReport(m.id, &j, i))
						continue
					}
					if kind.name == "OpeHis" {
						event.Operations = append(event.Operations, r.operationHistory(m.id, j, i))
						continue
					}
					var capture Capture
					switch kind.name {
					case "FuelCon":
						capture = r.monitorCapture(m.id, i, &budget)
					case "Oscillo":
						capture = r.scopeCapture(m.id, i, end, &budget)
					case "ATestD":
						capture = r.dual(i, &budget)
					default:
						capture.Index = i
						s := System{ECU: m.id}
						capture.Time = r.metadata()
						capture.Flags = r.recordingBody(&s, &budget)
						capture.Systems = []System{s}
					}
					capture.Kind = kind.name
					capture.DirectoryIndex = &j
					if kind.name == "ATest" || kind.name == "ATestD" {
						capture.Test = r.recordedTest()
						capture.Test.adjust(&capture.Systems[0])
					}
					if kind.name != "ATestD" && kind.name != "Oscillo" {
						r.take(80)
					}
					event.Captures = append(event.Captures, capture)
				}
			}
			r.done()
		}
	}
	return event, nil
}

func (c *cursor) recordingBody(s *System, budget *limits) []Marker {
	s.readBuffers(c, budget)
	c.long()
	flags := c.markers()
	c.options(s)
	c.group(s)
	c.take(84*int(c.word()) + 90)
	return flags
}

func (c *cursor) metadata() [8]uint16 {
	c.skipTexts(1)
	stamp := c.timestamp()
	c.skipTexts(1)
	return stamp
}
func (c *cursor) markers() []Marker {
	var flags []Marker
	for range c.word() {
		flags = append(flags, Marker{c.long(), c.text()})
	}
	return flags
}
func (c *cursor) options(s *System) {
	s.Hidden = c.ids()
	first := make(map[uint16]int)
	for i := range int(c.word()) {
		item, help := c.word(), c.long()
		s.Help = append(s.Help, [2]uint32{uint32(item), help})
		if _, ok := first[item]; !ok {
			first[item] = i
		}
	}
	for i := range s.Signals {
		sig := &s.Signals[i]
		if j, ok := first[sig.Item]; ok {
			sig.HelpEntry = &j
			sig.HelpID = &s.Help[j][1]
		}
	}
}
func (c *cursor) group(s *System) {
	s.Group = c.text()
	if sort := c.word(); sort < 2 {
		alpha := sort == 1
		s.Alphabetical = &alpha
	}
	s.Selection = c.ids()
	s.DisplayIDs = append([]uint16(nil), s.Selection...)
	if s.ECU == 546 && slices.Contains(s.Selection, 337) {
		s.DisplayIDs = append(s.DisplayIDs, 335, 336)
	}
}
func (c *cursor) dual(index int, b *limits) Capture {
	a := Capture{Kind: "DualData", Index: index}
	c.word()
	a.Time = c.metadata()
	c.long()
	a.Flags = c.markers()
	c.take(88 * int(c.word()))
	c.take(20*int(c.word()) + 20)
	for i := range int(c.word()) {
		s := System{Index: i, ECU: c.long()}
		c.text()
		c.group(&s)
		s.readBuffers(c, b)
		c.options(&s)
		a.Systems = append(a.Systems, s)
	}
	check(len(a.Systems) > 0, "missing dual systems")
	return a
}
