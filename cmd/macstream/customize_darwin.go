package main

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"macstream/internal/diag"
	"macstream/internal/wican"
)

// customizeFields returns the fields a module's Customize groups list: the settings the map's audit linked to exactly
// one Data List field. Only these can be changed.
func customizeFields(module catalogModule) map[int]bool {
	fields := map[int]bool{}
	for _, g := range module.Groups {
		if strings.HasPrefix(g.Name, "Customize: ") {
			for _, m := range g.Members {
				fields[m.F] = true
			}
		}
	}
	return fields
}

// moduleRoute is where a module answered or is known to answer on the truck.
func moduleRoute(name string) (wican.Route, bool) {
	if ecu, ok := liveModules[name]; ok {
		return wican.RouteOf(ecu)
	}
	if route, ok := foundRoutes[name]; ok {
		return route, true
	}
	if search, ok := searchModules[name]; ok && len(search.routes) == 1 {
		return search.routes[0], true
	}
	return wican.Route{}, false
}

// setBits returns a copy of data with the field's bits (installer numbering, bit 0 the top bit of the first byte)
// set to value; every other bit of the record is kept.
func setBits(data []byte, first, last int, value uint64) []byte {
	out := bytes.Clone(data)
	covered := out[first/8 : last/8+1]
	var word uint64
	for _, b := range covered {
		word = word<<8 | uint64(b)
	}
	shift := uint(7 - last%8)
	mask := (uint64(1)<<(last-first+1) - 1) << shift
	word = word&^mask | value<<shift&mask
	for i := len(covered) - 1; i >= 0; i-- {
		covered[i], word = byte(word), word>>8
	}
	return out
}

// writeSetting changes one Customize setting: it reads the record, changes only that field's bits to the chosen
// state, writes the record back in the extended session and reads it again. It refuses unless the truck reads 0 km/h.
// It returns the record as read back, so the page can show every field in it as the truck now reports it.
func writeSetting(session diag.Session, bus *wican.Client, category, index int, code int64) ([]byte, string, error) {
	module, ok := loadModules()[category]
	if !ok || index < 0 || index >= len(module.Fields) || !customizeFields(module)[index] {
		return nil, "", errors.New("MacStream changes only the settings in this module's Customize lists")
	}
	f := module.Fields[index]
	label := ""
	for _, state := range f.States {
		if c, ok := state[0].(float64); ok && int64(c) == code {
			label = fmt.Sprint(state[1])
		}
	}
	scaledSetting := len(f.Scale) == 3 && (f.Scale[0] != 1 || f.Scale[1] != 1 || f.Scale[2] != 0)
	if label == "" || f.Kind != 1 || len(f.Bits) != 2 || f.Sign != 0 || scaledSetting || code < 0 {
		return nil, "", errors.New("this setting has no choice MacStream can write")
	}
	route, ok := moduleRoute(module.Name)
	if !ok {
		return nil, "", fmt.Errorf("read %s first so MacStream knows where it answers", module.Name)
	}
	if speed, err := session.ReadSignal(diag.Signals[1]); err != nil {
		return nil, "", fmt.Errorf("could not read vehicle speed first: %w", err)
	} else if speed != 0 {
		return nil, "", fmt.Errorf("the truck reads %.0f km/h; change settings only while it is stopped", speed)
	}
	id, err := strconv.ParseUint(strings.TrimPrefix(f.DID, "0x"), 16, 16)
	if err != nil {
		return nil, "", err
	}
	current, err := bus.ReadRouteDataID(route, uint16(id))
	if err != nil {
		return nil, "", fmt.Errorf("could not read the current record: %w", err)
	}
	if f.Bits[1]/8 >= len(current) {
		return current, "", fmt.Errorf("the record is %d bytes, too short for this setting", len(current))
	}
	if decodeField(f, current) == label {
		return current, label + " was already set.", nil
	}
	writeErr := bus.WriteRouteDataID(route, uint16(id), setBits(current, f.Bits[0], f.Bits[1], uint64(code)))
	// A lost reply can still leave the module changed, so the read-back decides the outcome.
	back, readErr := bus.ReadRouteDataID(route, uint16(id))
	if readErr != nil {
		return nil, "", fmt.Errorf("could not read the setting back after the write: %w", errors.Join(writeErr, readErr))
	}
	if now := decodeField(f, back); now != label {
		if writeErr != nil {
			return back, "", fmt.Errorf("setting unchanged (%s): %w", now, writeErr)
		}
		return back, "", fmt.Errorf("the module accepted the write but still reads %s", now)
	}
	message := fmt.Sprintf("%s is now %s, read back from %s.", f.Label, label, route)
	if writeErr != nil {
		message += " The module did not confirm returning to the default session: " + writeErr.Error()
	}
	return back, message, nil
}
