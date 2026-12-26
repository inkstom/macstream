package main

/*
#include <stdint.h>
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime/cgo"
	"strings"

	"macstream/internal/tse"
)

// Each viewer owns an independent handle, unrelated to the diagnostic worker.
type recordingViewer struct {
	monitors []int
	event    *tse.Event
	selected int
	playback *tse.Playback
}

type recordingPage struct {
	tse.Frame
	Filters        []string     `json:",omitempty"`
	Layout         string       `json:",omitempty"`
	SnapshotNumber int          `json:",omitempty"`
	Report         []reportLine `json:",omitempty"`
	Summary        string       `json:",omitempty"`
	Titles         []string     `json:",omitempty"`
	Flags          []string     `json:",omitempty"`
	Error          string       `json:",omitempty"`
}

func recordingJSON(page recordingPage) *C.char {
	data, _ := json.Marshal(page)
	return C.CString(string(data))
}

func openRecording(path string) (*recordingViewer, recordingPage) {
	file, err := os.Open(path)
	if err != nil {
		return nil, recordingPage{Error: err.Error()}
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > tse.MaxSize {
		return nil, recordingPage{Error: "Choose a local event file up to 64 MiB."}
	}
	event, err := tse.Read(file)
	if err != nil {
		return nil, recordingPage{Error: err.Error()}
	}
	if !event.HasContent() {
		return nil, recordingPage{Error: "This event has no supported recordings or reports."}
	}
	var page recordingPage
	names := map[string]string{"DataList": "Data List", "DualData": "Dual Data List", "DrvRec": "Drive Recorder", "ATest": "Recorded Active Test", "ATestD": "Recorded Dual Active Test"}
	v := &recordingViewer{event: event, selected: -1}
	for i, c := range event.Captures {
		if c.Scope != nil || c.Fuel != nil {
			samples := hasRecordedSamples(&c)
			page.Titles = append(page.Titles, monitorTitle(&c, event.Owners[*c.DirectoryIndex], !samples))
			if samples {
				v.monitors = append(v.monitors, i)
			}
			continue
		}
		var ids []string
		for _, s := range c.Systems {
			ids = append(ids, fmt.Sprintf("%04d", s.ECU))
		}
		title := fmt.Sprintf("%s %d · ECU %s", names[c.Kind], c.Index+1, strings.Join(ids, " + "))
		if c.Kind == "ATestD" && c.DirectoryIndex != nil {
			title += fmt.Sprintf(" · owner %04d", event.Owners[*c.DirectoryIndex])
		}
		page.Titles = append(page.Titles, title)
	}
	for i := range event.Health {
		page.Titles = append(page.Titles, reportTitle("Health Check", i, event.Health[i].Name))
	}
	for i := range event.TimeStamps {
		page.Titles = append(page.Titles, reportTitle("Time Stamp", i, event.TimeStamps[i].Name))
	}
	for i := range event.CAN {
		r := &event.CAN[i]
		page.Titles = append(page.Titles, reportTitle("CAN Bus Check", i, r.Name), reportTitle("Communication Malfunction", i, r.Name))
	}
	for i := range event.Operations {
		r := &event.Operations[i]
		page.Titles = append(page.Titles, reportTitle("Operation History", r.Index, fmt.Sprintf("ECU %04d", r.ECU))+reportSuffix(r.Name))
	}
	for i := range event.Faults {
		r := &event.Faults[i]
		page.Titles = append(page.Titles, reportTitle(faultTitle(r.Kind), r.Index, fmt.Sprintf("ECU %04d", r.ECU))+reportSuffix(r.Name))
	}
	for i := range event.Behaviors {
		page.Titles = append(page.Titles, behaviorTitle(&event.Behaviors[i]))
	}
	for i := range event.Errors {
		page.Titles = append(page.Titles, reportTitle("Error report", i, event.Errors[i].Header[0]))
	}
	for _, i := range v.monitors {
		c := &event.Captures[i]
		page.Titles = append(page.Titles, monitorTitle(c, event.Owners[*c.DirectoryIndex], true))
	}
	return v, page
}

func (v *recordingViewer) page(capture, index, flag int) recordingPage {
	if capture >= len(v.event.Captures) {
		v.selected, v.playback = -1, nil
		i := capture - len(v.event.Captures)
		if i < len(v.event.Health) {
			return healthPage(v.event.Health[i])
		}
		i -= len(v.event.Health)
		if i < len(v.event.TimeStamps) {
			return timeStampPage(v.event.TimeStamps[i])
		}
		i -= len(v.event.TimeStamps)
		if i < 2*len(v.event.CAN) {
			r := &v.event.CAN[i/2]
			if i%2 == 0 {
				return busPage(r, flag)
			}
			return communicationPage(r, flag)
		}
		i -= 2 * len(v.event.CAN)
		if i < len(v.event.Operations) {
			return operationPage(&v.event.Operations[i], flag)
		}
		i -= len(v.event.Operations)
		if i < len(v.event.Faults) {
			return faultPage(&v.event.Faults[i], flag)
		}
		i -= len(v.event.Faults)
		if i < len(v.event.Behaviors) {
			return behaviorPage(&v.event.Behaviors[i], flag)
		}
		i -= len(v.event.Behaviors)
		if i < len(v.event.Errors) {
			return errorPage(&v.event.Errors[i], flag)
		}
		i -= len(v.event.Errors)
		if i < len(v.monitors) {
			return monitorPage(&v.event.Captures[v.monitors[i]], flag)
		}
	}
	if capture < 0 || capture >= len(v.event.Captures) {
		return recordingPage{Error: "Unknown capture."}
	}
	var page recordingPage
	if v.selected != capture || index == -1 {
		index = 0
		c := &v.event.Captures[capture]
		if (c.Scope != nil || c.Fuel != nil) && !hasRecordedSamples(c) {
			v.selected, v.playback = -1, nil
			return monitorPage(c, flag)
		}
		p, err := tse.NewPlayback(c)
		if err != nil {
			return recordingPage{Error: err.Error()}
		}
		v.selected, v.playback = capture, p
		for _, m := range c.Flags {
			page.Flags = append(page.Flags, strings.TrimSpace(fmt.Sprintf("%d  %s", m.Tick, m.Memo)))
		}
	}
	f, err := v.playback.Seek(index, flag)
	if err != nil {
		return recordingPage{Error: err.Error()}
	}
	page.SnapshotNumber = v.event.Captures[capture].Index + 1
	page.Frame = f
	return page
}

//export macstream_recording_open
func macstream_recording_open(path *C.char, handle *C.uintptr_t) *C.char {
	v, page := openRecording(C.GoString(path))
	if v != nil {
		*handle = C.uintptr_t(cgo.NewHandle(v))
	}
	return recordingJSON(page)
}

//export macstream_recording_page
func macstream_recording_page(handle C.uintptr_t, capture, index, flag C.int) *C.char {
	v := cgo.Handle(handle).Value().(*recordingViewer)
	return recordingJSON(v.page(int(capture), int(index), int(flag)))
}

//export macstream_recording_trace
func macstream_recording_trace(handle C.uintptr_t, system, ordinal C.int) *C.char {
	v := cgo.Handle(handle).Value().(*recordingViewer)
	if v.playback == nil {
		return C.CString("{}")
	}
	data, _ := json.Marshal(v.playback.Trace(int(system), int(ordinal)))
	return C.CString(string(data))
}

//export macstream_recording_seek
func macstream_recording_seek(handle C.uintptr_t, ms C.int) C.int {
	v := cgo.Handle(handle).Value().(*recordingViewer)
	if v.playback == nil {
		return -1
	}
	return C.int(v.playback.IndexAt(int64(ms)))
}

//export macstream_recording_snapshot
func macstream_recording_snapshot(handle C.uintptr_t, system C.int, selection *C.char, problem **C.char) *C.char {
	v := cgo.Handle(handle).Value().(*recordingViewer)
	if v.playback == nil {
		*problem = C.CString("Choose a signal recording first.")
		return nil
	}
	var ordinals []int
	if err := json.Unmarshal([]byte(C.GoString(selection)), &ordinals); err != nil {
		*problem = C.CString("Invalid selection.")
		return nil
	}
	data, err := v.playback.Snapshot(int(system), ordinals)
	if err != nil {
		*problem = C.CString(err.Error())
		return nil
	}
	return C.CString(data)
}

//export macstream_recording_close
func macstream_recording_close(handle C.uintptr_t) {
	cgo.Handle(handle).Delete()
}
