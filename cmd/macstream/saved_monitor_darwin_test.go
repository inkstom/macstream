package main

import (
	"archive/zip"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"macstream/internal/tse"
)

func TestSavedMonitorPages(t *testing.T) {
	capture := tse.Capture{Fuel: &tse.FuelMonitor{Series: [2][]tse.FuelValue{{0, tse.FuelValue(math.Float64bits(-1.5))}, {tse.FuelValue(math.Float64bits(7))}}}}
	p := monitorPage(&capture, 0)
	if len(p.Report) != 2 || p.Report[0].Detail != "0" || p.Report[1].Detail != "-1.5" {
		t.Fatal("fuel indices or values changed")
	}
	c := tse.Capture{Scope: &tse.ScopeCapture{}}
	v := recordingViewer{event: &tse.Event{Captures: []tse.Capture{c}}, selected: -1}
	if p = v.page(0, -1, -1); p.Layout != "monitor" || !strings.Contains(p.Summary, "No recorded samples") || v.playback != nil {
		t.Fatal("settings-only capture must not start playback")
	}
	history := tse.BehaviorReport{Codes: []tse.BehaviorCode{{Code: "Repeated"}, {Code: "Repeated", Fields: []tse.BehaviorField{{Values: []tse.BehaviorValue{{Flag: 2, Text: "Second"}}}}}}}
	if p = behaviorPage(&history, 1); len(p.Report) != 2 || p.Report[1].Detail != "Second" || p.Report[1].Value != "2" || p.Filters[1] == p.Filters[2] {
		t.Fatal("history filter combined occurrences")
	}
	report := tse.ErrorReport{Screenshots: []tse.Attachment{{Name: "../record", Extent: tse.Extent{Offset: 40}}}}
	if p = errorPage(&report, -1); p.Layout != "attachments" || p.Report[0].Label != "../record" || p.Report[0].Detail != "40" || p.Report[0].Value != "0" {
		t.Fatal("attachment inventory")
	}
}

// Use the same open and page functions as the native sheet. Never invoke
// executable content from the archive or rely on a vehicle session.
func TestLocalMapViewer(t *testing.T) {
	path := os.Getenv("MACSTREAM_TECHSTREAM_MAP")
	if path == "" {
		t.Skip("set MACSTREAM_TECHSTREAM_MAP to the local map ZIP")
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	file := filepath.Join(t.TempDir(), "view.tse")
	var opened, pages int
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, ".tse") {
			continue
		}
		src, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(io.LimitReader(src, tse.MaxSize+1))
		src.Close()
		if err != nil || len(data) > tse.MaxSize {
			t.Fatalf("invalid fixture %s", f.Name)
		}
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		viewer, menu := openRecording(file)
		if f.Name == "synthetic-two-ecu.tse" {
			if viewer != nil || !strings.Contains(menu.Error, "truncated record") {
				t.Fatal("expected truncated packet data")
			}
			continue
		}
		if viewer == nil || len(menu.Titles) == 0 {
			t.Errorf("%s: %s", f.Name, menu.Error)
			continue
		}
		opened++
		for i, title := range menu.Titles {
			page := viewer.page(i, -1, -1)
			if page.Error != "" || title == "" || page.Summary == "" && page.Count == 0 {
				t.Errorf("%s: %s: %s", f.Name, title, page.Error)
				continue
			}
			pages++
			if page.Count > 0 {
				last := viewer.page(i, page.Count-1, -1)
				if last.Error != "" || last.Index != page.Count-1 || last.Count != page.Count {
					t.Errorf("cannot reach final sample in %s", title)
				}
			}
			for j := 1; j < len(page.Filters); j++ {
				filtered := viewer.page(i, 0, j-1)
				if filtered.Error != "" || filtered.Summary == "" || len(filtered.Filters) != len(page.Filters) {
					t.Errorf("invalid filter %d in %s", j, title)
				}
			}
		}
		if viewer.page(len(menu.Titles), -1, -1).Error == "" {
			t.Errorf("extra page in %s", f.Name)
		}
	}
	if opened != 83 {
		t.Fatalf("opened %d events", opened)
	}
	t.Logf("Opened %d events and reviewed %d menu pages", opened, pages)
}
