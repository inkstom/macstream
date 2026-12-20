package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"macstream/internal/diag"
	"macstream/internal/vin"
)

// savedSession is one health check, Signal Map read, evidence run or identifier discovery, stored as JSON in sessionDir.
type savedSession struct {
	File         string `json:",omitempty"` // filled in when listed or loaded, never stored
	Summary      string `json:",omitempty"` // filled in when listed
	Kind, Title  string
	Name         string `json:",omitempty"` // the user's own name for the session, from Rename Session…
	VIN, Adapter string
	Demo         bool
	Time         string
	Previous     string            `json:",omitempty"` // the read this one was compared with
	Changes      int               `json:",omitempty"`
	Modules      []diag.Module     `json:",omitempty"`
	Rows         []evidenceReading `json:",omitempty"`
}

var sessionTitles = map[string]string{"scan": "Health Check", "signal-map": "Signal Map", "evidence": "ECU Evidence", "discovery": "Identifier Discovery"}

// sessionDir is a variable so tests can use a temporary folder.
var sessionDir = func() (string, error) {
	base, err := os.UserConfigDir() // ~/Library/Application Support on macOS
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "MacStream", "Sessions"), nil
}

// record saves the session and notes its file, or the error, in the view state.
func record(state *viewState, s savedSession) {
	s.Title, s.VIN, s.Adapter, s.Demo = sessionTitles[s.Kind], state.VIN, state.Adapter, state.Demo
	name, err := saveSession(s)
	if err != nil {
		state.SaveError = "Couldn't save the " + s.Title + ": " + err.Error()
		return
	}
	if state.Saved == nil {
		state.Saved = map[string]string{}
	}
	state.Saved[s.Kind], state.SaveError = name, ""
}

func saveSession(s savedSession) (string, error) {
	dir, err := sessionDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	stamp, err := time.Parse(time.RFC3339, s.Time)
	if err != nil {
		return "", err
	}
	s.File, s.Summary = "", ""
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return "", err
	}
	base := stamp.Format("2006-01-02 15.04.05") + " " + s.Kind
	for n := 1; n < 100; n++ {
		name := base + ".json"
		if n > 1 {
			name = fmt.Sprintf("%s %d.json", base, n)
		}
		// O_EXCL so a read in the same second never replaces an earlier one.
		file, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = file.Write(data)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		return name, err
	}
	return "", errors.New("too many sessions saved in the same second")
}

// renameSession stores a name for a saved session; an empty name removes it.
func renameSession(file, name string) error {
	s, err := loadSession(file)
	if err != nil {
		return err
	}
	path, err := sessionPath(file)
	if err != nil {
		return err
	}
	s.File, s.Name = "", strings.Join(strings.Fields(name), " ")
	if runes := []rune(s.Name); len(runes) > 80 {
		s.Name = string(runes[:80])
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	// Write beside the session and rename over it, so a failed write never leaves half a file.
	temp, err := os.CreateTemp(filepath.Dir(path), ".rename-*")
	if err != nil {
		return err
	}
	_, err = temp.Write(data)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp.Name(), path)
	}
	if err != nil {
		os.Remove(temp.Name())
	}
	return err
}

// sessionPath resolves a session name from the UI; only plain file names inside sessionDir are accepted.
func sessionPath(name string) (string, error) {
	if name == "" || filepath.Base(name) != name || !strings.HasSuffix(name, ".json") {
		return "", fmt.Errorf("invalid session name %q", name)
	}
	dir, err := sessionDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func loadSession(name string) (savedSession, error) {
	var s savedSession
	path, err := sessionPath(name)
	if err != nil {
		return s, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, err
	}
	s.File = name
	return s, nil
}

// listSessions returns every readable session, newest first, without its rows.
func listSessions() []savedSession {
	dir, err := sessionDir()
	if err != nil {
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	var list []savedSession
	for _, path := range files {
		s, err := loadSession(filepath.Base(path))
		if err != nil {
			continue // a partly written or foreign file is skipped, not fatal
		}
		s.Summary = summarize(s)
		s.Modules, s.Rows = nil, nil
		list = append(list, s)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Time != list[j].Time {
			return list[i].Time > list[j].Time
		}
		return list[i].File > list[j].File
	})
	return list
}

func summarize(s savedSession) string {
	if s.Kind == "scan" {
		codes := 0
		for _, m := range s.Modules {
			codes += len(m.Codes)
		}
		return plural(len(s.Modules), "module") + " · " + plural(codes, "trouble code")
	}
	text := plural(len(s.Rows), "record")
	if s.Previous != "" {
		text += fmt.Sprintf(" · %d changed", s.Changes)
	}
	return text
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// sessionRows gives every kind the same row form, so one view, diff and CSV cover all of them.
func sessionRows(s savedSession) []evidenceReading {
	if len(s.Modules) == 0 {
		return append([]evidenceReading(nil), s.Rows...)
	}
	var rows []evidenceReading
	for _, m := range s.Modules {
		rows = append(rows, evidenceReading{Module: m.Name, Name: "Module response", Status: m.Result, Detail: m.Address})
		for _, code := range m.Codes {
			rows = append(rows, evidenceReading{Module: m.Name, Name: code.Code, Status: code.Status, Detail: code.Detail})
		}
	}
	return rows
}

// viewSession returns one session as rows, or, given two of the same kind, the newer one compared with the older.
func viewSession(first, second string) (savedSession, error) {
	newer, err := loadSession(first)
	if err != nil || second == "" {
		newer.Rows, newer.Modules = sessionRows(newer), nil
		return newer, err
	}
	older, err := loadSession(second)
	if err != nil {
		return newer, err
	}
	if older.Kind != newer.Kind {
		return newer, errors.New("only sessions of the same kind can be compared")
	}
	if older.Time > newer.Time {
		older, newer = newer, older
	}
	return compareSessions(older, newer), nil
}

func compareSessions(older, newer savedSession) savedSession {
	previous, rows := sessionRows(older), sessionRows(newer)
	for i := range rows {
		rows[i].Change = ""
	}
	changes := compareEvidence(previous, rows)
	key := func(r evidenceReading) string { return r.Module + "\x00" + r.Name }
	inOlder, inNewer := map[string]bool{}, map[string]bool{}
	for _, r := range previous {
		inOlder[key(r)] = true
	}
	for i := range rows {
		inNewer[key(rows[i])] = true
		if !inOlder[key(rows[i])] {
			rows[i].Change = "New in this session"
			changes++
		}
	}
	for _, r := range previous {
		if !inNewer[key(r)] {
			rows = append(rows, evidenceReading{Module: r.Module, Name: r.Name, Evidence: r.Evidence, Change: "Gone · was " + r.Status})
			changes++
		}
	}
	newer.Rows, newer.Modules, newer.Previous, newer.Changes = rows, nil, older.Time, changes
	return newer
}

func sessionReport(s savedSession) string {
	var b strings.Builder
	if s.Name != "" {
		fmt.Fprintf(&b, "MacStream · %s · %s\n", s.Name, s.Title)
	} else {
		fmt.Fprintf(&b, "MacStream · %s\n", s.Title)
	}
	if s.Demo {
		b.WriteString("Simulated data\n")
	} else {
		b.WriteString("Vehicle data\n")
	}
	fmt.Fprintf(&b, "%s\n", s.Adapter)
	if s.VIN != "" {
		fmt.Fprintf(&b, "VIN: %s\n", s.VIN)
	}
	fmt.Fprintf(&b, "Time: %s\n", s.Time)
	if s.Previous != "" {
		fmt.Fprintf(&b, "Compared with %s · %d changed\n", s.Previous, s.Changes)
	}
	// Grouped by module, one record per line with its reading indented below, so it reads well pasted or printed.
	for _, m := range s.Modules {
		fmt.Fprintf(&b, "\n%s (%s) — %s\n", m.Name, m.Address, m.Result)
		for _, code := range m.Codes {
			fmt.Fprintf(&b, "  %s · %s\n", code.Code, code.Status)
			if code.Detail != "" {
				fmt.Fprintf(&b, "      %s\n", code.Detail)
			}
			for _, line := range code.FreezeFrame {
				fmt.Fprintf(&b, "      %s\n", line)
			}
		}
	}
	if len(s.Modules) == 0 {
		module := "\x00"
		for _, r := range s.Rows {
			if r.Module != module {
				module = r.Module
				fmt.Fprintf(&b, "\n%s\n", module)
			}
			fmt.Fprintf(&b, "  %s\n", r.Name)
			var reading []string
			for _, field := range []string{r.Status, r.Detail, r.Evidence} {
				if field != "" {
					reading = append(reading, field)
				}
			}
			if len(reading) > 0 {
				fmt.Fprintf(&b, "      %s\n", strings.Join(reading, " · "))
			}
			if r.Change != "" {
				fmt.Fprintf(&b, "      %s\n", r.Change)
			}
		}
	}
	return b.String()
}

func sessionCSV(s savedSession) string {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	w.Write([]string{"Module", "Name", "Evidence", "Status", "Detail", "Change"})
	for _, r := range sessionRows(s) {
		w.Write([]string{r.Module, r.Name, r.Evidence, r.Status, r.Detail, r.Change})
	}
	w.Flush()
	return b.String()
}

// exportSession renders a saved session as "report" text, "public" text or "csv".
func exportSession(name, format string) (string, error) {
	s, err := loadSession(name)
	if err != nil {
		return "", err
	}
	switch format {
	case "csv":
		return sessionCSV(s), nil
	case "public":
		return publicReport(s), nil
	}
	return sessionReport(s), nil
}

// publicReport is the report for a public compatibility issue: the VIN keeps only its first
// 11 characters (model, year, plant), and the session name and time of day are dropped.
func publicReport(s savedSession) string {
	full := s.VIN
	s.VIN, s.Name = "", ""
	if len(s.Time) > 10 {
		s.Time = s.Time[:10]
	}
	if len(s.Previous) > 10 {
		s.Previous = s.Previous[:10]
	}
	report := sessionReport(s)
	if full == "" {
		return report
	}
	if vin.Decode(full).Valid {
		head, rest, _ := strings.Cut(report, "\n")
		report = head + "\nVIN: " + full[:11] + "******\n" + rest
	}
	// A VIN identifier read (0xF190, mode 09) shows the VIN again in a reading, as text or hex bytes.
	// shortcut: a VIN split across two readings isn't caught; the issue form asks people to read the report first.
	ascii := []byte(full)
	for _, form := range []string{full, fmt.Sprintf("% X", ascii), fmt.Sprintf("%X", ascii)} {
		report = strings.ReplaceAll(report, form, "[VIN removed]")
	}
	return report
}
