package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"macstream/internal/diag"
	"macstream/internal/wican"
)

// activeTest is one Techstream Active Test MacStream runs: switching one output on through InputOutputControlByIdentifier
// at the identifier of the status field Techstream shows beside the test.
type activeTest struct {
	Module   string
	Category int
	Field    int // the status field's index in the module's catalog fields
	Label    string
	DID      string
	Levels   int `json:",omitempty"` // the highest level a level test takes; 0 for an OFF/ON test
	on       byte
}

// activeTestRun is the truck test in progress or last run, as the Active Tests page shows it.
type activeTestRun struct {
	Test             int
	Running          bool
	Ends             string `json:",omitempty"` // when it stops on its own
	Status, Readback string
	Error            string `json:",omitempty"`
}

// activeTestLimit bounds every test: MacStream hands the output back after this long even if nobody presses Stop.
const activeTestLimit = 15 * time.Second

// lowRiskTests are the Techstream Active Tests MacStream offers: lamps, indicators, heaters and the front blower. Tests that move
// something (windows, roof, shades, tailgate, running boards, wipers, mirrors, dampers), sound (horn, siren, buzzers),
// unlock, or drive refrigerant, coolant or high-voltage parts are left out until the command format is proven on the truck.
var lowRiskTests = map[string][]string{
	"Main Body": {
		"Security Indicator", "Illuminated Entry System", "Key Cylinder Illumination", "Front Footwell Lights",
		"Extended Illumination 1", "Extended Illumination 2", "Exterior Illumination", "Cargo Light",
		"Headlight Relay / Light Power Supply Relay", "High Beam Headlight", "Daytime Running Light",
		"Automatic High Beam Switch Light", "Low Beam Headlight", "Rear Fog Light", "Front Fog Light",
		"Taillight / Clearance Light", "Panel Light", "Washer Nozzle Heater", "Light Control Glass Indicator",
		"Trailer Reverse Assistant Light", "Rear Welcome Light", "Outer Mirror Reverse Light",
		"Color Illumination Module*",
	},
	"Air Conditioner": {
		"Rear Defogger Relay", "Front Deicer Relay", "Steering Heater", "Mirror Heater Relay", "Ion Generator",
		"Rear Air Purifier", "Front Right Seat Heater", "Front Left Seat Heater", "Rear Right Seat Heater",
		"Rear Left Seat Heater", "Front Right Seat Blower", "Front Left Seat Blower", "Rear Right Seat Blower",
		"Rear Left Seat Blower", "Front Left Radiation Heater", "Front Right Radiation Heater",
		"Rear Left Radiation Heater", "Rear Right Radiation Heater", "Rear Right Armrest Heater",
		"Rear Left Armrest Heater", "Rear Right Ottoman Heater", "Rear Left Ottoman Heater", "Rear Center Armrest Heater",
	},
}

// loadActiveTests matches each low-risk test to its one-byte OFF/ON status field in an 0x28xx identifier.
var loadActiveTests = sync.OnceValue(func() []activeTest {
	var tests []activeTest
	for _, category := range []int{449, 450} {
		module := loadModules()[category]
		for i, f := range module.Fields {
			// The front blower takes a speed level. 0–31 is Toyota's service-manual range; the ECU refuses a level it doesn't accept.
			if category == 450 && f.DID == "0x2801" && f.Label == "Blower Level" && f.Kind == 2 &&
				(len(tests) == 0 || tests[len(tests)-1].DID != f.DID) {
				tests = append(tests, activeTest{Module: module.Name, Category: category, Field: i, Label: f.Label, DID: f.DID, Levels: 31})
				continue
			}
			if !lowRisk(module.Name, f.Label) || !strings.HasPrefix(f.DID, "0x28") || f.Kind != 1 ||
				len(f.Bits) != 2 || f.Bits[0] != 0 || f.Bits[1] != 7 || len(f.States) != 2 {
				continue
			}
			on, ok := stateCode(f, "ON")
			if !ok || len(tests) > 0 && tests[len(tests)-1].Category == category && tests[len(tests)-1].DID == f.DID {
				continue
			}
			tests = append(tests, activeTest{Module: module.Name, Category: category, Field: i, Label: f.Label, DID: f.DID, on: on})
		}
	}
	return tests
})

func lowRisk(module, label string) bool {
	for _, name := range lowRiskTests[module] {
		if name == label || strings.HasSuffix(name, "*") && strings.HasPrefix(label, strings.TrimSuffix(name, "*")) {
			return true
		}
	}
	return false
}

func stateCode(f moduleField, label string) (byte, bool) {
	for _, state := range f.States {
		if code, ok := state[0].(float64); ok && state[1] == label && code >= 0 && code <= 255 {
			return byte(code), true
		}
	}
	return 0, false
}

// startActiveTest checks the truck is stopped, switches the test's output on (or to level, for a level test) and reads
// its status field back.
func startActiveTest(session diag.Session, bus *wican.Client, index, level int) activeTestRun {
	run := activeTestRun{Test: index}
	tests := loadActiveTests()
	if index < 0 || index >= len(tests) {
		run.Error = "Unknown Active Test."
		return run
	}
	test := tests[index]
	state := test.on
	if test.Levels > 0 {
		if level < 0 || level > test.Levels {
			run.Error = fmt.Sprintf("%s takes a level from 0 to %d.", test.Label, test.Levels)
			return run
		}
		state = byte(level)
	}
	speed, err := session.ReadSignal(diag.Signals[1])
	switch {
	case err != nil:
		run.Error = fmt.Sprintf("MacStream could not confirm the truck is stopped (%v), so it did not start the test.", err)
		return run
	case speed != 0:
		run.Error = fmt.Sprintf("The truck reports %.0f km/h. Active Tests run only while it is stopped.", speed)
		return run
	}
	route, _ := wican.RouteOf(wican.SignalECU(test.Module))
	id, _ := strconv.ParseUint(strings.TrimPrefix(test.DID, "0x"), 16, 16)
	if err := bus.StartActiveTest(route, uint16(id), []byte{state}); err != nil {
		run.Error = fmt.Sprintf("%s refused the test: %v", test.Module, err)
		run.Readback = readActiveTestStatus(bus, test)
		return run
	}
	run.Running, run.Status = true, "ON"
	if test.Levels > 0 {
		run.Status = fmt.Sprintf("Level %d", level)
	}
	run.Ends = time.Now().Add(activeTestLimit).Format(time.RFC3339)
	run.Readback = readActiveTestStatus(bus, test)
	return run
}

// stopActiveTest hands the output back to the ECU and reads its status field again.
func stopActiveTest(bus *wican.Client, run activeTestRun, reason string) activeTestRun {
	test := loadActiveTests()[run.Test]
	route, _ := wican.RouteOf(wican.SignalECU(test.Module))
	id, _ := strconv.ParseUint(strings.TrimPrefix(test.DID, "0x"), 16, 16)
	run.Running, run.Ends, run.Status = false, "", reason
	if err := bus.StopActiveTest(route, uint16(id)); err != nil {
		run.Error = fmt.Sprintf("%s did not confirm the stop (%v). Its session timeout returns control within seconds.", test.Module, err)
	}
	run.Readback = readActiveTestStatus(bus, test)
	return run
}

func keepActiveTest(bus *wican.Client, run activeTestRun) error {
	route, _ := wican.RouteOf(wican.SignalECU(loadActiveTests()[run.Test].Module))
	return bus.TesterPresent(route)
}

func readActiveTestStatus(bus *wican.Client, test activeTest) string {
	id, _ := strconv.ParseUint(strings.TrimPrefix(test.DID, "0x"), 16, 16)
	route, _ := wican.RouteOf(wican.SignalECU(test.Module))
	data, err := bus.ReadRouteDataID(route, uint16(id))
	if err != nil {
		status, _ := readStatus(data, err)
		return status
	}
	value := decodeField(loadModules()[test.Category].Fields[test.Field], data)
	if test.Levels > 0 {
		return strings.TrimPrefix(value, "Raw ") // the catalog gives the blower level no unit
	}
	return value
}
