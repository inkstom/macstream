package main

import (
	"fmt"
	"strconv"
	"strings"

	"macstream/internal/tse"
)

func faultTitle(kind string) string {
	switch kind {
	case "DTCMon":
		return "Phase 4 codes"
	case "PreFFD":
		return "Predictive freeze frames"
	default:
		return "Phase 5 codes"
	}
}

type faultView struct {
	name, layout string
	occurrence   int
}

func faultViews(r *tse.FaultReport) []faultView {
	var views []faultView
	if r.Kind == "DTCMon" {
		views = []faultView{{"Enhanced", "enhanced4", -1}, {"Generic", "generic4", -1}}
		if len(r.First.Codes) == 0 && len(r.Second.Codes) > 0 {
			views[0], views[1] = views[1], views[0]
		}
	} else {
		if r.Kind == "DTCP5" {
			views = append(views, faultView{"Enhanced", "enhanced5", -1})
		}
		views = append(views, faultView{"All freeze frames", "freeze", -1}, faultView{"Changed fields", "freeze", -2})
	}
	views = append(views, faultView{"Report details", "faultDetails", -1})
	if len(r.Faults) == 0 && r.Kind != "DTCMon" {
		views[0], views[len(views)-1] = views[len(views)-1], views[0]
	}
	for i, f := range r.Faults {
		if i == 1000 {
			break
		}
		views = append(views, faultView{fmt.Sprintf("%d. %.60s · Freeze frame", i+1, f.Code), "freeze", i})
	}
	return views
}

func statusMark(yes bool) string {
	if yes {
		return "X"
	}
	return ""
}
func savedCell(text string) string {
	cell, _, _ := strings.Cut(text, "\x00")
	return cell
}

func faultPage(r *tse.FaultReport, filter int) recordingPage {
	views := faultViews(r)
	if filter < -1 || filter+1 >= len(views) {
		return recordingPage{Error: "Unknown fault view."}
	}
	view := views[filter+1]
	summary := reportSummary(fmt.Sprintf("%s   ·   ECU %04d", faultTitle(r.Kind), r.ECU), r.RecordedAt())
	p := reportPage(summary, func(add func(reportLine)) {
		switch view.layout {
		case "enhanced5":
			for _, row := range r.Enhanced {
				f := r.Faults[row.Indices[0]]
				add(reportLine{Code: f.Code, Label: f.Name, Detail: f.Detail, Status1: statusMark(row.Confirmed), Status2: statusMark(row.Pending), Status3: statusMark(row.Failed), Value: strconv.Itoa(len(row.Indices))})
			}
		case "enhanced4", "generic4":
			list := r.First
			if view.layout == "generic4" {
				list = r.Second
			}
			for _, c := range list.Codes {
				line := reportLine{Code: c.Code, Label: c.Name, Detail: c.Memo, Status1: savedCell(c.Texts[0]), Status2: savedCell(c.Texts[1])}
				if view.layout == "generic4" {
					line.Status2 = savedCell(c.Texts[2])
					line.Status3 = savedCell(c.Texts[3])
				}
				add(line)
			}
		case "freeze":
			for i, f := range r.Faults {
				if view.occurrence >= 0 && i != view.occurrence {
					continue
				}
				for _, fields := range [][]tse.FaultField{f.Fields, f.Slots} {
					for _, field := range fields {
						if view.occurrence == -2 && !changedField(field) {
							continue
						}
						label := fmt.Sprintf("%d · %s", field.ID, field.Label)
						if field.Slot != nil {
							label = fmt.Sprintf("Slot %d · %s", *field.Slot, label)
						}
						if len(field.Samples) == 0 {
							add(reportLine{Code: f.Code, Label: label, Source: "—", Detail: "No sample", Unit: field.Unit})
						}
						for j, x := range field.Samples {
							add(reportLine{Code: f.Code, Label: label, Source: fmt.Sprintf("%d · %d", i+1, j+1), Detail: x.Text, Value: fmt.Sprint(x.Raw), Unit: field.Unit})
						}
					}
				}
			}
		case "faultDetails":
			faultDetails(r, add)
		}
	})
	p.Layout = view.layout
	for _, choice := range views {
		p.Filters = append(p.Filters, choice.name)
	}
	if len(p.Report) == 0 {
		if view.occurrence == -2 {
			p.Summary += "   ·   No observed changes"
		} else {
			p.Summary += "   ·   No saved rows in this view"
		}
	} else if view.layout == "freeze" {
		p.Summary += "   ·   Sample = occurrence · position"
	}
	if len(r.Faults) > 1000 {
		p.Summary += "   ·   First 1,000 filters shown"
	}
	return p
}

func changedField(field tse.FaultField) bool {
	for i, x := range field.Samples {
		if i > 0 && (x.Raw != field.Samples[0].Raw || x.Text != field.Samples[0].Text) {
			return true
		}
	}
	return false
}

func faultDetails(r *tse.FaultReport, add func(reportLine)) {
	add(reportLine{Source: "Report", Label: r.Name, Detail: r.Text})
	for i, f := range r.Faults {
		add(reportLine{Source: fmt.Sprintf("Occurrence %d", i+1), Code: f.Code, Label: f.Name, Detail: f.Detail, Value: fmt.Sprintf("0x%06X", f.Packed)})
		add(reportLine{Source: "Type · status", Code: f.Code, Value: fmt.Sprintf("0x%X · 0x%X", f.Type, f.Status)})
	}
	fields := func(source, code string, rows []tse.FaultField) {
		for _, d := range rows {
			label := fmt.Sprint(d.ID)
			if d.Descriptor != nil && d.Descriptor.Texts[0] != "" {
				label += reportSuffix(d.Descriptor.Texts[0])
			}
			if len(d.Samples) == 0 {
				add(reportLine{Source: source, Code: code, Label: label})
			}
			for _, x := range d.Samples {
				add(reportLine{Source: source, Code: code, Label: label, Detail: x.Text, Value: fmt.Sprint(x.Raw)})
			}
		}
	}
	for _, x := range r.Permanent {
		add(reportLine{Source: "Permanent", Code: x.Code, Label: x.Name, Detail: x.Memo})
		fields("Permanent data", x.Code, x.Descriptors)
	}
	names := func(list []tse.NamedRow) {
		for _, n := range list {
			add(reportLine{Source: "Saved list", Label: n.Name, Detail: n.Text})
		}
	}
	for i, list := range []*tse.FaultLists{r.First, r.Second} {
		if list == nil {
			continue
		}
		source := []string{"Enhanced", "Generic"}[i]
		if r.Kind == "DTCP5" {
			source = "Stored code"
		}
		for _, x := range list.Codes {
			add(reportLine{Source: source, Code: x.Code, Label: x.Name, Detail: x.Memo})
			for _, item := range x.Items {
				add(reportLine{Source: "Item", Code: x.Code, Label: item.Name, Detail: item.Text})
			}
		}
		for _, groups := range [][]tse.DescriptorGroup{list.First, list.Second, list.Third} {
			for _, g := range groups {
				fields("Descriptor", "", g.Descriptors)
			}
		}
		names(list.Names)
	}
	for i, list := range r.Auxiliary {
		source := fmt.Sprintf("Auxiliary %d", i+1)
		for _, x := range list.Items {
			add(reportLine{Source: source, Label: x.Name, Value: fmt.Sprint(x.Number)})
		}
		for _, g := range list.Groups {
			fields(source, "", g.Details)
		}
	}
	for i, group := range r.Type4 {
		fields(fmt.Sprintf("Detail list %d", i+1), "", group)
	}
	names(r.Custom)
}
