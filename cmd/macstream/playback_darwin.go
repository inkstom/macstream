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
	event    *tse.Event
	selected int
	playback *tse.Playback
}

type recordingPage struct {
	tse.Frame
	Report  []reportLine `json:",omitempty"`
	Summary string       `json:",omitempty"`
	Titles  []string     `json:",omitempty"`
	Flags   []string     `json:",omitempty"`
	Error   string       `json:",omitempty"`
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
	if len(event.Captures) == 0 && len(event.Health) == 0 {
		return nil, recordingPage{Error: "This event has no supported recordings or Health Checks."}
	}
	var page recordingPage
	names := map[string]string{"DataList": "Data List", "DualData": "Dual Data List", "DrvRec": "Drive Recorder", "ATest": "Recorded Active Test", "ATestD": "Recorded Dual Active Test"}
	for _, c := range event.Captures {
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
	for i, r := range event.Health {
		title := fmt.Sprintf("Health Check %d", i+1)
		if r.Name != "" {
			title += " · " + r.Name
		}
		page.Titles = append(page.Titles, title)
	}
	return &recordingViewer{event: event, selected: -1}, page
}

func (v *recordingViewer) page(capture, index, flag int) recordingPage {
	if i := capture - len(v.event.Captures); i >= 0 && i < len(v.event.Health) {
		return healthPage(v.event.Health[i])
	}
	if capture < 0 || capture >= len(v.event.Captures) {
		return recordingPage{Error: "Unknown capture."}
	}
	var page recordingPage
	if v.selected != capture || index == -1 {
		index = 0
		c := &v.event.Captures[capture]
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

//export macstream_recording_close
func macstream_recording_close(handle C.uintptr_t) {
	cgo.Handle(handle).Delete()
}
