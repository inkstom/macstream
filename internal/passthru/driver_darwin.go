package passthru

/*
#include "passthru.h"
#include <stdlib.h>
*/
import "C"

import (
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"macstream/internal/diag"
)

type Driver struct {
	handle  *C.Driver
	kwp     bool
	filters map[uint32]bool
}

func Open(path, port string, kwp bool, address uint32) (*Driver, error) {
	if !filepath.IsAbs(path) || filepath.Ext(path) != ".dylib" {
		return nil, errors.New("choose a native macOS J2534 .dylib")
	}
	if kwp && (!strings.HasPrefix(filepath.Clean(port), "/dev/cu.") || address == 0 || address >= 0xF0) {
		return nil, errors.New("choose a /dev/cu.* serial port and a physical K-line ECU address")
	}
	name, device := C.CString(path), C.CString(port)
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(device))
	var flags C.int
	if kwp {
		flags = 1
	}
	var message [1024]C.char
	handle := C.pt_open(name, device, flags, &message[0], C.size_t(len(message)))
	if handle == nil {
		return nil, errors.New(C.GoString(&message[0]))
	}
	d := &Driver{handle: handle, kwp: kwp, filters: make(map[uint32]bool)}
	if kwp {
		if rc := C.pt_prepare_kwp(handle, C.uint8_t(address)); rc != 0 {
			d.Close()
			return nil, status("K-line initialization", rc)
		}
	}
	return d, nil
}

func (d *Driver) Close() {
	C.pt_close(d.handle)
	d.handle = nil
}

func status(operation string, rc C.long) error {
	return fmt.Errorf("%s failed (J2534 0x%02X)", operation, uint64(rc))
}

func (d *Driver) Request(address uint32, payload ...byte) ([]byte, error) {
	var frame []byte
	if d.kwp {
		frame = []byte{0x80 | byte(len(payload)), byte(address), 0xF0}
	} else {
		if !d.filters[address] {
			if rc := C.pt_filter(d.handle, C.uint32_t(address), C.uint32_t(address+8)); rc != 0 {
				return nil, status("CAN filter", rc)
			}
			d.filters[address] = true
		}
		frame = binary.BigEndian.AppendUint32(nil, address)
	}
	frame = append(frame, payload...)
	if rc := C.pt_clear_rx(d.handle); rc != 0 {
		return nil, status("Clear receive buffer", rc)
	}
	if rc := C.pt_write(d.handle, (*C.uint8_t)(&frame[0]), C.size_t(len(frame))); rc != 0 {
		return nil, status("Diagnostic request", rc)
	}

	var buffer [4128]byte
	deadline := time.Now().Add(650 * time.Millisecond)
	maximum := deadline.Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		length := C.size_t(len(buffer))
		remaining := max(1, time.Until(deadline).Milliseconds())
		rc := C.pt_read(d.handle, (*C.uint8_t)(&buffer[0]), &length, C.ulong(remaining))
		if rc == 0x09 || rc == 0x10 {
			continue
		}
		if rc != 0 {
			return nil, status("Read diagnostic response", rc)
		}
		reply := responsePayload(buffer[:int(length)], address, d.kwp)
		if len(reply) >= 3 && reply[0] == 0x7F && reply[1] == payload[0] {
			if reply[2] == 0x78 {
				deadline = maximum
				continue
			}
			return nil, fmt.Errorf("ECU declined service (NRC 0x%02X)", reply[2])
		}
		if len(reply) != 0 && reply[0] == payload[0]+0x40 {
			if (payload[0] == 0x01 || payload[0] == 0x06 || payload[0] == 0x09 || payload[0] == 0x19) && (len(reply) < 2 || reply[1] != payload[1]) {
				continue
			}
			return reply, nil
		}
	}
	return nil, diag.ErrNoReply
}

func responsePayload(frame []byte, address uint32, kwp bool) []byte {
	if !kwp {
		if len(frame) < 5 || binary.BigEndian.Uint32(frame) != address+8 {
			return nil
		}
		return frame[4:]
	}
	if len(frame) < 4 || frame[0]&0xC0 != 0x80 || frame[1] != 0xF0 || frame[2] != byte(address) {
		return nil
	}
	start, count := 3, int(frame[0]&0x3F)
	if count == 0 {
		start, count = 4, int(frame[3])
	}
	if end := start + count; count > 0 && end <= len(frame) && len(frame) <= end+1 {
		return frame[start:end]
	}
	return nil
}
