package main

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"macstream/internal/wican"
)

// The checks from the Techstream map's START-HERE.md, run against the embedded module catalog.
func TestTundraModules(t *testing.T) {
	var catalog struct {
		Profiles []struct {
			ID      int
			Modules []int
		}
		Modules []struct {
			Category int
			Name     string
			Fields   []struct{ Label, DID string }
			Groups   []struct {
				Name    string
				Members []struct{ N, F int }
			}
		}
	}
	if err := json.Unmarshal([]byte(tundraModules), &catalog); err != nil {
		t.Fatal(err)
	}
	counts := map[int]int{}
	for _, p := range catalog.Profiles {
		counts[p.ID] = len(p.Modules)
	}
	if counts[12479] != 53 || counts[12480] != 52 || counts[12481] != 56 || len(catalog.Modules) != 57 {
		t.Fatalf("profile module counts = %v, modules = %d", counts, len(catalog.Modules))
	}
	for _, m := range catalog.Modules {
		for _, g := range m.Groups {
			for _, member := range g.Members {
				if member.F < 0 || member.F >= len(m.Fields) {
					t.Fatalf("%s %s position %d points outside the module's fields", m.Name, g.Name, member.N)
				}
			}
		}
		if m.Category != 449 {
			continue
		}
		for _, g := range m.Groups {
			for _, member := range g.Members {
				if g.Name == "Diagnosis" && member.N == 9 {
					if f := m.Fields[member.F]; f.Label != "FL Door Lock Position Switch Status" || f.DID != "0x101A" {
						t.Fatalf("Main Body Diagnosis #9 = %+v", f)
					}
					return
				}
			}
		}
	}
	t.Fatal("Main Body Diagnosis #9 not found")
}

func TestDecodeField(t *testing.T) {
	lock := moduleField{Bits: []int{0, 7}, Kind: 1, States: [][2]any{{0.0, "Lock"}, {1.0, "Unlock"}}}
	// The map's rear defogger example: 0x1410 data 01 00 01 00 01 03.
	defogger := []byte{0x01, 0x00, 0x01, 0x00, 0x01, 0x03}
	cases := []struct {
		field moduleField
		data  []byte
		want  string
	}{
		{lock, []byte{0x01}, "Unlock"},
		{lock, []byte{0x00}, "Lock"},
		{lock, []byte{0x02}, "Raw 2"},
		{lock, nil, "Reply too short (0 bytes)"},
		{moduleField{Bits: []int{16, 31}, Kind: 2}, defogger, "Raw 256"},
		{moduleField{Bits: []int{40, 47}, Kind: 2}, defogger, "Raw 3"},
		{moduleField{Bits: []int{5, 5}, Kind: 1}, []byte{0x04}, "Raw 1"}, // bit 5 is the third-lowest bit of the first byte
		{moduleField{Bits: []int{4, 11}, Kind: 3}, []byte{0xAB, 0xCD}, "0xBC"},
		{moduleField{Bits: []int{0, 31}, Kind: 4}, []byte("8922\x00"), `"8922"`},
		{moduleField{Bits: []int{0, 47}, Kind: 2}, defogger, "Raw bytes 01 00 01 00 01 03"},
		{moduleField{Kind: 2}, defogger, "No bit range in the catalog"},
	}
	for _, c := range cases {
		if got := decodeField(c.field, c.data); got != c.want {
			t.Errorf("decodeField(%v, % X) = %q, want %q", c.field.Bits, c.data, got, c.want)
		}
	}
}

// The map links Customize settings to the Data List fields that hold their current choice.
func TestCustomizeGroups(t *testing.T) {
	var catalog struct {
		Modules []struct {
			Name   string
			Fields []struct{ Label, DID string }
			Groups []struct {
				Name    string
				Members []struct{ F int }
			}
		}
	}
	if err := json.Unmarshal([]byte(tundraModules), &catalog); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, m := range catalog.Modules {
		for _, g := range m.Groups {
			for _, member := range g.Members {
				f := m.Fields[member.F]
				found[m.Name+"|"+g.Name+"|"+f.Label+"|"+f.DID] = true
			}
		}
	}
	for _, want := range []string{
		"Main Body|Customize: Illuminated Entry|Interior Lights ON when Door Unlocked Function|0x221B",
		"Main Body|Customize: Driver 1|Interior Lights Lighting Timer Setting|0x2310",
	} {
		if !found[want] {
			t.Errorf("no %s", want)
		}
	}
}

// Help text that only restates the label is dropped; the power and lighting export supplies a number format.
func TestFieldHelpAndFormats(t *testing.T) {
	var catalog struct {
		Modules []struct {
			Fields []struct{ Label, Help string }
		}
	}
	if err := json.Unmarshal([]byte(tundraModules), &catalog); err != nil {
		t.Fatal(err)
	}
	helps := map[string]string{}
	for _, m := range catalog.Modules {
		for _, f := range m.Fields {
			helps[f.Label] = f.Help
		}
	}
	if h := helps["Interior Illumination Color Theme Setting"]; h != "This item is only used to display the customized status." {
		t.Errorf("color theme help = %q", h)
	}
	if h := helps["Parking Brake SW"]; h != "" {
		t.Errorf("parking brake help = %q, want none", h)
	}
	for _, f := range loadModules()[475].Fields {
		if f.Label == "Rear Defogger Fuse Shut Off Count" {
			if got := decodeField(f, place(200, f.Bits[0], f.Bits[1])); got != "200" {
				t.Errorf("fuse count = %q", got)
			}
			return
		}
	}
	t.Error("no Rear Defogger Fuse Shut Off Count in Power Distribution Box")
}

// Try Demo replays the Signal Map samples: Main Body's driver lock sample is 01, so the field reads Unlock.
func TestReadModuleDemo(t *testing.T) {
	fields := loadModules()[449].Fields
	lock, unknown := -1, -1
	for i, f := range fields {
		if f.DID == "0x101A" && lock < 0 {
			lock = i
		}
		if unknown < 0 && f.DID != "" && !hasSample(f.DID) {
			unknown = i
		}
	}
	var updates int
	read := readModule(nil, 449, []int{lock, unknown, lock}, loadSignalMap(), func(moduleRead) { updates++ })
	if read.Total != 2 || read.Done != 2 || read.Replies != 1 || read.Short != 0 || updates != 2 || len(read.Rows) != 3 {
		t.Fatalf("read = %+v, updates %d", read, updates)
	}
	if r := read.Rows[0]; r.Field != lock || r.Value != "Unlock" || r.Status != "READ OK" {
		t.Fatalf("driver lock = %+v", r)
	}
	if r := read.Rows[2]; r.Field != unknown || r.Value != "" || r.Status == "READ OK" {
		t.Fatalf("unsampled identifier = %+v", r)
	}
	if read := readModule(nil, 372+1, []int{0}, nil, nil); read.Error == "" || read.Total != 0 {
		t.Fatalf("Transmission read = %+v", read)
	}
}

// Replays the 9,656 outputs of Techstream's own formatter from the map's display checks through decodeField.
// The map is local and ignored by git, so this runs only where it is present.
func TestDecodeFieldMatchesTechstream(t *testing.T) {
	const dir = "../../Techstream-18.00.008-map/"
	fieldRows := readCSV(t, dir+"2023-tundra-display-values.csv")
	checks := readCSV(t, dir+"macstream-tundra-display-checks.csv")
	// tundra_modules.json keeps each module's fields in display-values order, so a row's position within its
	// module is its index in that module's fields.
	fields := map[string]moduleField{}
	next := map[int]int{}
	for _, r := range fieldRows {
		category, _ := strconv.Atoi(r["category_key"])
		fields[r["ecu_file"]+"|"+r["section"]+"|"+r["source_row"]] = loadModules()[category].Fields[next[category]]
		next[category]++
	}
	for _, c := range checks {
		f, ok := fields[c["ecu_file"]+"|"+c["section"]+"|"+c["field_row"]]
		if !ok {
			t.Fatalf("no field for %v", c)
		}
		if len(f.Bits) != 2 {
			continue // the door motor glass positions have no identifier or bits in the map, so MacStream cannot read them
		}
		raw, _ := strconv.ParseUint(c["raw_scalar"], 10, 64)
		got := decodeField(f, place(raw, f.Bits[0], f.Bits[1]))
		want := strings.TrimSpace(c["native_display_text"])
		switch {
		case c["display_status"] == "no matching pattern": // Techstream shows -No Data-; MacStream shows the raw value
			want = fmt.Sprintf("Raw %d", raw)
		case c["display_status"] == "decimal" && f.Unit != "":
			want += " " + f.Unit
		}
		if got != want {
			t.Errorf("%s %s raw %d = %q, Techstream %q", c["ecu_file"], c["field_label"], raw, got, want)
		}
	}
	if len(checks) != 9656 {
		t.Fatalf("%d display checks, want 9656", len(checks))
	}
}

// place puts raw into a reply at the field's bits, the inverse of decodeField's extraction.
func place(raw uint64, first, last int) []byte {
	data := make([]byte, last/8+1)
	for bit := last; bit >= first; bit, raw = bit-1, raw>>1 {
		if raw&1 != 0 {
			data[bit/8] |= 0x80 >> (bit % 8)
		}
	}
	return data
}

func readCSV(t *testing.T, path string) []map[string]string {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("the Techstream map is not in this checkout")
	} else if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	records, err := csv.NewReader(bufio.NewReader(f)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	header := records[0]
	header[0] = strings.TrimPrefix(header[0], "\uFEFF") // the map's CSVs start with a byte order mark
	rows := make([]map[string]string, 0, len(records)-1)
	for _, record := range records[1:] {
		row := map[string]string{}
		for i, name := range header {
			row[name] = record[i]
		}
		rows = append(rows, row)
	}
	return rows
}

func hasSample(did string) bool {
	for _, s := range loadSignalMap() {
		if s.ECU == "Main Body" && s.ID == did {
			return true
		}
	}
	return false
}

// The map's camera status table: each field is one mask in the reply's second data byte.
func TestCameraStatusFields(t *testing.T) {
	cases := []struct {
		label string
		mask  byte
		set   string
	}{
		{"Support Information (Camera System Variation - PVM)", 0x80, "Support"},
		{"Support Information (With Bed Camera)", 0x80, "Support"},
		{"Support Information (Without Bed Camera)", 0x40, "Support"},
		{"Rear Camera Temporarily Unavailable - Camera Image Invalid", 0x04, "Yes"},
		{"Front Camera Temporarily Unavailable - Camera Image Invalid", 0x04, "Yes"},
		{"Side Camera (Left) Temporarily Unavailable - Camera Image Invalid", 0x04, "Yes"},
		{"Side Camera (Right) Temporarily Unavailable - Camera Image Invalid", 0x04, "Yes"},
	}
	fields := map[string]moduleField{}
	for _, f := range loadModules()[470].Fields {
		fields[f.Label] = f
	}
	for _, c := range cases {
		f, ok := fields[c.label]
		if !ok {
			t.Errorf("no %s", c.label)
			continue
		}
		for b := 0; b < 256; b++ {
			want := map[bool]string{true: c.set, false: map[string]string{"Yes": "No", "Support": "Not Support"}[c.set]}[byte(b)&c.mask != 0]
			if got := decodeField(f, []byte{0, byte(b)}); got != want {
				t.Fatalf("%s second byte %02X = %q, want %q", c.label, b, got, want)
			}
		}
	}
}

// MacStream looks for the Tire Pressure Monitor, here answering only behind the gateway at 6C, then reads it there.
func TestReadTirePressureMonitor(t *testing.T) {
	probes := 0
	answer := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		json.NewDecoder(r.Body).Decode(&request)
		at6C := answer && strings.Contains(request["init"], "ATCEA6C;")
		switch {
		case request["cmd"] == "222021":
			probes++
			if at6C { // five slots: FL, FR, RL, RR, Spare in the low three bits
				io.WriteString(w, `{"ok":true,"raw":"758 6C 10 08 62 20 21 21 42\r758 6C 21 63 84 05"}`)
				return
			}
		case request["cmd"] == "221005" && at6C:
			io.WriteString(w, `{"ok":true,"raw":"758 6C 05 62 10 05 00 A8"}`)
			return
		}
		io.WriteString(w, `{"ok":true,"raw":"NO DATA"}`)
	}))
	defer server.Close()
	bus, err := wican.Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	clear(foundRoutes)
	t.Cleanup(func() { clear(foundRoutes) })
	pressure, position := -1, -1
	for i, f := range loadModules()[452].Fields {
		switch f.Label {
		case "ID 1 Tire Inflation Pressure":
			pressure = i
		case "ID 1 Tire Position":
			position = i
		}
	}
	read := readModule(bus, 452, []int{pressure, position}, nil, nil)
	if read.Error != "" || read.Route != "0x750 / 6C" || probes != 3 {
		t.Fatalf("read = %+v after %d probes", read, probes)
	}
	values := map[int]string{}
	for _, r := range read.Rows {
		values[r.Field] = r.Value
	}
	if values[pressure] != "239.08 kPa" || values[position] != "FL" {
		t.Fatalf("values = %v", values)
	}
	if readModule(bus, 452, []int{position}, nil, nil); probes != 4 {
		t.Fatalf("second read probed again: %d probes", probes)
	}
	clear(foundRoutes)
	answer = false
	if read := readModule(bus, 452, []int{position}, nil, nil); !strings.Contains(read.Error, "any of the 16 addresses") || read.Total != 0 {
		t.Fatalf("no answer = %+v", read)
	}
}

// The A/C ECU answers at 0x7CC; its temperatures are signed hundredths of a degree.
func TestReadAirConditioner(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		json.NewDecoder(r.Body).Decode(&request)
		if !strings.Contains(request["init"], "ATSH7C4;") {
			io.WriteString(w, `{"ok":true,"raw":"NO DATA"}`)
			return
		}
		replies := map[string]string{"221001": "7CC 05 62 10 01 08 66", "221002": "7CC 05 62 10 02 FF 38"}
		io.WriteString(w, `{"ok":true,"raw":"`+replies[request["cmd"]]+`"}`)
	}))
	defer server.Close()
	bus, err := wican.Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]int{}
	for i, f := range loadModules()[450].Fields {
		if _, seen := fields[f.Label]; !seen { // later sections reuse some labels
			fields[f.Label] = i
		}
	}
	room, ambient := fields["Room Temperature Sensor"], fields["Ambient Temperature Sensor"]
	read := readModule(bus, 450, []int{room, ambient}, nil, nil)
	if read.Error != "" || read.Done != 2 || len(read.Rows) != 2 {
		t.Fatalf("read = %+v", read)
	}
	if r := read.Rows[0]; r.Field != room || r.Value != "21.50 ℃" {
		t.Errorf("room = %+v", r)
	}
	if r := read.Rows[1]; r.Field != ambient || r.Value != "-2.00 ℃" {
		t.Errorf("ambient = %+v", r)
	}
}

// The camera control module is looked for at the panoramic view candidate first and decodes its support flags there.
func TestReadCameraModule(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			io.WriteString(w, `{"device_type":"wican_pro","fw_version":"6.0.0-beta.5"}`)
			return
		}
		var request map[string]string
		json.NewDecoder(r.Body).Decode(&request)
		if request["cmd"] == "222290" && strings.Contains(request["init"], "ATCEA7B;") {
			io.WriteString(w, `{"ok":true,"raw":"758 7B 05 62 22 90 00 80"}`)
			return
		}
		io.WriteString(w, `{"ok":true,"raw":"NO DATA"}`)
	}))
	defer server.Close()
	bus, err := wican.Open(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	clear(foundRoutes)
	t.Cleanup(func() { clear(foundRoutes) })
	var pvm, mtm int
	for i, f := range loadModules()[470].Fields {
		switch f.Label {
		case "Support Information (Camera System Variation - PVM)":
			pvm = i
		case "Support Information (Camera System Variation - MTM)":
			mtm = i
		}
	}
	read := readModule(bus, 470, []int{pvm, mtm}, nil, nil)
	if read.Route != "0x750 / 7B" || len(read.Rows) != 2 || read.Rows[0].Value != "Support" || read.Rows[1].Value != "Not Support" {
		t.Fatalf("read = %+v", read)
	}
}
