package main

/*
#cgo darwin CFLAGS: -fobjc-arc
#cgo darwin LDFLAGS: -framework AppKit -framework UniformTypeIdentifiers
#include <stdlib.h>
#include "ui.h"
*/
import "C"

import (
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"macstream/internal/diag"
	"macstream/internal/elm327"
	"macstream/internal/passthru"
	"macstream/internal/vin"
	"macstream/internal/wican"
)

type action struct {
	name, driver, path, port, address string
}

type liveSignal struct {
	Name, Unit, Reading string
	History             []float64
}

type bodyReading struct {
	Name, Reading string
}

type evidenceReading struct {
	Name, Status, Detail, Change string
	Module, Evidence             string `json:",omitempty"`
}

type viewState struct {
	Status, Adapter, VIN, Details, ScanTime string
	LiveError                               string
	ActiveTestResult                        string
	Connected, Demo, Busy, Live, WiCAN      bool
	DemoLampRunning                         bool
	DemoBlowerLevel                         int
	Samples                                 int // counts live samples so the UI can timestamp and record each one
	Modules                                 []diag.Module
	Signals                                 []liveSignal
	Body, Openings                          []bodyReading
	Evidence                                []evidenceReading
	EvidenceTime, EvidencePreviousTime      string
	EvidenceChanges                         int
	SignalMap                               []evidenceReading
	SignalMapTime, SignalMapPreviousTime    string
	SignalMapChanges                        int
	CustomizeReads                          map[string]string
	MechanicalWindowClose                   *bool
	DemoSettings                            map[string]int
	DemoAppliedSetting                      string
	Voltage                                 string // control module supply, from the last read
	Readiness                               *diag.Readiness
	ReadinessError, ReadinessTime           string
	ClearResults                            []clearResult
	BusCheck                                []busFrame
	BusCheckTime, BusCheckError             string
	BusCheckSeconds                         int
	Saved                                   map[string]string // kind → file of the latest saved session
	SaveError                               string
}

var actions = make(chan action, 8)

//go:embed tundra_catalog.json
var tundraCatalog string

//go:embed tundra_settings.json
var tundraSettings string

//go:embed tundra_signals.json
var tundraSignals string

// signalEntry is a Data List record that answered on the owner's truck on 2026-12-04.
type signalEntry struct {
	ECU, ID, Name, Sample string
	Status                string            // VERIFIED, PROBE or USB RESPONSE
	States                map[string]string // decoded labels by raw hex, only where the truck confirmed them
	DID                   uint16            `json:"-"`
}

func loadSignalMap() []signalEntry {
	var entries []signalEntry
	if err := json.Unmarshal([]byte(tundraSignals), &entries); err != nil {
		panic(err)
	}
	for i := range entries {
		id, err := strconv.ParseUint(strings.TrimPrefix(entries[i].ID, "0x"), 16, 16)
		if err != nil {
			panic(err)
		}
		entries[i].DID = uint16(id)
	}
	return entries
}

type customizeOption struct {
	Key         string
	DID         uint16
	Choices     []string
	DemoDefault int
}

//export macstream_settings
func macstream_settings() *C.char {
	return C.CString(tundraSettings)
}

//export macstream_catalog
func macstream_catalog() *C.char {
	return C.CString(tundraCatalog)
}

//export macstream_signals
func macstream_signals() *C.char {
	return C.CString(tundraSignals)
}

//export macstream_sessions
func macstream_sessions() *C.char {
	data, _ := json.Marshal(listSessions())
	return C.CString(string(data))
}

// macstream_session returns one saved session as rows, or the newer of two compared with the older, as JSON.
//
//export macstream_session
func macstream_session(first, second *C.char) *C.char {
	s, err := viewSession(C.GoString(first), C.GoString(second))
	result := struct {
		Session savedSession
		Error   string
	}{Session: s}
	if err != nil {
		result.Error = err.Error()
	}
	data, _ := json.Marshal(result)
	return C.CString(string(data))
}

// macstream_session_export returns a saved session as "report" text or "csv", or an empty string if it can't be read.
//
//export macstream_session_export
func macstream_session_export(name, format *C.char) *C.char {
	text, _ := exportSession(C.GoString(name), C.GoString(format))
	return C.CString(text)
}

//export macstream_decode_vin
func macstream_decode_vin(text *C.char) *C.char {
	data, _ := json.Marshal(vin.Decode(C.GoString(text)))
	return C.CString(string(data))
}

//export macstream_log_path
func macstream_log_path() *C.char {
	path, _ := logPath()
	return C.CString(path)
}

// macstream_session_path returns the file for a saved session name, or an empty string for a name that isn't one.
//
//export macstream_session_path
func macstream_session_path(name *C.char) *C.char {
	path, _ := sessionPath(C.GoString(name))
	return C.CString(path)
}

// macstream_session_rename names a saved session and returns an error message, or an empty string.
//
//export macstream_session_rename
func macstream_session_rename(file, name *C.char) *C.char {
	if err := renameSession(C.GoString(file), C.GoString(name)); err != nil {
		return C.CString(err.Error())
	}
	return C.CString("")
}

// macstream_about describes the build and the USB driver libraries MacStream would load, for the About window.
//
//export macstream_about
func macstream_about() *C.char {
	return C.CString(aboutText())
}

//export macstream_action
func macstream_action(name, driver, path, port, address *C.char) {
	select {
	case actions <- action{C.GoString(name), C.GoString(driver), C.GoString(path), C.GoString(port), C.GoString(address)}:
	default:
	}
}

func publish(state viewState) {
	data, err := json.Marshal(state)
	if err != nil {
		return
	}
	encoded := C.CString(string(data))
	C.app_update(encoded)
	C.free(unsafe.Pointer(encoded))
}

func init() {
	runtime.LockOSThread()
}

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--read-usb-driver-lock" || os.Args[1] == "--read-usb-door-locks") {
		if err := readUSBDoorLocks(os.Args[1] == "--read-usb-driver-lock"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--observe-usb-can" {
		seconds, err := strconv.Atoi(os.Args[2])
		if err != nil || seconds < 1 || seconds > 20 {
			fmt.Fprintln(os.Stderr, "capture window must be between 1 and 20 seconds")
			os.Exit(2)
		}
		if err := observeUSB(seconds, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	go runDiagnostics()
	C.app_run()
}

func readUSBDoorLocks(driverOnly bool) error {
	bus, err := wican.Open("192.168.82.1")
	if err != nil {
		return err
	}
	defer bus.Close()
	doors := []struct {
		name string
		id   wican.Door
	}{
		{"Driver door", wican.FrontLeftDoor},
		{"Front-right door", wican.FrontRightDoor},
		{"Rear-left door", wican.RearLeftDoor},
		{"Rear-right door", wican.RearRightDoor},
	}
	if driverOnly {
		doors = doors[:1]
	}
	for _, door := range doors {
		locked, err := bus.DoorLocked(door.id)
		if err != nil {
			return fmt.Errorf("%s: %w", door.name, err)
		}
		position := "unlocked"
		if locked {
			position = "locked"
		}
		fmt.Println(door.name, position)
	}
	return nil
}

func connect(a action) (diag.Session, string, error) {
	address := uint32(0x7E0)
	if a.driver == "wican" {
		bus, err := wican.Open(a.path)
		if err != nil {
			return diag.Session{}, "", err
		}
		return diag.Session{Bus: bus, Address: address}, "WiCAN Pro · " + bus.Firmware, nil
	}
	if a.driver == "elm" {
		transport, name, err := openBLE(strings.TrimSpace(a.path))
		if err != nil {
			return diag.Session{}, "", err
		}
		bus, err := elm327.Open(transport)
		if err != nil {
			return diag.Session{}, "", err
		}
		return diag.Session{Bus: bus, Address: address}, name + " · " + bus.Version + " · Bluetooth LE", nil
	}
	kwp := a.driver == "kwp"
	path := strings.TrimSpace(a.path)
	label := "J2534 · CAN 500 kbit/s"
	if kwp {
		value := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(a.address)), "0X")
		parsed, err := strconv.ParseUint(value, 16, 8)
		if err != nil {
			return diag.Session{}, "", fmt.Errorf("enter a physical K-line address in hex, for example 19")
		}
		address = uint32(parsed)
		label = fmt.Sprintf("Mini-VCI · K-line ECU 0x%02X", address)
	}
	if path == "" {
		path = localDriver(kwp)
	}
	port := strings.TrimSpace(a.port)
	if kwp && port == "" {
		matches, _ := filepath.Glob("/dev/cu.usbserial-*")
		if len(matches) == 1 {
			port = matches[0]
		}
	}
	bus, err := passthru.Open(path, port, kwp, address)
	if err != nil {
		return diag.Session{}, "", err
	}
	return diag.Session{Bus: bus, KLine: kwp, Address: address}, label, nil
}

func localDriver(kwp bool) string {
	name := "libj2534.dylib"
	if kwp {
		name = "libMVCI.dylib"
	}
	var paths []string
	if executable, err := os.Executable(); err == nil && filepath.Base(filepath.Dir(executable)) == "MacOS" {
		paths = append(paths, filepath.Join(filepath.Dir(executable), "..", "..", "..", "Drivers", name))
	}
	paths = append(paths, filepath.Join("/opt/homebrew/lib", name), filepath.Join("/usr/local/lib", name))
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

func runDiagnostics() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	state := viewState{Status: "Disconnected"}
	var session diag.Session
	var signals []diag.Signal
	var demo diag.Demo
	var wicanHost string
	var demoLampDone <-chan time.Time
	var options []customizeOption
	if err := json.Unmarshal([]byte(tundraSettings), &options); err != nil {
		panic(err)
	}
	settings := make(map[string]customizeOption, len(options))
	demoSettings := make(map[string]int, len(options))
	for _, option := range options {
		settings[option.Key] = option
		demoSettings[option.Key] = option.DemoDefault
	}
	signalMap := loadSignalMap()
	ticker := time.NewTicker(950 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case a := <-actions:
			switch a.name {
			case "connect", "demo":
				if state.Connected {
					continue
				}
				state = viewState{Status: "Connecting…", Busy: true}
				publish(state)
				var err error
				if a.name == "demo" {
					demo = diag.NewDemo()
					session = diag.Session{Bus: demo, Address: 0x7E0}
					state.Demo, state.Adapter = true, "Simulated Toyota · CAN"
					state.DemoSettings = demoSettings
					state.Body = []bodyReading{
						{"Front left door lock", "Locked"}, {"Front right door lock", "Unlocked"},
						{"Rear left door lock", "Locked"}, {"Rear right door lock", "Locked"},
						{"Power rear glass", "Fully closed"}, {"Manual HEAD selected", "Not selected"},
					}
				} else {
					session, state.Adapter, err = connect(a)
				}
				state.Busy = false
				if err != nil {
					state.Status, state.Details = "Connection failed", err.Error()
					break
				}
				if client, ok := session.Bus.(*wican.Client); ok {
					client.Log = logWiCAN
				}
				session.Bus = loggedBus{session.Bus}
				if a.driver == "wican" {
					wicanHost = strings.TrimSpace(a.path)
				}
				state.Status, state.Connected = "Connected", true
				state.WiCAN = a.name == "connect" && a.driver == "wican"
				if !state.WiCAN {
					signals = loadSignals(session, &state)
					if state.LiveError != "" {
						state.Status, state.Details = "Adapter connected", state.LiveError
					}
					if !session.KLine {
						state.VIN, _ = session.VIN()
					}
				}
				readVoltage(session, &state)
			case "scan":
				if !state.Connected {
					continue
				}
				state.ClearResults = nil
				scan(session, &state)
			case "live":
				if state.Connected && state.WiCAN && len(signals) == 0 {
					state.Busy = true
					publish(state)
					signals = loadSignals(session, &state)
					state.Busy = false
				}
				state.Live = state.Connected && len(signals) > 0 && !state.Live
				if state.Live {
					sample(session, signals, state.Signals)
					state.Samples++
				}
			case "read-body":
				bus, ok := unwrap(session.Bus).(*wican.Client)
				if !ok {
					continue
				}
				state.Busy, state.Body = true, nil
				publish(state)
				state.Body = readMainBody(bus)
				state.Busy = false
			case "read-openings":
				bus, ok := unwrap(session.Bus).(*wican.Client)
				if !ok {
					continue
				}
				state.Busy, state.Openings = true, nil
				publish(state)
				state.Openings = probeOpenings(bus)
				state.Busy = false
			case "read-evidence":
				bus, ok := unwrap(session.Bus).(*wican.Client)
				if !ok {
					continue
				}
				state.Busy = true
				publish(state)
				previous := state.Evidence
				state.EvidencePreviousTime = state.EvidenceTime
				state.Evidence = readControlEvidence(bus)
				state.EvidenceChanges = compareEvidence(previous, state.Evidence)
				state.EvidenceTime = time.Now().Format(time.RFC3339)
				state.Busy = false
				record(&state, savedSession{Kind: "evidence", Time: state.EvidenceTime, Previous: state.EvidencePreviousTime,
					Changes: state.EvidenceChanges, Rows: state.Evidence})
			case "read-signals":
				bus, _ := unwrap(session.Bus).(*wican.Client)
				if !state.Connected || (bus == nil && !state.Demo) {
					continue
				}
				state.Busy = true
				publish(state)
				previous := state.SignalMap
				state.SignalMapPreviousTime = state.SignalMapTime
				state.SignalMap = readSignalMap(bus, signalMap, previous != nil)
				state.SignalMapChanges = compareEvidence(previous, state.SignalMap)
				state.SignalMapTime = time.Now().Format(time.RFC3339)
				state.Busy = false
				record(&state, savedSession{Kind: "signal-map", Time: state.SignalMapTime, Previous: state.SignalMapPreviousTime,
					Changes: state.SignalMapChanges, Rows: state.SignalMap})
			case "demo-lamp-start", "demo-lamp-stop":
				if !state.Connected || !state.Demo {
					continue
				}
				if a.name == "demo-lamp-stop" {
					demoLampDone = nil
					state.DemoLampRunning, state.ActiveTestResult = false, "PASS"
				} else if !state.DemoLampRunning {
					demoLampDone = time.After(3 * time.Second)
					state.DemoLampRunning, state.ActiveTestResult = true, "ON"
				}
			case "demo-blower":
				if !state.Connected || !state.Demo {
					continue
				}
				level, err := strconv.Atoi(a.address)
				if err == nil && level >= 0 && level <= 31 {
					state.DemoBlowerLevel = level
				}
			case "apply-demo-setting":
				if !state.Connected || !state.Demo {
					continue
				}
				key, selection, ok := strings.Cut(a.address, ":")
				option := settings[key]
				index, err := strconv.Atoi(selection)
				if ok && err == nil && index >= 0 && index < len(option.Choices) {
					demoSettings[key] = index
					state.DemoAppliedSetting = key
				}
			case "apply-mechanical-window-close":
				bus, ok := unwrap(session.Bus).(*wican.Client)
				if !ok || state.MechanicalWindowClose == nil || (a.address != "0" && a.address != "1") {
					continue
				}
				const key = "mechanical-window-close"
				enabled := a.address == "1"
				state.Busy, state.MechanicalWindowClose = true, nil
				state.CustomizeReads[key] = "Applying and reading back…"
				publish(state)
				if err := bus.SetMechanicalWindowClose(enabled); err != nil {
					state.CustomizeReads[key] = err.Error()
				} else {
					state.MechanicalWindowClose = &enabled
					state.CustomizeReads[key] = "Saved and verified on the truck."
				}
				state.Busy = false
			case "read-setting":
				bus, ok := unwrap(session.Bus).(*wican.Client)
				option := settings[a.address]
				if !ok || option.DID == 0 {
					continue
				}
				if state.CustomizeReads == nil {
					state.CustomizeReads = make(map[string]string)
				}
				state.Busy, state.CustomizeReads[option.Key] = true, "Reading…"
				if option.DID == wican.MechanicalWindowCloseID {
					state.MechanicalWindowClose = nil
					publish(state)
					enabled, err := bus.ReadMechanicalWindowClose()
					state.CustomizeReads[option.Key] = ""
					if err != nil {
						state.CustomizeReads[option.Key] = "Read unavailable. " + err.Error()
					} else {
						state.MechanicalWindowClose = &enabled
					}
					state.Busy = false
					break
				}
				publish(state)
				data, err := bus.ReadCustomizeRecord(option.DID)
				if err != nil {
					state.CustomizeReads[option.Key] = "Read unavailable. " + err.Error()
				} else {
					state.CustomizeReads[option.Key] = fmt.Sprintf("Raw record: % X", data)
				}
				state.Busy = false
			case "readiness":
				if !state.Connected || state.Busy {
					continue
				}
				state.Busy = true
				publish(state)
				readiness, err := session.Readiness()
				state.Readiness, state.ReadinessError, state.ReadinessTime = nil, "", time.Now().Format(time.RFC3339)
				if err != nil {
					state.ReadinessError = err.Error()
				} else {
					state.Readiness = &readiness
				}
				state.Busy = false
			case "clear-codes":
				targets, err := clearTargets(a.address, state.Modules)
				if !state.Connected || state.Busy || err != nil {
					continue
				}
				if state.Demo {
					// The sheet asks for the engine off; the simulated driver does that, so the real check still runs.
					demo.EngineOff = true
					session.Bus = loggedBus{demo}
				}
				state.Busy, state.Live = true, false
				publish(state)
				readVoltage(session, &state)
				state.ClearResults = clearCodes(session, targets)
				// Rescan so the page shows what the modules report now, not what was asked.
				scan(session, &state)
				if r, err := session.Readiness(); err == nil {
					state.Readiness, state.ReadinessError, state.ReadinessTime = &r, "", time.Now().Format(time.RFC3339)
				}
			case "bus-check":
				if !state.Connected || state.Busy || (!state.WiCAN && !state.Demo) {
					continue
				}
				state.Busy, state.Live = true, false
				publish(state)
				const seconds = 10
				var observed map[string]observedFrame
				var err error
				if state.Demo {
					observed = summarizeCAN(demoCANTraffic(seconds))
				} else {
					observed, err = listenCAN(wicanHost, seconds)
				}
				state.BusCheck, state.BusCheckError = busFrames(observed, seconds), ""
				if err != nil {
					state.BusCheckError = err.Error()
				}
				state.BusCheckTime, state.BusCheckSeconds, state.Busy = time.Now().Format(time.RFC3339), seconds, false
			case "read-vin":
				if !state.Connected || session.KLine {
					continue
				}
				state.Busy = true
				publish(state)
				if vin, err := session.VIN(); err != nil {
					state.Details = "Couldn't read the VIN: " + err.Error()
				} else {
					state.VIN = vin
				}
				state.Busy = false
			case "logging":
				logging.Store(a.address == "on")
				continue
			case "live-interval":
				if ms, err := strconv.Atoi(a.address); err == nil && ms >= 250 && ms <= 10000 {
					ticker.Reset(time.Duration(ms) * time.Millisecond)
				}
				continue
			case "disconnect":
				if session.Bus != nil {
					session.Bus.Close()
					session, signals = diag.Session{}, nil
				}
				state.Status, state.Connected, state.Live = "Disconnected", false, false
				state.Signals, state.Details, state.LiveError = nil, "", ""
				state.Body, state.Openings = nil, nil
				state.Evidence, state.EvidenceTime, state.EvidencePreviousTime, state.EvidenceChanges = nil, "", "", 0
				state.SignalMap, state.SignalMapTime, state.SignalMapPreviousTime, state.SignalMapChanges = nil, "", "", 0
				state.Voltage, state.Readiness, state.ReadinessError, state.ReadinessTime, state.ClearResults = "", nil, "", "", nil
				state.BusCheck, state.BusCheckTime, state.BusCheckError = nil, "", ""
				state.CustomizeReads, state.DemoSettings = nil, nil
				state.MechanicalWindowClose = nil
				state.DemoAppliedSetting, state.ActiveTestResult = "", ""
				state.DemoLampRunning = false
				demoLampDone = nil
			case "quit":
				if session.Bus != nil {
					session.Bus.Close()
				}
				C.app_finish()
				return
			}
			publish(state)
		case <-demoLampDone:
			demoLampDone = nil
			state.DemoLampRunning, state.ActiveTestResult = false, "PASS"
			publish(state)
		case <-ticker.C:
			if state.Live {
				sample(session, signals, state.Signals)
				state.Samples++
				for i, signal := range signals {
					if signal.PID == 0x42 && state.Signals[i].History != nil {
						state.Voltage = state.Signals[i].Reading + " V"
					}
				}
				publish(state)
			}
		}
	}
}

func readControlEvidence(bus *wican.Client) []evidenceReading {
	labels := map[uint16]string{
		uint16(wican.FrontLeftDoor): "Driver lock reference",
		0xF181:                      "Application software identification",
		0xF186:                      "Active diagnostic session",
		0x2820:                      "Interior lamps",
		0x221B:                      "Interior lights on unlock",
		0x11E5:                      "Rear sliding glass",
		0x1073:                      "Headlight switch",
	}
	var evidence []evidenceReading
	for _, record := range bus.MainBodyEvidence() {
		row := evidenceReading{Name: fmt.Sprintf("%s · 0x%04X", labels[record.ID], record.ID)}
		row.Status, row.Detail = readStatus(record.Data, record.Err)
		if record.Err == nil {
			row.Detail = fmt.Sprintf("Data length %d · %s", len(record.Data), row.Detail)
		}
		evidence = append(evidence, row)
	}
	return evidence
}

func readStatus(data []byte, err error) (status, detail string) {
	var code wican.MainBodyNRC
	switch {
	case err == nil:
		return "READ OK", fmt.Sprintf("% X", data)
	case errors.As(err, &code):
		return fmt.Sprintf("NRC 0x%02X", byte(code)), err.Error()
	case errors.Is(err, wican.ErrMainBodySegmented):
		return "SEGMENTED", err.Error()
	case errors.Is(err, diag.ErrNoReply):
		return "NO REPLY", err.Error()
	default:
		return "UNAVAILABLE", err.Error()
	}
}

// readSignalMap reads every entry in list order. Without a WiCAN client it replays the captured samples.
func readSignalMap(bus *wican.Client, entries []signalEntry, again bool) []evidenceReading {
	rows := make([]evidenceReading, 0, len(entries))
	for _, entry := range entries {
		var data []byte
		var err error
		if bus != nil {
			data, err = bus.ReadDataID(wican.SignalECU(entry.ECU), entry.DID)
		} else if data, err = hex.DecodeString(entry.Sample); again && entry.DID == 0x1026 && entry.ECU == "Main Body" {
			data = []byte{1} // Demo: the driver's door opens before the second read.
		}
		row := evidenceReading{Name: entry.ID + " · " + entry.Name, Module: entry.ECU, Evidence: entry.Status}
		row.Status, row.Detail = readStatus(data, err)
		if state, ok := entry.States[strings.ToUpper(hex.EncodeToString(data))]; ok && err == nil {
			row.Detail = state + " · " + row.Detail
		}
		rows = append(rows, row)
	}
	return rows
}

func compareEvidence(previous, current []evidenceReading) int {
	byName := make(map[string]evidenceReading, len(previous))
	for _, row := range previous {
		byName[row.Module+row.Name] = row
	}
	changes := 0
	for i := range current {
		row := &current[i]
		old, ok := byName[row.Module+row.Name]
		if !ok {
			continue
		}
		switch {
		case old.Status != row.Status:
			row.Change = "Reply changed · " + old.Status + " → " + row.Status
		case row.Status == "READ OK" && old.Detail != row.Detail:
			row.Change = "Data changed · previous " + old.Detail
		default:
			continue
		}
		changes++
	}
	return changes
}

func probeOpenings(bus *wican.Client) []bodyReading {
	sensors := []struct {
		name string
		id   wican.OpeningSensor
	}{
		{"Front left door ajar", wican.FrontLeftAjar},
		{"Front right door ajar", wican.FrontRightAjar},
		{"Rear left door ajar", wican.RearLeftAjar},
		{"Rear right door ajar", wican.RearRightAjar},
		{"Hood ajar", wican.HoodAjar},
		{"Tailgate ajar", wican.TailgateAjar},
		{"Tailgate lock", wican.TailgateLock},
	}
	readings := make([]bodyReading, 0, len(sensors))
	for _, sensor := range sensors {
		value, err := bus.OpeningValue(sensor.id)
		reading := "Unavailable"
		if err == nil {
			reading = fmt.Sprintf("Raw 0x%02X", value)
		}
		readings = append(readings, bodyReading{Name: sensor.name, Reading: reading})
	}
	return readings
}

func readMainBody(bus *wican.Client) []bodyReading {
	var readings []bodyReading
	add := func(name, on, off string, value bool, err error) {
		reading := off
		if err != nil {
			reading = "Unavailable"
		} else if value {
			reading = on
		}
		readings = append(readings, bodyReading{Name: name, Reading: reading})
	}
	doors := []struct {
		name string
		door wican.Door
	}{
		{"Front left door lock", wican.FrontLeftDoor},
		{"Front right door lock", wican.FrontRightDoor},
		{"Rear left door lock", wican.RearLeftDoor},
		{"Rear right door lock", wican.RearRightDoor},
	}
	for _, door := range doors {
		value, err := bus.DoorLocked(door.door)
		add(door.name, "Locked", "Unlocked", value, err)
	}
	value, err := bus.RearGlassClosed()
	add("Power rear glass", "Fully closed", "Open", value, err)
	value, err = bus.ManualHeadlightsSelected()
	add("Manual HEAD selected", "Selected", "Not selected", value, err)
	return readings
}

func loadSignals(session diag.Session, state *viewState) []diag.Signal {
	signals, err := session.SupportedSignals()
	state.Signals, state.LiveError = nil, ""
	if err != nil {
		state.LiveError = "Powertrain ECU: " + err.Error()
		return nil
	}
	if len(signals) == 0 {
		state.LiveError = "The ECU did not advertise any of the live readings MacStream supports."
	}
	for _, signal := range signals {
		state.Signals = append(state.Signals, liveSignal{Name: signal.Name, Unit: signal.Unit, Reading: "—"})
	}
	return signals
}

func scan(session diag.Session, state *viewState) {
	state.Busy, state.Live, state.Modules, state.ScanTime = true, false, nil, ""
	publish(*state)
	if state.WiCAN && state.VIN == "" {
		state.VIN, _ = session.VIN()
	}
	readVoltage(session, state)
	session.Scan(func(module diag.Module) {
		state.Modules = append(state.Modules, module)
		publish(*state)
	})
	state.Busy, state.ScanTime = false, time.Now().Format(time.RFC3339)
	record(state, savedSession{Kind: "scan", Time: state.ScanTime, Modules: state.Modules})
}

// readVoltage keeps the last good reading; K-line and ECUs without PID 0x42 simply leave it blank.
func readVoltage(session diag.Session, state *viewState) {
	if volts, err := session.Voltage(); err == nil {
		state.Voltage = fmt.Sprintf("%.1f V", volts)
	}
}

func sample(session diag.Session, signals []diag.Signal, rows []liveSignal) {
	for i, signal := range signals {
		value, err := session.ReadSignal(signal)
		if err != nil {
			rows[i].Reading = "Unavailable"
			rows[i].History = nil
			continue
		}
		rows[i].Reading = fmt.Sprintf("%.1f", value)
		rows[i].History = append(rows[i].History, value)
		if len(rows[i].History) > 60 {
			rows[i].History = rows[i].History[len(rows[i].History)-60:]
		}
	}
}
