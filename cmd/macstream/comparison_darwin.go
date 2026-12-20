package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// Keep the payload local. Fits means only that all the field's bits were present.
type captureRecord struct {
	Status               string
	Response             string `json:",omitempty"`
	Fits, Short, Unknown []int  `json:",omitempty"`
}
type comparison struct {
	Category        int
	Module, Address string
	Counts          map[string]int
	Records         map[string]captureRecord
}

func compareCapture(raw []byte) (comparison, error) {
	var c struct {
		Addr, DDB string
		Reads     map[string]struct{ Status, Data string }
	}
	var report comparison
	if err := json.Unmarshal(raw, &c); err != nil {
		return report, err
	}
	if len(c.Reads) == 0 {
		return report, fmt.Errorf("empty capture")
	}
	var m catalogModule
	for _, candidate := range loadModules() {
		if c.DDB == "" || !strings.EqualFold(candidate.File, c.DDB) {
			continue
		}
		route, ok := moduleRoute(candidate.Name)
		if !ok || !strings.EqualFold(strings.ReplaceAll(strings.TrimPrefix(route.String(), "0x"), " ", ""), c.Addr) {
			continue
		}
		if m.Category != 0 {
			return report, fmt.Errorf("ambiguous ECU definition")
		}
		m = candidate
	}
	if m.Category == 0 {
		return report, fmt.Errorf("no matching module for this address and database")
	}
	report = comparison{m.Category, m.Name, c.Addr, map[string]int{}, map[string]captureRecord{}}
	fields := map[string][]int{}
	for i, f := range m.Fields {
		if f.DID != "" {
			id := strings.ToUpper(strings.TrimPrefix(f.DID, "0x"))
			fields[id] = append(fields[id], i)
		}
	}
	for key, r := range c.Reads {
		id := strings.ToUpper(key)
		if _, err := hex.DecodeString(key); err != nil || len(key) != 4 || report.Records[id].Status != "" {
			return comparison{}, fmt.Errorf("invalid or duplicate identifier")
		}
		row := captureRecord{}
		switch {
		case r.Status == "ok":
			data, err := hex.DecodeString(r.Data)
			if err != nil || len(data) == 0 {
				return comparison{}, fmt.Errorf("invalid response to %s", id)
			}
			row.Status = "reply"
			for _, index := range fields[id] {
				bits := m.Fields[index].Bits
				switch {
				case len(bits) != 2 || bits[0] < 0 || bits[1] < bits[0]:
					row.Unknown = append(row.Unknown, index)
				case bits[1]/8 >= len(data):
					row.Short = append(row.Short, index)
				default:
					row.Fits = append(row.Fits, index)
				}
			}
		case r.Status == "noreply":
			row.Status = "no reply"
		case strings.HasPrefix(r.Status, "nrc") && len(r.Status) == 5:
			if _, err := hex.DecodeString(r.Status[3:]); err != nil {
				return comparison{}, fmt.Errorf("invalid NRC for %s", id)
			}
			row.Status = "NRC " + strings.ToUpper(r.Status[3:])
		default:
			return comparison{}, fmt.Errorf("unknown read status for %s", id)
		}
		if len(fields[id]) == 0 {
			row.Response, row.Status = row.Status, "outside catalog"
		}
		report.Records[id] = row
	}
	for id := range fields {
		if report.Records[id].Status == "" {
			report.Records[id] = captureRecord{Status: "not sampled"}
		}
	}
	for _, row := range report.Records {
		report.Counts[row.Status]++
	}
	return report, nil
}

func compareFiles(paths []string, out io.Writer) error {
	if len(paths) == 0 {
		return fmt.Errorf("usage: MacStream --compare-captures dump.json [...]")
	}
	var reports []comparison
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		report, err := compareCapture(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		reports = append(reports, report)
	}
	return json.NewEncoder(out).Encode(reports)
}
