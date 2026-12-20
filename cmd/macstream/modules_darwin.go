package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"macstream/internal/wican"
)

// moduleField is one catalog field row from tundra_modules.json.
type moduleField struct {
	Label, DID, Unit string
	Bits             []int // first and last bit in the installer's numbering: bit 0 is the top bit of the first data byte
	Kind             int   // Techstream display kind: 1 state, 2 number, 3 hex, 4 text, 13 number with end labels
	States           [][2]any
	Scale            []int64 // multiplier, divisor, offset; absent means 1, 1, 0
	Dec              *int    // decimal places, known only for fields fitted to Techstream's own formatter output
	Sign             int     // 0 unsigned, 1 two's complement, 3 sign and magnitude
	Range            []int64 // kind 13: raw values at or below the first and at or above the second show the end labels
}

type catalogModule struct {
	Category   int
	Name, File string
	Fields     []moduleField
	Groups     []struct {
		Name    string
		Members []struct{ F int } // F indexes Fields
	}
}

// moduleRead is the last read from the Modules page. Rows fill in as each identifier answers.
type moduleRead struct {
	Category       int
	Time           string
	Done, Total    int // identifiers read so far, and in this read
	Replies, Short int // positive identifiers and fields whose bit ranges exceed a reply
	Rows           []moduleReading
	Status, Error  string `json:",omitempty"`
	Note           string `json:",omitempty"` // the outcome of a Customize change made after the read
	Route          string `json:",omitempty"` // where a searched module answered
}

// moduleReading is one field's value; Field indexes the module's fields in tundra_modules.json.
type moduleReading struct {
	Field         int
	Value, Status string
}

// liveModules names the modules whose address on the owner's truck is known.
var liveModules = map[string]wican.SignalECU{
	"Main Body": wican.MainBodyECU, "Engine": wican.EngineECU, "Air Conditioner": wican.AirConditionerECU,
}

// moduleSearch is for a module whose address on the truck is not known yet: MacStream asks each route in turn for an
// identifier that module defines, and uses the first route whose positive reply is long enough for that record.
// With no probe it asks for the first identifier being read; with one route it reads there without asking first.
type moduleSearch struct {
	probe  uint16
	length int
	routes []wican.Route
}

// candidates lists, by part number prefix from the December 4 scan, where the module could answer. Where two modules
// share a prefix each tries its likelier address first; the route the read used is shown with the result.
func candidates(routes ...wican.Route) moduleSearch { return moduleSearch{routes: routes} }

var searchModules = map[string]moduleSearch{
	// 0x2021 holds the five transmitter slots' wheel positions, one byte each. 0x750/A7 is the target older Toyota
	// tire pressure receivers use; the rest are the addresses that answered the December 4 scan but are unidentified.
	"Tire Pressure Monitor": {probe: 0x2021, length: 5, routes: []wican.Route{
		{Gateway: true, Target: 0xA7}, {Gateway: true, Target: 0x6C}, {Gateway: true, Target: 0x2A},
		{Gateway: true, Target: 0x1E}, {Gateway: true, Target: 0x70}, {Gateway: true, Target: 0xAE},
		{Gateway: true, Target: 0xE9}, {Gateway: true, Target: 0x6B}, {Gateway: true, Target: 0x79},
		{Gateway: true, Target: 0x7A}, {Gateway: true, Target: 0x7C},
		{Request: 0x726}, {Request: 0x790}, {Request: 0x791}, {Request: 0x7B3}, {Request: 0x7D0},
	}},
	// 0x2290 is the camera system support record (PVM, MTM, BGM bits in its second byte). The December 4 scan saw
	// software 8679F at gateway target 7B, the panoramic view candidate, and a forward camera candidate at 6D.
	"Circumference Monitoring Camera Control Module": {probe: 0x2290, length: 2, routes: []wican.Route{
		{Gateway: true, Target: 0x7B}, {Gateway: true, Target: 0x6D},
	}},
	"Brake/EPB":                candidates(address(0x7B0)),
	"EMPS":                     candidates(address(0x7A1)),
	"Combination Meter":        candidates(address(0x7C0)),
	"SRS Airbag":               candidates(address(0x780)),
	"Four Wheel Drive":         candidates(address(0x701), address(0x741)),
	"Blind Spot Monitor \"A\"": candidates(gateway(0x41), gateway(0x42)),
	"Blind Spot Monitor \"B\"": candidates(gateway(0x42), gateway(0x41)),
	"Power Distribution Box":   candidates(gateway(0x4A), gateway(0x4D)),
	"Power Integration No.1":   candidates(gateway(0x4D), gateway(0x4A)),
	"Central Gateway":          candidates(gateway(0x5F)),
	"Clearance Warning":        candidates(gateway(0x67)),
	"Front Recognition Camera": candidates(gateway(0x6D)),
	"Front Radar Sensor":       candidates(gateway(0x0F)),
	"Smart Key":                candidates(gateway(0xB5)),
	"Telematics":               candidates(gateway(0xC7)),
}

// readableModules names every catalog module MacStream can read on the truck, for the Modules page.
func readableModules() []string {
	var names []string
	for name := range liveModules {
		names = append(names, name)
	}
	for name := range searchModules {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// foundRoutes remembers where each searched module answered. Only the main loop touches it.
var foundRoutes = map[string]wican.Route{}

var loadModules = sync.OnceValue(func() map[int]catalogModule {
	var catalog struct{ Modules []catalogModule }
	if err := json.Unmarshal([]byte(tundraModules), &catalog); err != nil {
		panic(err)
	}
	modules := make(map[int]catalogModule, len(catalog.Modules))
	for _, m := range catalog.Modules {
		modules[m.Category] = m
	}
	return modules
})

// readModule reads each identifier behind the chosen fields once, in list order, and decodes every chosen field
// from its reply. Without a WiCAN client it replays the Signal Map samples, so Try Demo shows the captured values.
func readModule(bus *wican.Client, category int, fields []int, samples []signalEntry, progress func(moduleRead)) moduleRead {
	module, ok := loadModules()[category]
	read := moduleRead{Category: category, Time: time.Now().Format(time.RFC3339)}
	ecu, live := liveModules[module.Name]
	search, searched := searchModules[module.Name]
	if !ok || !live && !searched {
		read.Error = "MacStream has no confirmed read path for this module yet."
		return read
	}
	readID := func(id uint16) ([]byte, error) { return bus.ReadDataID(ecu, id) }
	byDID := map[string][]int{}
	var order []string
	for _, index := range fields {
		if index < 0 || index >= len(module.Fields) || module.Fields[index].DID == "" {
			continue
		}
		did := module.Fields[index].DID
		if byDID[did] == nil {
			order = append(order, did)
		}
		byDID[did] = append(byDID[did], index)
	}
	if searched && bus != nil {
		probe, length := search.probe, search.length
		if probe == 0 && len(order) > 0 {
			id, _ := strconv.ParseUint(strings.TrimPrefix(order[0], "0x"), 16, 16)
			probe, length = uint16(id), 1
		}
		route, found := foundRoutes[module.Name]
		if !found && len(search.routes) == 1 {
			route, found = search.routes[0], true
		}
		for i := 0; !found && i < len(search.routes); i++ {
			route = search.routes[i]
			read.Status = fmt.Sprintf("Looking for %s at %s (%d of %d)…", module.Name, route, i+1, len(search.routes))
			if progress != nil {
				progress(read)
			}
			data, err := bus.ReadRouteDataID(route, probe)
			found = err == nil && len(data) >= length
		}
		read.Status = ""
		if !found {
			read.Error = fmt.Sprintf("%s did not answer identifier 0x%04X at any of the %d addresses MacStream tried.",
				module.Name, probe, len(search.routes))
			return read
		}
		foundRoutes[module.Name], read.Route = route, route.String()
		readID = func(id uint16) ([]byte, error) { return bus.ReadRouteDataID(route, id) }
	}
	read.Total = len(order)
	for _, did := range order {
		id, err := strconv.ParseUint(strings.TrimPrefix(did, "0x"), 16, 16)
		var data []byte
		switch {
		case err != nil:
		case bus != nil && category == 449 && lightingValueCount(uint16(id)) > 0:
			data, err = readLighting(bus, uint16(id))
		case bus != nil:
			data, err = readID(uint16(id))
		default:
			data, err = demoSample(samples, module.Name, did)
		}
		response, _ := readStatus(data, err)
		if err == nil && len(data) > 0 {
			read.Replies++
		}
		for _, index := range byDID[did] {
			status := response
			value := ""
			if err == nil {
				f := module.Fields[index]
				value = decodeField(f, data)
				if len(data) == 0 || len(f.Bits) == 2 && f.Bits[1]/8 >= len(data) {
					status = "SHORT REPLY"
					read.Short++
				}
			}
			read.Rows = append(read.Rows, moduleReading{Field: index, Value: value, Status: status})
		}
		read.Done++
		if progress != nil {
			progress(read)
		}
	}
	return read
}

func demoSample(samples []signalEntry, module, did string) ([]byte, error) {
	for _, s := range samples {
		if s.ECU == module && strings.EqualFold(s.ID, did) {
			return hex.DecodeString(s.Sample)
		}
	}
	return nil, errNoDemoSample
}

var errNoDemoSample = fmt.Errorf("no captured sample for this identifier")

// decodeField extracts and formats a field the way Techstream's playback reader does: state labels, text, hex, and
// numbers for the fields whose decimal places are known. Other numbers stay raw, since a misplaced point would mislead.
func decodeField(f moduleField, data []byte) string {
	if len(f.Bits) != 2 || f.Bits[1] < f.Bits[0] {
		return "No bit range in the catalog"
	}
	first, last := f.Bits[0], f.Bits[1]
	if last/8 >= len(data) {
		return fmt.Sprintf("Reply too short (%d bytes)", len(data))
	}
	covered := data[first/8 : last/8+1]
	if f.Kind == 4 {
		text, _, _ := bytes.Cut(covered, []byte{0})
		return strconv.QuoteToASCII(string(text))
	}
	if len(covered) > 4 {
		return "Raw bytes " + fmt.Sprintf("% X", covered)
	}
	var word uint64
	for _, b := range covered {
		word = word<<8 | uint64(b)
	}
	width := last - first + 1
	value := word >> (7 - last%8) & (1<<width - 1)
	if f.Kind == 3 {
		return fmt.Sprintf("0x%0*X", (width+3)/4, value)
	}
	m, d, o := int64(1), int64(1), int64(0)
	if len(f.Scale) == 3 {
		m, d, o = f.Scale[0], f.Scale[1], f.Scale[2]
	}
	if f.Kind == 13 && len(f.Range) == 2 {
		low, high, v := f.Range[0], f.Range[1], int64(value)
		if f.Sign == 1 || f.Sign == 3 {
			v, low, high = scaled(uint64(v), width, f.Sign, 1, 1, 0), scaled(uint64(low), width, f.Sign, 1, 1, 0), scaled(uint64(high), width, f.Sign, 1, 1, 0)
		}
		if v <= low {
			return stateLabel(f, 0, value)
		} else if v >= high {
			return stateLabel(f, 1, value)
		}
	}
	if (f.Kind == 2 || f.Kind == 13) && f.Dec != nil {
		text := decimalText(scaled(value, width, f.Sign, m, d, o), *f.Dec)
		if f.Unit != "" {
			text += " " + f.Unit
		}
		return text
	}
	if f.Kind == 1 {
		return stateLabel(f, scaled(value, width, f.Sign, m, d, o), value)
	}
	return stateLabel(f, int64(value), value)
}

func stateLabel(f moduleField, code int64, raw uint64) string {
	for _, state := range f.States {
		if c, ok := state[0].(float64); ok && int64(c) == code {
			return fmt.Sprint(state[1])
		}
	}
	return fmt.Sprintf("Raw %d", raw)
}

// scaled applies a field's sign mode and coefficients as Techstream does, truncating the division toward zero and
// wrapping the result to 32 bits.
func scaled(raw uint64, width, sign int, multiplier, divisor, offset int64) int64 {
	v := int64(raw & 0xFFFFFFFF)
	if signBit := int64(1) << (width - 1); v&signBit != 0 {
		switch sign {
		case 1:
			v = v&(signBit-1) - signBit
		case 3:
			v = -(v & (signBit - 1))
		}
	}
	p := v * multiplier
	if divisor != 0 && divisor != 1 {
		q := abs(p) / abs(divisor)
		if (p < 0) != (divisor < 0) {
			q = -q
		}
		p = q
	}
	return int64(int32(uint32(p + offset)))
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

func decimalText(value int64, places int) string {
	if places == 0 {
		return strconv.FormatInt(value, 10)
	}
	sign, pow := "", int64(1)
	for range places {
		pow *= 10
	}
	if value < 0 {
		sign = "-"
	}
	return fmt.Sprintf("%s%d.%0*d", sign, abs(value)/pow, places, abs(value)%pow)
}
