package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"macstream/internal/diag"
)

// logging is switched from Settings; loggedBus checks it on every request so it applies mid-session.
var logging atomic.Bool

// logPath is a variable so tests can use a temporary file.
var logPath = func() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Logs", "MacStream", "Diagnostics.log"), nil
}

// loggedBus records each diagnostic request and reply when logging is on.
// WiCAN-only reads (Main Body, Signal Map, Customize) call the client directly and go through logWiCAN.
type loggedBus struct{ diag.Bus }

func (b loggedBus) Request(address uint32, payload ...byte) ([]byte, error) {
	reply, err := b.Bus.Request(address, payload...)
	if logging.Load() {
		line := fmt.Sprintf("%s  0x%03X  → % X  ← % X\n", time.Now().Format("2006-01-02T15:04:05.000Z07:00"), address, payload, reply)
		if err != nil {
			line = fmt.Sprintf("%s  0x%03X  → % X  ✕ %v\n", time.Now().Format("2006-01-02T15:04:05.000Z07:00"), address, payload, err)
		}
		appendLog(line)
	}
	return reply, err
}

// unwrap returns the adapter's own bus, for the WiCAN-only paths that need the client itself.
func unwrap(bus diag.Bus) diag.Bus {
	if logged, ok := bus.(loggedBus); ok {
		return logged.Bus
	}
	return bus
}

// logWiCAN records a WiCAN Main Body or Signal Map command and the raw text the adapter printed.
func logWiCAN(command, raw string, err error) {
	if !logging.Load() {
		return
	}
	stamp := time.Now().Format("2006-01-02T15:04:05.000Z07:00")
	if err != nil {
		appendLog(fmt.Sprintf("%s  WiCAN  → %s  ✕ %v\n", stamp, command, err))
		return
	}
	appendLog(fmt.Sprintf("%s  WiCAN  → %s  ← %q\n", stamp, command, strings.TrimSpace(raw)))
}

func appendLog(line string) {
	path, err := logPath()
	if err != nil {
		return
	}
	// shortcut: a failed log write is dropped rather than interrupting diagnostics; logging is a debugging aid.
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	file.WriteString(line)
	file.Close()
}
