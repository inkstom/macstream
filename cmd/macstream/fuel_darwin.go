package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"macstream/internal/diag"
	"macstream/internal/wican"
)

// fuelTrip is Techstream's Fuel Consumption monitor in the mode the map gives the 2023 Tundra engine (category 372,
// selector 5). Each Live Data sample's inputs cover the time since the previous sample, as in Techstream.
type fuelTrip struct {
	Seconds, StoppedSeconds    float64
	Km, Litres                 float64
	IntervalKm, IntervalLitres float64 // the last sample alone, for current economy
	Injection                  float64 // ml per 10 injections in cylinder 1, from the last sample
	Error                      string  `json:",omitempty"`
	last                       time.Time
}

const tundraCylinders = 6 // V35A V6; Techstream's fixed cylinder-count input 9803

// add folds in one sample: speed in km/h, engine speed in rpm and injection volume in ml per 10 injections.
func (t *fuelTrip) add(now time.Time, kmh, rpm, ml float64) {
	ms := 0.0
	if !t.last.IsZero() && now.After(t.last) {
		ms = float64(now.Sub(t.last).Milliseconds())
	}
	t.last = now
	t.IntervalKm = ms * kmh / 3600000
	t.IntervalLitres = tundraCylinders * rpm * ml * ms * 1.666666666666667e-9 * 0.5
	t.Seconds += ms / 1000
	if kmh == 0 {
		t.StoppedSeconds += ms / 1000
	}
	t.Km += t.IntervalKm
	t.Litres += t.IntervalLitres
	t.Injection = ml
}

// readInjection reads the engine ECU's Injection Volume Cylinder #1 (DID 0x1017).
func readInjection(bus diag.Bus) (float64, error) {
	switch b := unwrap(bus).(type) {
	case *wican.Client:
		data, err := b.ReadDataID(wican.EngineECU, 0x1017)
		if err != nil {
			return 0, err
		}
		if len(data) < 2 {
			return 0, fmt.Errorf("injection volume reply too short (% X)", data)
		}
		// Bits 0–15 scaled 1/32 with three decimals: 0 to 2.047 ml, Toyota's 0–2.048 ml range.
		return float64(binary.BigEndian.Uint16(data)) / 32000, nil
	case diag.Demo:
		return 0.05, nil
	}
	return 0, errors.New("fuel economy needs a WiCAN connection to read injection volume")
}

// updateFuel adds the latest Live Data sample to a running trip.
func updateFuel(session diag.Session, signals []diag.Signal, state *viewState) {
	if state.Profile != "tundra" || state.Fuel == nil {
		return
	}
	last := func(pid byte) (float64, bool) {
		for i, signal := range signals {
			if signal.PID == pid && len(state.Signals[i].History) > 0 {
				return state.Signals[i].History[len(state.Signals[i].History)-1], true
			}
		}
		return 0, false
	}
	rpm, okRPM := last(0x0C)
	kmh, okSpeed := last(0x0D)
	ml, err := readInjection(session.Bus)
	switch {
	case !okRPM || !okSpeed:
		state.Fuel.Error = "Engine speed or vehicle speed is unavailable, so this sample was skipped."
	case err != nil:
		state.Fuel.Error = "Injection volume unavailable, so this sample was skipped: " + err.Error()
	default:
		state.Fuel.Error = ""
		state.Fuel.add(time.Now(), kmh, rpm, ml)
		return
	}
	state.Fuel.last = time.Time{} // don't stretch the next good sample over the skipped one
}
