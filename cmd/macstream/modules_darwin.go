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
	Label, DID string
	Bits       []int // first and last bit in the installer's numbering: bit 0 is the top bit of the first data byte
	Kind       int   // Techstream display kind: 1 state, 2 number, 3 hex, 4 text
	States     [][2]any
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
}

// moduleReading is one field's value; Field indexes the module's fields in tundra_modules.json.
type moduleReading struct {
	Field         int
	Value, Status string
}

// liveModules names the modules with a read transport confirmed on the owner's truck.
var liveModules = map[string]wican.SignalECU{"Main Body": wican.MainBodyECU, "Engine": wican.EngineECU}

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
	if !ok || !live {
		read.Error = "MacStream has no confirmed read path for this module yet."
		return read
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
			data, err = bus.ReadDataID(ecu, uint16(id))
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

// decodeField extracts a field's bits the way Techstream's playback reader does and shows its state label, text or
// raw value. Numbers stay raw: the map has the decimal places for only a few fields, and a misplaced point would mislead.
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
	for _, state := range f.States {
		if code, ok := state[0].(float64); ok && uint64(code) == value {
			return fmt.Sprint(state[1])
		}
	}
	return fmt.Sprintf("Raw %d", value)
}
