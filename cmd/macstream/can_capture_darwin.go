package main

/*
#include <stdlib.h>
#include "can_capture.h"
*/
import "C"

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"unsafe"
)

type observedFrame struct {
	Count       int
	AlwaysSet   string
	AlwaysClear string
}

func observeUSB(seconds int, output io.Writer) error {
	frames, err := listenCAN("192.168.82.1", seconds)
	if err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(frames)
}

// listenCAN reads the WiCAN CAN monitor for a few seconds. It only listens; nothing is sent on the bus.
func listenCAN(host string, seconds int) (map[string]observedFrame, error) {
	data := make([]byte, 4<<20)
	chost := C.CString(host)
	defer C.free(unsafe.Pointer(chost))
	n := C.capture_can(chost, C.int(seconds), (*C.char)(unsafe.Pointer(&data[0])), C.size_t(len(data)))
	if n == -2 {
		return nil, errors.New("the bus sent more than 4 MiB of frames in the window")
	}
	if n < 0 {
		return nil, errors.New("WiCAN closed the CAN monitor stream")
	}
	frames := summarizeCAN(string(data[:int(n)]))
	if len(frames) == 0 {
		return nil, errors.New("no frames received from the WiCAN CAN monitor. Check the ignition is on")
	}
	return frames, nil
}

func summarizeCAN(raw string) map[string]observedFrame {
	type bits struct {
		count     int
		set, zero []byte
	}
	observed := map[string]*bits{}
	for _, frame := range strings.Fields(raw) {
		if len(frame) == 0 || (frame[0] != 't' && frame[0] != 'T') {
			continue
		}
		header := 4
		if frame[0] == 'T' {
			header = 9
		}
		if len(frame) <= header || frame[header] < '1' || frame[header] > '8' {
			continue
		}
		width := int(frame[header] - '0')
		if len(frame) < header+1+2*width {
			continue
		}
		id := strings.ToUpper(frame[1:header])
		if _, err := strconv.ParseUint(id, 16, 32); err != nil {
			continue
		}
		payload, err := hex.DecodeString(frame[header+1 : header+1+2*width])
		if err != nil {
			continue
		}
		key := id + "/" + strconv.Itoa(width)
		entry := observed[key]
		if entry == nil {
			entry = &bits{set: make([]byte, width), zero: make([]byte, width)}
			for i := range entry.set {
				entry.set[i], entry.zero[i] = 0xFF, 0xFF
			}
			observed[key] = entry
		}
		entry.count++
		for i, value := range payload {
			entry.set[i] &= value
			entry.zero[i] &= ^value
		}
	}
	summary := make(map[string]observedFrame, len(observed))
	for key, entry := range observed {
		summary[key] = observedFrame{entry.count, hex.EncodeToString(entry.set), hex.EncodeToString(entry.zero)}
	}
	return summary
}
