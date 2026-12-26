package main

import (
	"fmt"
	"macstream/internal/tse"
)

func reportSuffix(s string) string {
	if s == "" {
		return ""
	}
	return " · " + s
}

func reportTitle(kind string, index int, name string) string {
	return fmt.Sprintf("%s %d", kind, index+1) + reportSuffix(name)
}

func reportSummary(title, clock string) string {
	if clock == "" {
		return title
	}
	return title + "   ·   Report time " + clock
}

// Select by position so repeated names and numbers stay independent. Bound
// native menu size separately from the table, even for many empty groups.
type reportFilter struct {
	choices  []string
	selected int
	count    int
}

func (f *reportFilter) include(name string) bool {
	i := f.count
	f.count++
	if i < 1000 {
		f.choices = append(f.choices, fmt.Sprintf("%d. %.100s", i+1, name))
	}
	return f.selected == -1 || f.selected == i
}

func (f reportFilter) finish(page recordingPage, layout string) recordingPage {
	page.Layout = layout
	if f.count > 0 {
		page.Filters = f.choices
	}
	if f.count > 1000 {
		page.Summary += "   ·   First 1,000 filters shown"
	}
	return page
}

func busPage(r *tse.CANReport, filter int) recordingPage {
	f := reportFilter{choices: []string{"All lists"}, selected: filter}
	p := reportPage(reportSummary("Saved CAN Bus Check", r.RecordedAt()), func(add func(reportLine)) {
		if filter == -1 {
			add(reportLine{Source: "Report", Label: r.Name, Detail: r.Text})
		}
		for _, g := range r.First {
			if !f.include("List 1" + reportSuffix(g.Name)) {
				continue
			}
			add(reportLine{Source: "List 1", Label: g.Name, Value: fmt.Sprint(g.Number)})
			for _, m := range g.Members {
				add(reportLine{Source: "Member", Label: m.Name, Detail: fmt.Sprintf("%d · %d · %d", m.Value, m.Flag, m.Word), Value: fmt.Sprint(m.Number)})
			}
		}
		for _, g := range r.Second {
			if !f.include("List 2" + reportSuffix(g.Name)) {
				continue
			}
			add(reportLine{Source: "List 2", Label: g.Name, Detail: g.Text, Value: fmt.Sprint(g.Numbers)})
			for _, m := range g.Members {
				add(reportLine{Source: "Member", Label: m.Name, Detail: m.Text, Value: fmt.Sprint(m.Numbers)})
			}
		}
		if len(r.Third) > 0 && f.include("List 3") {
			for _, x := range r.Third {
				add(reportLine{Source: "List 3", Label: x.Name, Detail: fmt.Sprint(x.Values), Value: fmt.Sprint(x.Numbers)})
			}
		}
		if filter == -1 {
			for _, s := range r.Texts {
				add(reportLine{Source: "Saved text", Label: s})
			}
		}
	})
	return f.finish(p, "bus")
}

func communicationPage(r *tse.CANReport, filter int) recordingPage {
	f := reportFilter{choices: []string{"All reporting systems"}, selected: filter}
	p := reportPage(reportSummary("Saved Communication Malfunction", r.RecordedAt()), func(add func(reportLine)) {
		for _, s := range r.Systems {
			if !f.include(s.Name) {
				continue
			}
			for _, fault := range s.Faults {
				add(reportLine{Source: s.Name, Code: fault.Code, Label: fault.Display})
			}
		}
	})
	if len(p.Report) == 0 {
		p.Summary += "   ·   No saved communication codes"
	}
	return f.finish(p, "communication")
}

func operationPage(r *tse.OperationHistory, filter int) recordingPage {
	f := reportFilter{choices: []string{"All operation groups"}, selected: filter}
	title := fmt.Sprintf("Saved Operation History   ·   ECU %04d", r.ECU)
	p := reportPage(reportSummary(title, r.RecordedAt()), func(add func(reportLine)) {
		if filter == -1 {
			add(reportLine{Source: "Report", Label: r.Name, Detail: r.Text})
			for _, m := range r.Metadata {
				add(reportLine{Source: "Metadata", Label: m.Name, Detail: m.Text, Value: fmt.Sprint(m.Number)})
			}
		}
		show := func(name string, groups []tse.OperationGroup) {
			for _, g := range groups {
				if !f.include(name + reportSuffix(g.Name)) {
					continue
				}
				add(reportLine{Source: name, Label: g.Name, Value: fmt.Sprint(g.Numbers)})
				for i, item := range g.Items {
					row := reportLine{Source: fmt.Sprintf("Entry %d", i+1), Label: item.Name, Detail: item.Text, Code: item.Note, Value: fmt.Sprint(item.Number)}
					if item.Value != nil {
						row.Value += fmt.Sprintf(" · %d", *item.Value)
					}
					add(row)
					if item.Details != nil {
						for _, s := range item.Details {
							if t := s.Detail.Texts; t != [3]string{} {
								add(reportLine{Source: "Entry detail", Label: t[0], Detail: t[1], Code: t[2]})
							}
						}
					}
				}
			}
		}
		show("Standard", r.Groups)
		show("Extended", r.Extended)
	})
	return f.finish(p, "operation")
}
