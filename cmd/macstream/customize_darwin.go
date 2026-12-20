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

// Restrict restore to three whole-byte Main Body lighting preferences.
func lightingValueCount(id uint16) int {
	switch id {
	case 0x221B, 0x2275:
		return 2
	case 0x2276:
		return 4
	}
	return 0
}

func readLighting(bus *wican.Client, id uint16) ([]byte, error) {
	count := lightingValueCount(id)
	if count == 0 {
		return nil, errors.New("not a supported lighting preference")
	}
	data, err := bus.ReadCustomizeRecord(id)
	if err != nil {
		return nil, err
	}
	if len(data) != 1 || int(data[0]) >= count {
		return nil, fmt.Errorf("unexpected lighting record for 0x%04X", id)
	}
	return data, nil
}

func (f moduleField) lightingCode(label string) (byte, bool) {
	id, err := strconv.ParseUint(strings.TrimPrefix(f.DID, "0x"), 16, 16)
	code, known := stateCode(f, label)
	return code, err == nil && known && int(code) < lightingValueCount(uint16(id))
}

func (s *viewState) rememberLighting() {
	read := s.ModuleRead
	if !s.Connected || !s.WiCAN || s.Demo || read == nil || read.Category != 449 {
		return
	}
	module := loadModules()[449]
	for _, row := range read.Rows {
		if row.Status != "READ OK" || s.LightingBaseline[row.Field] != "" {
			continue
		}
		f := module.Fields[row.Field]
		if _, valid := f.lightingCode(row.Value); !valid {
			continue
		}
		if s.LightingBaseline == nil {
			s.LightingBaseline = make(map[int]string)
		}
		s.LightingBaseline[row.Field] = row.Value
	}
}

// Bind the sheet to the displayed read. Restore resolves the original choice here, never from a UI-supplied code.
func (s *viewState) confirmedSetting(a action) (index int, code int64, confirmed bool) {
	read := s.ModuleRead
	index, err := strconv.Atoi(a.path)
	if s.Profile != "tundra" || !s.Connected || !s.WiCAN || s.Demo || s.Busy || s.ActiveTest != nil && s.ActiveTest.Running ||
		read == nil || a.driver != strconv.Itoa(read.Category) || err != nil || a.port == "" {
		return 0, 0, false
	}
	for _, row := range read.Rows {
		if row.Field != index || row.Status != "READ OK" || row.Value != a.port {
			continue
		}
		f := loadModules()[read.Category].Fields[index]
		if a.name == "customize-restore" {
			original := s.LightingBaseline[index]
			if read.Category != 449 || original == "" || original != a.address || original == row.Value {
				return 0, 0, false
			}
			code, ok := f.lightingCode(original)
			return index, int64(code), ok
		}
		if _, lighting := f.lightingCode(row.Value); read.Category == 449 && lighting && s.LightingBaseline[index] == "" {
			return 0, 0, false
		}
		code, err = strconv.ParseInt(a.address, 10, 64)
		if a.name == "customize-write" && err == nil && code >= 0 {
			for _, choice := range f.States {
				if choice[0] == float64(code) && choice[1] != row.Value {
					return index, code, true
				}
			}
		}
	}
	return 0, 0, false
}

// Require exact-length live PID replies. Session.EngineOff permits an unavailable RPM.
func checkSettingConditions(session diag.Session) error {
	speed, err := session.Bus.Request(session.Address, 1, 0x0D)
	if err != nil || len(speed) != 3 || speed[0] != 0x41 || speed[1] != 0x0D {
		return errors.New("could not verify vehicle speed")
	}
	if speed[2] != 0 {
		return fmt.Errorf("the truck reads %d km/h; change settings only while it is stopped", speed[2])
	}
	rpm, err := session.Bus.Request(session.Address, 1, 0x0C)
	if err != nil || len(rpm) != 4 || rpm[0] != 0x41 || rpm[1] != 0x0C {
		return errors.New("could not verify engine speed")
	}
	if rpm[2] != 0 || rpm[3] != 0 {
		return diag.ErrEngineRunning
	}
	return nil
}

// writeSetting changes one Customize setting: it reads the record, changes only that field's bits to the chosen
// state, writes the record back in the extended session and reads it again. It requires a stop and zero RPM.
// It returns the record as read back, so the page can show every field in it as the truck now reports it.
func writeSetting(session diag.Session, bus *wican.Client, category, index int, code int64, expected string) ([]byte, string, error) {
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
	if err := checkSettingConditions(session); err != nil {
		return nil, "", err
	}
	id, err := strconv.ParseUint(strings.TrimPrefix(f.DID, "0x"), 16, 16)
	if err != nil {
		return nil, "", err
	}
	read := func() ([]byte, error) { return bus.ReadRouteDataID(route, uint16(id)) }
	if count := lightingValueCount(uint16(id)); category == 449 && count > 0 {
		if module.Name != "Main Body" || f.Bits[0] != 0 || f.Bits[1] != 7 || code >= int64(count) || len(f.States) != count {
			return nil, "", errors.New("unsupported lighting field")
		}
		read = func() ([]byte, error) { return readLighting(bus, uint16(id)) }
	}
	current, err := read()
	if err != nil {
		return nil, "", fmt.Errorf("could not read the current record: %w", err)
	}
	if f.Bits[1]/8 >= len(current) {
		return current, "", fmt.Errorf("the record is %d bytes, too short for this setting", len(current))
	}
	if now := decodeField(f, current); now != expected || strings.HasPrefix(now, "Raw ") {
		return nil, "", errors.New("current value is unknown or has changed")
	}
	if expected == label {
		return current, label + " was already set.", nil
	}
	writeErr := bus.WriteRouteDataID(route, uint16(id), setBits(current, f.Bits[0], f.Bits[1], uint64(code)))
	// Read back even after a lost reply. Never retry an uncertain write.
	back, readErr := read()
	if readErr != nil {
		return nil, "", fmt.Errorf("could not read the setting back after the write: %w", errors.Join(writeErr, readErr))
	}
	if now := decodeField(f, back); now != label {
		if writeErr != nil {
			return back, "", fmt.Errorf("read back %s after the write attempt: %w", now, writeErr)
		}
		return back, "", fmt.Errorf("the module accepted the write but still reads %s", now)
	}
	if writeErr != nil {
		return back, "", fmt.Errorf("read back %s, but the write or session was not confirmed: %w", label, writeErr)
	}
	return back, fmt.Sprintf("%s is now %s, read back from %s.", f.Label, label, route), nil
}
