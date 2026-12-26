package main

import (
	"fmt"
	"strings"

	"macstream/internal/tse"
)

func timeStampPage(r tse.TimeStamp) recordingPage {
	summary := "Saved Time Stamp"
	if clock := r.RecordedAt(); clock != "" {
		summary += "   ·   Report time " + clock
	}
	return reportPage(summary, func(add func(reportLine)) {
		add(reportLine{Source: "Report", Label: r.Name, Detail: r.Text})
		// The system word is not a confirmed ECU address. Keep the ECU column
		// empty and introduce each system with its own heading.
		detail := func(source, code string, d tse.StampDetail) {
			if d.Texts != [3]string{} {
				add(reportLine{Source: source, Code: code, Label: d.Texts[0], Detail: d.Texts[1], Value: d.Texts[2]})
			}
			for _, x := range d.Items {
				add(reportLine{Source: source, Code: code, Label: x.Text, Value: fmt.Sprint(x.Number)})
			}
			for _, x := range d.Entries {
				add(reportLine{Source: source, Code: code, Label: x.Text, Value: fmt.Sprint(x.Number)})
			}
		}
		for _, s := range r.Pair {
			detail("Report detail", "", s.Detail)
		}
		for i, group := range r.Groups {
			for j, d := range group {
				detail(fmt.Sprintf("Group %d · %d", i+1, j+1), "", d)
			}
		}
		for i, s := range r.Systems {
			add(reportLine{Source: fmt.Sprintf("System %d", i+1), Label: s.Name, Detail: s.Text})
			for _, x := range s.Pair {
				detail("System detail", "", x.Detail)
			}
			for _, c := range s.Codes {
				var texts []string
				for _, text := range append(c.Texts[:], c.Text) {
					if text != "" {
						texts = append(texts, text)
					}
				}
				add(reportLine{Source: "Standard", Code: c.Code, Label: c.Name, Detail: strings.Join(texts, " · ")})
				for j, x := range c.Entries {
					source := fmt.Sprintf("Entry %d", j+1)
					if x.Text != "" {
						add(reportLine{Source: source, Code: c.Code, Label: x.Text})
					}
					for _, part := range x.Sections {
						detail(source, c.Code, part.Detail)
					}
					for _, d := range x.Details {
						detail(source, c.Code, d)
					}
				}
			}
			for _, f := range s.Faults {
				add(reportLine{Source: "Phase 5", Code: f.Code, Label: f.Name, Detail: f.Detail})
				addFields(add, "", f.Code, "Freeze frame", f.Fields)
				addFields(add, "", f.Code, "Freeze frame", f.Slots)
			}
		}
	})
}
