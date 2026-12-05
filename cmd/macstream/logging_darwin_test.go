package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"macstream/internal/diag"
	"macstream/internal/wican"
)

func TestLoggedBus(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "Diagnostics.log")
	logPath = func() (string, error) { return path, nil }
	bus := loggedBus{diag.Demo{Start: time.Now()}}

	logging.Store(false)
	if _, err := bus.Request(0x7E0, 0x09, 0x02); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("wrote a log with logging off")
	}
	logging.Store(true)
	defer logging.Store(false)
	bus.Request(0x7E0, 0x09, 0x02)
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "0x7E0  → 09 02  ← 49 02 01") {
		t.Fatalf("log = %q", data)
	}
	logWiCAN(`{"cmd":"22101A"}`, "758 03 62 10 1A 00\r", nil)
	data, _ = os.ReadFile(path)
	if !strings.Contains(string(data), `WiCAN  → {"cmd":"22101A"}  ← "758 03 62 10 1A 00"`) {
		t.Fatalf("log = %q", data)
	}
	if _, ok := unwrap(loggedBus{&wican.Client{}}).(*wican.Client); !ok {
		t.Fatal("unwrap lost the WiCAN client")
	}
}
