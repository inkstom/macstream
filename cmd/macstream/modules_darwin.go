package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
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
	Category int
	Name     string
	Fields   []moduleField
}

// moduleRead is the last read from the Modules page. Rows fill in as each identifier answers.
type moduleRead struct {
	Category      int
	Time          string
	Done, Total   int // identifiers read so far, and in this read
	Rows          []moduleReading
	Status, Error string `json:",omitempty"`
	Route         string `json:",omitempty"` // where a searched module answered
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
type moduleSearch struct {
	probe  uint16
	length int
	routes []wican.Route
}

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
	if searched && bus != nil {
		route, found := foundRoutes[module.Name]
		for i := 0; !found && i < len(search.routes); i++ {
			route = search.routes[i]
			read.Status = fmt.Sprintf("Looking for %s at %s (%d of %d)…", module.Name, route, i+1, len(search.routes))
			if progress != nil {
				progress(read)
			}
			data, err := bus.ReadRouteDataID(route, search.probe)
			found = err == nil && len(data) >= search.length
		}
		read.Status = ""
		if !found {
			read.Error = fmt.Sprintf("%s did not answer identifier 0x%04X at any of the %d addresses MacStream tried.",
				module.Name, search.probe, len(search.routes))
			return read
		}
		foundRoutes[module.Name], read.Route = route, route.String()
		readID = func(id uint16) ([]byte, error) { return bus.ReadRouteDataID(route, id) }
	}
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
	read.Total = len(order)
	for _, did := range order {
		id, err := strconv.ParseUint(strings.TrimPrefix(did, "0x"), 16, 16)
		var data []byte
		switch {
		case err != nil:
		case bus != nil:
			data, err = readID(uint16(id))
		default:
			data, err = demoSample(samples, module.Name, did)
		}
		status, _ := readStatus(data, err)
		for _, index := range byDID[did] {
			value := ""
			if err == nil {
				value = decodeField(module.Fields[index], data)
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
