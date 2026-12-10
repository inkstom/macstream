package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"macstream/internal/diag"
	"macstream/internal/wican"
)

// discoveryLimit bounds one run, since each identifier is a separate WiCAN request.
const discoveryLimit = 0x1000

// discoverySilence ends a run after this many identifiers in a row get no reply: the adapter or module went quiet.
const discoverySilence = 20

// discoveryStop is set by the Stop button; the main loop is busy with the sweep, so it can't take an action.
var discoveryStop atomic.Bool

// discoveryRun is one sweep of service 0x22 over a range of identifiers in one module. Rows hold only identifiers
// that exist: those that answered, and those the module refused for a reason other than "not supported".
type discoveryRun struct {
	Module, From, To, Route string
	Time                    string // when the sweep started
	Done, Total             int
	Running                 bool
	Rows                    []evidenceReading
	Error                   string `json:",omitempty"`
}

// discoveryOutcome sorts a read the way CANExplorer's uds_scan.classify does (MIT, (c) 2026 AKJ7): a reply or a
// security, session or condition refusal means the identifier exists; 0x11, 0x31 and silence mean it doesn't.
func discoveryOutcome(err error) (kept bool, meaning string) {
	var code wican.MainBodyNRC
	switch {
	case err == nil:
		return true, ""
	case errors.As(err, &code):
		switch byte(code) {
		case 0x11, 0x31:
			return false, ""
		case 0x33, 0x35, 0x36, 0x37:
			return true, "Exists, needs security access"
		case 0x21, 0x22, 0x24, 0x7E, 0x7F:
			return true, "Exists, refused in this session or vehicle state"
		}
		return true, "Refused"
	case errors.Is(err, diag.ErrNoReply):
		return false, ""
	}
	return true, ""
}

// discoveryRoute is where the module answers: a known address, a single candidate, or where a Modules page read found it.
func discoveryRoute(module string) (wican.Route, error) {
	if ecu, ok := liveModules[module]; ok {
		route, _ := wican.RouteOf(ecu)
		return route, nil
	}
	if route, ok := foundRoutes[module]; ok {
		return route, nil
	}
	if search, ok := searchModules[module]; ok && len(search.routes) == 1 {
		return search.routes[0], nil
	}
	return wican.Route{}, fmt.Errorf("read %s on the Modules page first, so MacStream finds its address", module)
}

// parseDiscoveryRange reads "from-to" in hex and keeps it within discoveryLimit identifiers.
func parseDiscoveryRange(text string) (uint16, uint16, error) {
	fromText, toText, _ := strings.Cut(text, "-")
	from, err1 := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(fromText)), "0x"), 16, 16)
	to, err2 := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(toText)), "0x"), 16, 16)
	switch {
	case errors.Join(err1, err2) != nil:
		return 0, 0, errors.New("enter both ends of the range as 4-digit hex, for example 1000 and 10FF")
	case to < from:
		return 0, 0, errors.New("the range ends before it starts")
	case to-from >= discoveryLimit:
		return 0, 0, fmt.Errorf("a run covers at most %d identifiers; split the range", discoveryLimit)
	}
	return uint16(from), uint16(to), nil
}

// discover reads every identifier from..to in the module with service 0x22 only. Without a WiCAN client it answers
// from the Signal Map samples, so Try Demo finds the captured records.
func discover(bus *wican.Client, module string, from, to uint16, samples []signalEntry, progress func(discoveryRun)) discoveryRun {
	run := discoveryRun{Module: module, From: fmt.Sprintf("0x%04X", from), To: fmt.Sprintf("0x%04X", to),
		Time: time.Now().Format(time.RFC3339), Total: int(to-from) + 1, Running: true}
	read := func(id uint16) ([]byte, error) {
		data, err := demoSample(samples, module, fmt.Sprintf("0x%04X", id))
		if err != nil {
			return nil, wican.MainBodyNRC(0x31)
		}
		return data, nil
	}
	if bus != nil {
		route, err := discoveryRoute(module)
		if err != nil {
			run.Error, run.Running = err.Error(), false
			return run
		}
		run.Route = route.String()
		read = func(id uint16) ([]byte, error) { return bus.ReadRouteDataID(route, id) }
	}
	catalog := map[string]bool{}
	for _, m := range loadModules() {
		if m.Name == module {
			for _, f := range m.Fields {
				catalog[strings.ToUpper(strings.TrimPrefix(f.DID, "0x"))] = true
			}
		}
	}
	discoveryStop.Store(false)
	silent := 0
	for id := uint32(from); id <= uint32(to); id++ {
		if discoveryStop.Load() {
			run.Error = fmt.Sprintf("Stopped after %d of %d identifiers.", run.Done, run.Total)
			break
		}
		data, err := read(uint16(id))
		run.Done++
		if errors.Is(err, diag.ErrNoReply) {
			silent++
		} else {
			silent = 0
		}
		if silent >= discoverySilence {
			run.Error = fmt.Sprintf("Stopped at 0x%04X: %d identifiers in a row got no reply. Check the ignition is on and the adapter is connected.", id, silent)
			break
		}
		kept, meaning := discoveryOutcome(err)
		if kept {
			status, detail := readStatus(data, err)
			if meaning != "" {
				detail = meaning
			}
			name := fmt.Sprintf("0x%04X", id)
			if catalog[name[2:]] {
				detail = "In catalog · " + detail
			} else {
				detail = "Not in catalog · " + detail
			}
			run.Rows = append(run.Rows, evidenceReading{Module: module, Name: name, Status: status, Detail: detail})
		}
		if progress != nil && (kept || run.Done%16 == 0) {
			progress(run)
		}
	}
	run.Running = false
	return run
}
