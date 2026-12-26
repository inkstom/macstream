package main

import (
	"fmt"
	"strconv"
	"strings"

	"macstream/internal/tse"
)

func monitorTitle(a *tse.Capture, owner uint32, settings bool) string {
	kind := "Fuel consumption"
	if a.Scope != nil {
		kind = "Oscilloscope"
	}
	if settings {
		if a.Scope != nil {
			kind = "Scope settings"
		} else {
			kind = "Fuel monitor series"
		}
	}
	return reportTitle(kind, a.Index, fmt.Sprintf("ECU %04d", owner)) + reportSuffix(a.Name)
}

func hasRecordedSamples(a *tse.Capture) bool {
	for _, s := range a.Systems {
		for _, signal := range s.Signals {
			if len(signal.Samples) > 0 {
				return true
			}
		}
	}
	return false
}

func monitorPage(a *tse.Capture, filter int) recordingPage {
	title := "Saved fuel monitor"
	if a.Scope != nil {
		title = "Saved oscilloscope"
	}
	f := reportFilter{choices: []string{"All settings"}, selected: filter}
	p := reportPage(reportSummary(title, a.RecordedAt()), func(add func(reportLine)) {
		if filter == -1 {
			add(reportLine{Source: "Capture", Label: a.Name, Detail: a.Text})
		}
		if fuel := a.Fuel; fuel != nil {
			f.choices[0] = "All series"
			if filter == -1 {
				add(reportLine{Source: "Monitor", Value: fmt.Sprint(fuel.Number)})
				for i, d := range []tse.MonitorDescriptor{fuel.First, fuel.Second} {
					add(reportLine{Source: fmt.Sprintf("Descriptor %d", i+1), Label: d.Texts[0], Detail: d.Texts[1], Value: d.Texts[2]})
				}
			}
			for i, series := range fuel.Series {
				name := fmt.Sprintf("Series %d", i+1)
				if !f.include(name) {
					continue
				}
				if len(series) == 0 {
					add(reportLine{Source: name, Label: "No values"})
				}
				for j, v := range series {
					text := v.String()
					if !v.Finite() {
						text = "Bits · " + text
					}
					add(reportLine{Source: name, Label: fmt.Sprintf("Value %d", j+1), Detail: text})
				}
			}
			return
		}
		s := a.Scope
		if f.include("Channel ranges") {
			for _, r := range s.Ranges {
				line := reportLine{Source: fmt.Sprintf("Channel %d", r.Channel), Label: "Unmapped range", Value: fmt.Sprint(r.Value)}
				if r.Unit != "" {
					line.Label = fmt.Sprintf("%d to %d %s", r.Minimum, r.Maximum, r.Unit)
					line.Detail = fmt.Sprintf("Preference %d · Item %d", r.Preference, r.Item)
				}
				add(line)
			}
		}
		if filter == -1 {
			for _, l := range s.Labels {
				add(reportLine{Source: "Label", Label: l.Name, Value: fmt.Sprint(l.Number)})
			}
			for i, row := range s.Settings {
				add(reportLine{Source: fmt.Sprintf("Setting %d", i+1), Detail: fmt.Sprint(row)})
			}
			add(reportLine{Source: "Values", Detail: fmt.Sprint(s.Values)})
		}
		for i, d := range s.Details {
			if !f.include(d.Name) {
				continue
			}
			add(reportLine{Source: fmt.Sprintf("Detail %d", i+1), Label: d.Name, Detail: d.Text, Value: fmt.Sprint(d.Number)})
			for j, b := range d.Buffers {
				add(reportLine{Source: "Buffer", Label: []string{"Frame layout", "Signal definitions", "Packet data"}[j], Detail: fmt.Sprintf("Offset %d", b.Offset), Value: fmt.Sprintf("%d bytes", b.Length)})
			}
		}
	})
	if !hasRecordedSamples(a) {
		p.Summary += "   ·   No recorded samples"
	}
	return f.finish(p, "monitor")
}

func behaviorTitle(r *tse.BehaviorReport) string {
	scope := "Common"
	if r.DirectoryIndex != nil {
		scope = fmt.Sprintf("ECU %04d", r.ECU)
	}
	return reportTitle("Behavior history", r.Index, scope) + reportSuffix(r.Name)
}

func behaviorPage(r *tse.BehaviorReport, filter int) recordingPage {
	f := reportFilter{choices: []string{"All occurrences"}, selected: filter}
	p := reportPage(reportSummary("Saved behavior history", r.RecordedAt()), func(add func(reportLine)) {
		if filter == -1 {
			add(reportLine{Source: "Report", Label: r.Name, Detail: r.Text, Value: fmt.Sprint(r.Number)})
			for i, pair := range r.Pairs {
				add(reportLine{Source: fmt.Sprintf("Pair %d", i+1), Label: fmt.Sprint(pair[0]), Value: fmt.Sprint(pair[1])})
			}
			for i, group := range r.Groups {
				for j, x := range group {
					if x.Texts != [3]string{} {
						add(reportLine{Source: fmt.Sprintf("Group %d · %d", i+1, j+1), Label: x.Texts[0], Detail: x.Texts[1], Value: x.Texts[2]})
					}
				}
			}
		}
		for i, code := range r.Codes {
			if !f.include(code.Code + reportSuffix(code.Name)) {
				continue
			}
			add(reportLine{Source: fmt.Sprintf("Occurrence %d", i+1), Code: code.Code, Label: code.Name, Value: fmt.Sprint(code.Number)})
			for _, field := range code.Fields {
				label := field.Descriptor.Texts[0]
				if label == "" {
					label = fmt.Sprintf("Field %d", field.Word)
				}
				if len(field.Values) == 0 {
					add(reportLine{Source: "Field", Code: code.Code, Label: label, Detail: "No saved values"})
				}
				for j, x := range field.Values {
					add(reportLine{Source: fmt.Sprintf("Sample %d", j+1), Code: code.Code, Label: label, Detail: x.Text, Value: fmt.Sprint(x.Flag)})
				}
			}
		}
		for _, table := range r.Tables {
			if !f.include("Table" + reportSuffix(table.Name)) {
				continue
			}
			add(reportLine{Source: "Table", Label: table.Name, Value: fmt.Sprint(table.Number)})
			for i, row := range table.Rows {
				add(reportLine{Source: fmt.Sprintf("Row %d", i+1), Label: row.Name, Detail: row.Text})
				for j, g := range row.Groups {
					add(reportLine{Source: fmt.Sprintf("Group %d", j+1), Label: g.Name, Detail: g.Text, Value: fmt.Sprint(g.Number)})
				}
			}
		}
	})
	return f.finish(p, "behavior")
}

func errorPage(r *tse.ErrorReport, filter int) recordingPage {
	// Only use recorded names as display strings. No attachment is opened.
	p := reportPage(reportSummary("Saved error report "+strconv.FormatUint(uint64(r.Number), 10), r.RecordedAt()), func(add func(reportLine)) {
		if filter != 0 {
			for _, group := range []struct {
				name string
				rows []tse.Attachment
			}{
				{"Screenshot", r.Screenshots}, {"Fixed", r.Fixed[:]}, {"VIM log", []tse.Attachment{r.Log}}, {"Additional", r.Others},
			} {
				for _, a := range group.rows {
					add(reportLine{Source: group.name, Label: a.Name, Detail: fmt.Sprint(a.Offset), Value: fmt.Sprint(a.Length)})
				}
			}
			return
		}
		for i, group := range [][]string{r.Header[:], r.Texts[:], r.FirstTexts[:], r.SecondTexts[:], r.ThirdTexts[:]} {
			for j, text := range group {
				if text != "" {
					add(reportLine{Source: fmt.Sprintf("Text %d · %d", i+1, j+1), Label: text})
				}
			}
		}
		for i, raw := range [][]byte{r.CountryCode[:], r.CountryDescription[:]} {
			text, _, _ := strings.Cut(string(raw), "\x00")
			if text != "" {
				add(reportLine{Source: []string{"Country", "Description"}[i], Label: text})
			}
		}
	})
	p.Filters = []string{"Attachment inventory", "Report metadata"}
	p.Layout = "attachments"
	if filter == 0 {
		p.Layout = "errorText"
	}
	return p
}
