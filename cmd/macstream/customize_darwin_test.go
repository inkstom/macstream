package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"macstream/internal/diag"
	"macstream/internal/wican"
)

func TestSetBits(t *testing.T) {
	if got := setBits([]byte{0xFF, 0x00, 0x55}, 4, 9, 0b101010); !bytes.Equal(got, []byte{0xFA, 0x80, 0x55}) {
		t.Fatalf("setBits = % X", got)
	}
	if got := setBits([]byte{0x00}, 0, 7, 1); !bytes.Equal(got, []byte{0x01}) {
		t.Fatalf("setBits = % X", got)
	}
}

func TestWriteSetting(t *testing.T) {
	var cmds []string
	speed, value := "00", "00"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		json.NewDecoder(r.Body).Decode(&request)
		if request["cmd"] == "010C" {
			io.WriteString(w, `{"ok":true,"payload":"04 41 0C 00 00"}`)
			return
		}
		if request["type"] == "std" {
			io.WriteString(w, `{"ok":true,"payload":"03 41 0D `+speed+`"}`)
			return
		}
		cmds = append(cmds, request["cmd"])
		replies := map[string]string{
			"1003": "758 40 06 50 03 00 32 01 F4", "1001": "758 40 06 50 01 00 32 01 F4",
			"22221B": "758 40 04 62 22 1B " + value, "2E221B01": "758 40 03 6E 22 1B",
		}
		if request["cmd"] == "2E221B01" {
			value = "01"
		}
		io.WriteString(w, `{"ok":true,"raw":"`+replies[request["cmd"]]+`"}`)
	}))
	defer server.Close()
	bus, err := wican.Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	session := diag.Session{Bus: bus, Address: 0x7E0}
	body, index := 0, -1
	for category, m := range loadModules() {
		if m.Name == "Main Body" {
			body = category
			for i, f := range m.Fields {
				if f.DID == "0x221B" {
					index = i
				}
			}
		}
	}
	if _, _, err := writeSetting(session, bus, body, 0, 1, "Disable"); err == nil || !strings.Contains(err.Error(), "Customize lists") {
		t.Fatalf("non-Customize field: %v", err)
	}
	speed = "0C"
	if _, _, err := writeSetting(session, bus, body, index, 1, "Disable"); err == nil || !strings.Contains(err.Error(), "12 km/h") || len(cmds) != 0 {
		t.Fatalf("moving: %v, commands %v", err, cmds)
	}
	speed = "00"
	back, message, err := writeSetting(session, bus, body, index, 1, "Disable")
	if err != nil || !bytes.Equal(back, []byte{0x01}) || !strings.Contains(message, "is now Enable") {
		t.Fatalf("write = % X, %q, %v", back, message, err)
	}
	if got := strings.Join(cmds, " "); got != "22221B 1003 2E221B01 1001 22221B" {
		t.Fatalf("commands = %s", got)
	}
	cmds = nil
	if _, message, err := writeSetting(session, bus, body, index, 1, "Enable"); err != nil || !strings.Contains(message, "already") || len(cmds) != 1 {
		t.Fatalf("unchanged write = %q, %v, %v", message, err, cmds)
	}
}
