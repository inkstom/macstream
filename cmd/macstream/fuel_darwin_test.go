package main

import (
	"math"
	"testing"
	"time"

	"macstream/internal/diag"
)

// The Techstream map's synthetic trip (read_fuel_trip.py): an hour at 60 km/h, an hour stopped with the engine at
// 2000 rpm, then one second at 40 km/h with fuel cut. With four cylinders it uses 12 L; the Tundra's six use 18 L.
func TestFuelTripMatchesTechstream(t *testing.T) {
	start := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	var trip fuelTrip
	trip.add(start, 0, 0, 0)
	trip.add(start.Add(time.Hour), 60, 2000, 0.25)
	trip.add(start.Add(2*time.Hour), 0, 2000, 0.25)
	trip.add(start.Add(2*time.Hour+time.Second), 40, 1200, 0)
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-9 }
	if !near(trip.Litres, 18) || !near(trip.Km, 60+40.0/3600) || trip.Seconds != 7201 || trip.StoppedSeconds != 3600 {
		t.Fatalf("trip = %+v", trip)
	}
	if trip.IntervalLitres != 0 || !near(trip.IntervalKm, 40.0/3600) {
		t.Fatalf("last interval = %v km, %v L", trip.IntervalKm, trip.IntervalLitres)
	}
}

func TestUpdateFuelSkipsMissingInputs(t *testing.T) {
	session := diag.Session{Bus: diag.NewDemo(), Address: 0x7E0}
	signals := []diag.Signal{diag.Signals[0], diag.Signals[1]}
	state := viewState{Profile: "tundra", Fuel: &fuelTrip{}, Signals: []liveSignal{{History: []float64{2000}}, {}}}
	updateFuel(session, signals, &state)
	if state.Fuel.Error == "" || !state.Fuel.last.IsZero() {
		t.Fatalf("missing speed accepted: %+v", state.Fuel)
	}
	state.Signals[1].History = []float64{0}
	updateFuel(session, signals, &state)
	if state.Fuel.Error != "" || state.Fuel.Injection != 0.05 || state.Fuel.last.IsZero() {
		t.Fatalf("demo sample = %+v", state.Fuel)
	}
}
