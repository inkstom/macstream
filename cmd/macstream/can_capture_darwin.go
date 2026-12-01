package main

/*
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
	var data [1 << 20]byte
	n := C.capture_usb_can(C.int(seconds), (*C.char)(unsafe.Pointer(&data[0])), C.size_t(len(data)))
	if n == -2 {
		return errors.New("CAN capture exceeded 1 MiB, try a shorter window")
	}
	if n < 0 {
		return errors.New("WiCAN closed the CAN monitor stream")
	}
	frames := summarizeCAN(string(data[:int(n)]))
	if len(frames) == 0 {
		return errors.New("no frames received from the WiCAN USB CAN monitor")
	}
	return json.NewEncoder(output).Encode(frames)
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
