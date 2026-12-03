package main

/*
#cgo darwin LDFLAGS: -framework CoreBluetooth
#include <stdlib.h>
#include "ble.h"
*/
import "C"

import (
	"errors"
	"time"
	"unsafe"
)

// bleTransport is the elm327.Transport for a Bluetooth LE adapter such as the Veepeak OBDCheck BLE.
type bleTransport struct{}

func take(text *C.char) string {
	defer C.free(unsafe.Pointer(text))
	return C.GoString(text)
}

// openBLE scans 6 s and connects to the strongest adapter whose name contains filter
// (blank: any Veepeak/OBD/ELM-looking name). It returns the adapter's Bluetooth name.
func openBLE(filter string) (bleTransport, string, error) {
	value := C.CString(filter)
	defer C.free(unsafe.Pointer(value))
	var name, message *C.char
	if C.ble_open(value, &name, &message) != 0 {
		return bleTransport{}, "", errors.New(take(message))
	}
	return bleTransport{}, take(name), nil
}

func (bleTransport) Command(line string, timeout time.Duration) (string, error) {
	value := C.CString(line)
	defer C.free(unsafe.Pointer(value))
	var reply, message *C.char
	if C.ble_command(value, C.long(timeout.Milliseconds()), &reply, &message) != 0 {
		return "", errors.New(take(message))
	}
	return take(reply), nil
}

func (bleTransport) Close() { C.ble_close() }
