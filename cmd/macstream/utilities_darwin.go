package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"

	"macstream/internal/diag"
	"macstream/internal/wican"
)

type clearResult struct {
	Module, Address, Result string
}

type busFrame struct {
	ID       string
	Length   int
	Frames   int
	Rate     float64 // frames per second over the listening window
	Changing string  // zero-based data bytes that took more than one value, or "" when every byte held still
}

// clearTargets turns the UI's comma-separated module addresses into the scanned modules they name.
// Only addresses from the last scan are accepted; the powertrain's three code lists share one ECU.
func clearTargets(list string, modules []diag.Module) ([]diag.Module, error) {
	byAddress := map[string]diag.Module{}
	for _, m := range modules {
		if _, seen := byAddress[m.Address]; !seen {
			byAddress[m.Address] = m
		}
	}
	var targets []diag.Module
	seen := map[string]bool{}
	for _, address := range strings.Split(list, ",") {
		address = strings.TrimSpace(address)
		m, ok := byAddress[address]
		if !ok {
			return nil, fmt.Errorf("module %q wasn't in the last scan", address)
		}
		if !seen[address] {
			seen[address] = true
			targets = append(targets, m)
		}
	}
	if len(targets) == 0 {
		return nil, errors.New("no modules chosen")
	}
	return targets, nil
}

func parseAddress(text string) (uint32, error) {
	value, err := strconv.ParseUint(strings.TrimPrefix(text, "0x"), 16, 32)
	return uint32(value), err
}

// clearCodes clears each target in turn and stops at the first refusal, so a running engine stops them all.
func clearCodes(session diag.Session, targets []diag.Module, profile string) []clearResult {
	var results []clearResult
	for i, m := range targets {
		name := m.Name
		if m.Address == fmt.Sprintf("0x%X", session.Address) {
			name = "Powertrain ECU"
		}
		result := clearResult{Module: name, Address: m.Address, Result: "Cleared"}
		var err error
		bus, routed := unwrap(session.Bus).(*wican.Client)
		if profile != "tundra" && profile != "other" && m.Address != fmt.Sprintf("0x%X", session.Address) {
			err = errors.New("standard OBD-II only covers the powertrain")
		} else if c, ok := checkModuleAt(m.Address); ok && routed && profile == "tundra" {
			if err = session.EngineOff(); err == nil {
				err = bus.ClearRouteCodes(c.Route)
			}
		} else {
			var address uint32
			if address, err = parseAddress(m.Address); err == nil {
				err = session.ClearCodes(address)
			}
		}
		if err != nil {
			result.Result = "Not cleared: " + err.Error()
		}
		results = append(results, result)
		if errors.Is(err, diag.ErrEngineRunning) {
			for _, rest := range targets[i+1:] {
				results = append(results, clearResult{Module: rest.Name, Address: rest.Address, Result: "Not cleared: stopped because the engine is running"})
			}
			break
		}
	}
	return results
}

func busFrames(observed map[string]observedFrame, seconds int) []busFrame {
	var frames []busFrame
	for key, o := range observed {
		id, width, _ := strings.Cut(key, "/")
		length, _ := strconv.Atoi(width)
		var changing []string
		for i := 0; i+2 <= len(o.AlwaysSet) && i+2 <= len(o.AlwaysClear); i += 2 {
			set, _ := strconv.ParseUint(o.AlwaysSet[i:i+2], 16, 8)
			clear, _ := strconv.ParseUint(o.AlwaysClear[i:i+2], 16, 8)
			if set|clear != 0xFF {
				changing = append(changing, strconv.Itoa(i/2))
			}
		}
		frames = append(frames, busFrame{ID: id, Length: length, Frames: o.Count,
			Rate: math.Round(float64(o.Count)/float64(seconds)*10) / 10, Changing: strings.Join(changing, ", ")})
	}
	sort.Slice(frames, func(i, j int) bool {
		if len(frames[i].ID) != len(frames[j].ID) {
			return len(frames[i].ID) < len(frames[j].ID)
		}
		if frames[i].ID != frames[j].ID {
			return frames[i].ID < frames[j].ID
		}
		return frames[i].Length < frames[j].Length
	})
	return frames
}

// demoCANTraffic is simulated SLCAN text in the form the WiCAN monitor streams, so the demo runs the same parser.
func demoCANTraffic(seconds int) string {
	var b strings.Builder
	for _, f := range []struct {
		id    string
		hertz int
		data  func(n int) string
	}{
		{"0B4", 50, func(n int) string { return fmt.Sprintf("00000000%04X00%02X", 1200+n%40, n%256) }},
		{"2C4", 20, func(n int) string { return fmt.Sprintf("%04X0000000000%02X", 2800+n%200, n%16) }},
		{"3B7", 10, func(int) string { return "0000000000000000" }},
		{"620", 2, func(n int) string { return fmt.Sprintf("10%02X000000000000", n%2*0x80) }},
	} {
		for n := 0; n < f.hertz*seconds; n++ {
			fmt.Fprintf(&b, "t%s8%s\n", f.id, f.data(n))
		}
	}
	return b.String()
}

func aboutText() string {
	build := "Development build"
	if info, ok := debug.ReadBuildInfo(); ok {
		settings := map[string]string{}
		for _, s := range info.Settings {
			settings[s.Key] = s.Value
		}
		if revision := settings["vcs.revision"]; len(revision) >= 7 {
			build = "Build " + revision[:7]
			if settings["vcs.modified"] == "true" {
				build += " with local changes"
			}
			if t, err := time.Parse(time.RFC3339, settings["vcs.time"]); err == nil {
				build += " · committed " + t.Local().Format("Jan 2, 2006")
			}
		}
		build += " · " + info.GoVersion
	}
	lines := []string{build}
	for _, driver := range []struct {
		name string
		kwp  bool
	}{{"J2534 CAN driver", false}, {"Mini-VCI K-line driver", true}} {
		path := localDriver(driver.kwp)
		if path == "" {
			lines = append(lines, driver.name+": not found")
			continue
		}
		shown := path
		if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+"/") {
			shown = "~" + path[len(home):]
		}
		line := driver.name + ": " + shown
		if info, err := os.Stat(path); err == nil {
			line += " · " + info.ModTime().Format("Jan 2, 2006")
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
