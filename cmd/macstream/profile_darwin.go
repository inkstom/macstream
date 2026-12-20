package main

import "sync/atomic"

// Don't queue a choice made while the worker is busy for when it becomes idle.
var profileReady atomic.Bool
var connectionID atomic.Uint64 // VIN alone can't distinguish two connections with no VIN.

func (s *viewState) resetConnection() {
	profileReady.Store(false)
	connectionID.Add(1)
	*s = viewState{Status: "Disconnected", Profile: "standard"}
	clear(foundRoutes)
}

func (s *viewState) profileIdle() bool {
	return s.Connected && !s.Demo && !s.Busy && !s.Live && (s.ActiveTest == nil || !s.ActiveTest.Running)
}

func (s *viewState) selectProfile(a action) {
	if a.name != "vehicle-profile" || !s.profileIdle() || a.path != s.VIN || a.driver == s.Profile {
		return
	}
	switch a.driver {
	case "standard", "other", "tundra":
		s.resetProfile(a.driver)
	}
}

func (s *viewState) setVIN(vin string) {
	if s.VIN != vin && !s.Demo {
		s.resetProfile("standard")
	}
	s.VIN = vin
}

// A clear, write or restore must use results from this vehicle and profile.
func (s *viewState) resetProfile(profile string) {
	s.Profile = profile
	s.Modules, s.ScanTime, s.ClearResults = nil, "", nil
	s.Saved, s.SaveError = nil, ""
	s.Body, s.Openings, s.Discovery, s.Fuel = nil, nil, nil, nil
	s.Evidence, s.EvidenceTime, s.EvidencePreviousTime, s.EvidenceChanges = nil, "", "", 0
	s.SignalMap, s.SignalMapTime, s.SignalMapPreviousTime, s.SignalMapChanges = nil, "", "", 0
	s.ModuleRead, s.LightingBaseline, s.CustomizeReads, s.MechanicalWindowClose = nil, nil, nil, nil
	s.ActiveTest, s.ActiveTestResult = nil, ""
	clear(foundRoutes)
}

func (s *viewState) accepts(a queuedAction) bool {
	switch a.name {
	case "connect", "demo", "disconnect", "quit", "active-test-stop", "logging", "live-interval":
		return true
	}
	if a.connection != connectionID.Load() {
		return false
	}
	switch a.name {
	case "vehicle-profile", "live", "readiness", "monitor-tests", "calibration-ids", "bus-check":
		return true
	case "read-vin", "scan", "clear-codes":
		// These can learn a new VIN. Never drop the handle needed to stop a running test.
		return s.ActiveTest == nil || !s.ActiveTest.Running
	default:
		return s.Connected && !s.Busy && s.Profile == "tundra"
	}
}
