package main

import (
	"slices"
	"testing"

	"macstream/internal/diag"
)

func TestVehicleProfile(t *testing.T) {
	state := viewState{Connected: true, Profile: "tundra", VIN: "previous", Demo: true}
	state.resetConnection()
	if state.Profile != "standard" || state.Connected || state.Demo || state.VIN != "" {
		t.Fatalf("disconnected: %+v", state)
	}
	state.Connected = true
	state.selectProfile(action{name: "scan", driver: "tundra"})
	if state.Profile != "standard" {
		t.Fatal("scan driver selected a profile")
	}
	choose := action{name: "vehicle-profile", driver: "tundra"}
	state.selectProfile(choose)
	if state.Profile != "tundra" {
		t.Fatal("explicit choice without VIN rejected")
	}
	state.setVIN("first")
	if state.Profile != "standard" {
		t.Fatal("carried choice over to a new VIN")
	}
	state.selectProfile(choose)
	if state.Profile != "standard" {
		t.Fatal("accepted stale empty VIN")
	}
	choose.path = state.VIN
	for _, alter := range []func(*viewState){
		func(s *viewState) { s.Connected = false }, func(s *viewState) { s.Busy = true },
		func(s *viewState) { s.Live = true }, func(s *viewState) { s.ActiveTest = &activeTestRun{Running: true} },
		func(s *viewState) { s.VIN = "second" },
	} {
		invalid := state
		alter(&invalid)
		invalid.selectProfile(choose)
		if invalid.Profile != "standard" {
			t.Errorf("accepted profile for %+v", invalid)
		}
	}
	state.selectProfile(action{name: "vehicle-profile", driver: "unknown", path: state.VIN})
	if state.Profile != "standard" {
		t.Fatal("accepted unknown profile")
	}
	state.selectProfile(choose)
	state.setVIN("first")
	if state.Profile != "tundra" {
		t.Fatal("same VIN lost explicit choice")
	}
	state.Demo = true
	state.selectProfile(action{name: "vehicle-profile", driver: "other", path: state.VIN})
	state.setVIN("demo")
	if state.Profile != "tundra" {
		t.Fatal("demo changed profile")
	}
}

func TestQueuedProfileExpiresOnReconnect(t *testing.T) {
	state := viewState{Connected: true, Profile: "standard"}
	choice := queuedAction{action{name: "vehicle-profile", driver: "tundra"}, connectionID.Load()}
	state.resetConnection()
	state.Connected = true
	if state.accepts(choice) {
		t.Fatal("accepted queued choice from another connection with the same empty VIN")
	}
}

func TestStaleTruckActionCannotCrossConnections(t *testing.T) {
	state := viewState{Connected: true, Profile: "tundra"}
	stale := queuedAction{action{name: "active-test-start"}, connectionID.Load()}
	state.resetConnection()
	state.Connected = true
	state.selectProfile(action{name: "vehicle-profile", driver: "tundra"})
	if state.accepts(stale) {
		t.Fatal("accepted a previous connection's test")
	}
}

func TestStandardRejectsNonPowertrainClear(t *testing.T) {
	bus := &scanBus{Demo: diag.NewDemo()}
	bus.EngineOff = true
	result := clearCodes(diag.Session{Bus: bus, Address: 0x7E0}, []diag.Module{{Address: "0x7B0"}}, "standard")
	if len(bus.addresses) != 0 || len(result) != 1 || result[0].Result == "Cleared" {
		t.Fatalf("non-powertrain clear: %+v, requests %X", result, bus.addresses)
	}
}

func TestProfileChangeDropsControlState(t *testing.T) {
	state := viewState{Connected: true, Profile: "tundra", WiCAN: true, VIN: "first",
		Modules: []diag.Module{{Address: "0x7B0"}}, ScanTime: "then", ClearResults: []clearResult{{}},
		ModuleRead: &moduleRead{}, LightingBaseline: map[int]string{458: "120sec"}, Fuel: &fuelTrip{},
		CustomizeReads: map[string]string{"key": "old"}, MechanicalWindowClose: new(bool),
		Discovery: &discoveryRun{}, Signals: []liveSignal{{Name: "rpm"}},
	}
	foundRoutes["test"] = address(0x700)
	t.Cleanup(func() { clear(foundRoutes) })
	state.selectProfile(action{name: "vehicle-profile", driver: "other", path: state.VIN})
	if state.Profile != "other" || state.ScanTime != "" || state.ClearResults != nil || state.ModuleRead != nil ||
		state.LightingBaseline != nil || state.Fuel != nil || state.CustomizeReads != nil || state.MechanicalWindowClose != nil ||
		state.Discovery != nil || len(foundRoutes) != 0 || len(state.Signals) != 1 || !state.WiCAN {
		t.Fatalf("after downgrade: %+v", state)
	}
	if _, err := clearTargets("0x7B0", state.Modules); err == nil {
		t.Fatal("accepted stale clear")
	}
	state.selectProfile(action{name: "vehicle-profile", driver: "standard", path: state.VIN})
	if state.Profile != "standard" {
		t.Fatal("could not return to standard")
	}
}

func TestProfileActionGate(t *testing.T) {
	allows := func(s *viewState, name string) bool {
		return s.accepts(queuedAction{action{name: name}, connectionID.Load()})
	}
	running := viewState{Connected: true, Profile: "tundra", ActiveTest: &activeTestRun{Running: true}}
	if allows(&running, "scan") || allows(&running, "read-vin") || allows(&running, "clear-codes") ||
		!allows(&running, "active-test-stop") || !allows(&running, "quit") || !allows(&running, "disconnect") {
		t.Fatal("can lose a running test on VIN change or cannot stop it")
	}
	for _, profile := range []string{"", "standard", "other", "tundra"} {
		state := viewState{Connected: true, Profile: profile}
		for _, name := range []string{"discover", "read-body", "read-openings", "read-evidence", "read-signals", "read-module",
			"fuel-trip", "active-test-start", "read-setting", "apply-mechanical-window-close", "customize-write", "customize-restore"} {
			if allows(&state, name) != (profile == "tundra") {
				t.Errorf("%q: wrong access to %s", profile, name)
			}
		}
		for _, name := range []string{"read-vin", "scan", "live", "clear-codes", "readiness", "monitor-tests",
			"calibration-ids", "bus-check", "active-test-stop", "disconnect", "quit"} {
			if !allows(&state, name) {
				t.Errorf("%q: blocked %s", profile, name)
			}
		}
	}
}

type scanBus struct {
	diag.Demo
	addresses []uint32
}

func (b *scanBus) Request(address uint32, data ...byte) ([]byte, error) {
	b.addresses = append(b.addresses, address)
	return b.Demo.Request(address, data...)
}

func temporaryScanSessions(t *testing.T) {
	dir, old := t.TempDir(), sessionDir
	sessionDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { sessionDir = old })
}

func TestScanProfileIsolation(t *testing.T) {
	temporaryScanSessions(t)
	for _, profile := range []string{"", "standard", "other", "tundra"} {
		bus := &scanBus{Demo: diag.NewDemo()}
		session := diag.Session{Bus: bus, Address: 0x7E0}
		state := viewState{Connected: true, WiCAN: true, Profile: profile}
		scan(session, &state)
		if state.VIN == "" || state.Profile != "standard" || !slices.Equal(bus.addresses, []uint32{0x7E0, 0x7E0, 0x7E0, 0x7E0, 0x7E0}) {
			t.Errorf("new VIN, profile=%q: now %q, requested %X", profile, state.Profile, bus.addresses)
		}
		state.selectProfile(action{name: "vehicle-profile", driver: profile, path: state.VIN})
		bus.addresses = nil
		scan(session, &state)
		want := []uint32{0x7E0, 0x7E0, 0x7E0, 0x7E0}
		if profile == "other" || profile == "tundra" {
			want = append(want, 0x7B0, 0x780, 0x7D2, 0x7C0)
		}
		if !slices.Equal(bus.addresses, want) {
			t.Errorf("profile=%q: requested %X", profile, bus.addresses)
		}
	}
}

func TestFuelRequiresTundra(t *testing.T) {
	state := viewState{Connected: true, Fuel: &fuelTrip{}}
	updateFuel(diag.Session{Bus: diag.NewDemo()}, nil, &state)
	if *state.Fuel != (fuelTrip{}) {
		t.Fatal("updated a trip without the Tundra profile")
	}
}
