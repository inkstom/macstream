package main

import (
	"fmt"
	"strconv"

	"macstream/internal/tse"
)

type reportLine struct {
	ECU, Source, Code, Label, Detail, Value string
}

func healthPage(r tse.HealthReport) recordingPage {
	var page recordingPage
	entries, results := len(r.Lists[0])+len(r.Lists[1]), len(r.Results)
	listLabel, ecuLabel := "list entries", "ECU results"
	if entries == 1 {
		listLabel = "list entry"
	}
	if results == 1 {
		ecuLabel = "ECU result"
	}
	page.Summary = fmt.Sprintf("Saved Health Check   ·   %d %s   ·   %d %s", entries, listLabel, results, ecuLabel)
	// Labels and code text may repeat across thousands of sample rows.
	remaining := 4 << 20
	omitted := false
	appendLine := func(line reportLine) {
		remaining -= len(line.ECU) + len(line.Source) + len(line.Code) + len(line.Label) + len(line.Detail) + len(line.Value)
		if remaining < 0 || len(page.Report) >= 10000 {
			omitted = true
			return
		}
		page.Report = append(page.Report, line)
	}
	if r.HasPermanent != nil {
		indicator := "No"
		if *r.HasPermanent {
			indicator = "Yes"
		}
		page.Summary += "   ·   Permanent DTC indicator: " + indicator
	}
	for i, list := range r.Lists {
		for j, x := range list {
			appendLine(reportLine{Source: fmt.Sprintf("List %d · %d", i+1, j+1), Label: x.Text, Detail: x.Detail})
		}
	}
	for _, x := range r.Results {
		ecu := fmt.Sprintf("%04d", x.Category)
		source := "ECU result"
		if x.DirectoryIndex == nil {
			source = "Unmatched ECU"
		}
		appendLine(reportLine{ECU: ecu, Source: source, Label: x.Text, Detail: x.Detail})
		addFields := func(code, source string, fields []tse.FaultField) {
			for _, field := range fields {
				label := fmt.Sprintf("%d · %s", field.ID, field.Label)
				if field.Slot != nil {
					label = fmt.Sprintf("Slot %d · %s", *field.Slot, label)
				}
				if len(field.Samples) == 0 {
					appendLine(reportLine{ECU: ecu, Source: source, Code: code, Label: label})
				}
				for _, s := range field.Samples {
					appendLine(reportLine{ecu, source, code, label, s.Text, strconv.FormatUint(uint64(s.Raw), 10)})
				}
			}
		}
		addCodes := func(source string, codes []tse.ReportCode) {
			for _, c := range codes {
				appendLine(reportLine{ECU: ecu, Source: source, Code: c.Code, Label: c.Name, Detail: c.Memo})
				for _, d := range c.Descriptors {
					if len(d.Samples) > 0 {
						addFields(c.Code, "Permanent data", []tse.FaultField{d})
					}
				}
			}
		}
		addCodes("Codes 1", x.First)
		for _, f := range x.Faults {
			appendLine(reportLine{ECU: ecu, Source: "Phase 5", Code: f.Code, Label: f.Name, Detail: f.Detail})
			addFields(f.Code, "Freeze frame", f.Fields)
			addFields(f.Code, "Freeze frame", f.Slots)
		}
		addCodes("Permanent", x.Permanent)
		addCodes("Codes 2", x.Second)
		for _, u := range x.Updates {
			appendLine(reportLine{ECU: ecu, Source: "Saved update", Label: u.Name, Detail: u.Data, Value: u.Availability})
		}
	}
	if omitted {
		page.Summary = fmt.Sprintf("Showing the first %d rows. Use macstream-tse to export this report in full.", len(page.Report))
	}
	return page
}
