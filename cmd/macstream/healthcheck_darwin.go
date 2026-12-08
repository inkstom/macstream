package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"macstream/internal/diag"
	"macstream/internal/wican"
)

// checkModule is one module the 2023 Tundra health check asks for trouble codes, at the address the December 4 scan
// found on the owner's truck. Files are the Techstream ECU files that name its codes and freeze frame readings, in
// lookup order; "(candidate)" marks a module identified only by its Toyota part number prefix.
type checkModule struct {
	Name  string
	Route wican.Route
	Files []string
}

func gateway(target byte) wican.Route { return wican.Route{Gateway: true, Target: target} }
func address(id uint16) wican.Route   { return wican.Route{Request: id} }

var tundraCheck = []checkModule{
	{"Engine", address(0x700), []string{"Engine_P5.ddb"}},
	{"Four Wheel Drive (candidate)", address(0x701), []string{"4WDS_P5.ddb"}},
	{"Four Wheel Drive (candidate)", address(0x741), []string{"4WDS_P5.ddb"}},
	{"Power steering", address(0x7A1), []string{"EMPS_P5.ddb"}},
	{"ABS / stability control", address(0x7B0), []string{"ABS_P5.ddb", "Brk_Bst_P5.ddb"}},
	{"Combination meter", address(0x7C0), []string{"Meter_P5.ddb"}},
	{"Air conditioner", address(0x7C4), []string{"A_C_P5.ddb"}},
	{"SRS airbag", address(0x780), []string{"A_B_CAN_P5.ddb"}},
	{"Main Body", gateway(0x40), []string{"JBUnity_P5.ddb"}},
	{"Blind spot monitor sensor", gateway(0x41), []string{"BSMM_P5.ddb", "BSMS_P5.ddb"}},
	{"Blind spot monitor sensor", gateway(0x42), []string{"BSMS_P5.ddb", "BSMM_P5.ddb"}},
	{"Power distribution (candidate)", gateway(0x4A), []string{"PowIntegr_4_P5.ddb", "PowIntegr_1_P5.ddb"}},
	{"Power distribution (candidate)", gateway(0x4D), []string{"PowIntegr_1_P5.ddb", "PowIntegr_4_P5.ddb"}},
	{"Central gateway", gateway(0x5F), []string{"CentralGW_P5.ddb"}},
	{"Clearance sonar (candidate)", gateway(0x67), []string{"IPA_P5.ddb"}},
	{"Front recognition camera (candidate)", gateway(0x6D), []string{"Fr_Camera_P5.ddb"}},
	{"Panoramic view monitor (candidate)", gateway(0x7B), []string{"CMCCM_P5.ddb"}},
	{"Front radar (candidate)", gateway(0x0F), []string{"Fr_RadSen_P5.ddb"}},
	{"Smart key", gateway(0xB5), []string{"SMART_P5.ddb"}},
	{"Telematics", gateway(0xC7), []string{"Telematics_P5.ddb"}},
	// These answered the scan without a part number MacStream recognizes; their codes show without Toyota names.
	{"Unidentified module", address(0x726), nil}, {"Unidentified module", address(0x790), nil},
	{"Unidentified module", address(0x791), nil}, {"Unidentified module", address(0x7B3), nil},
	{"Unidentified module", address(0x7D0), nil}, {"Unidentified module", gateway(0x1E), nil},
	{"Unidentified module", gateway(0x2A), nil}, {"Unidentified module", gateway(0x2B), nil},
	{"Unidentified module", gateway(0x6B), nil}, {"Unidentified module", gateway(0x6C), nil},
	{"Unidentified module", gateway(0x70), nil}, {"Unidentified module", gateway(0x79), nil},
	{"Unidentified module", gateway(0x7A), nil}, {"Unidentified module", gateway(0x7C), nil},
	{"Unidentified module", gateway(0xAE), nil}, {"Unidentified module", gateway(0xE9), nil},
}

// checkModules is tundraCheck with what this session learned: an unidentified address where the Modules page
// found the tire pressure monitor takes its name and code table.
func checkModules() []checkModule {
	modules := append([]checkModule(nil), tundraCheck...)
	if route, ok := foundRoutes["Tire Pressure Monitor"]; ok {
		for i := range modules {
			if modules[i].Route == route && modules[i].Files == nil {
				modules[i].Name, modules[i].Files = "Tire Pressure Monitor", []string{"TPM_P5.ddb"}
			}
		}
	}
	return modules
}

func checkModuleAt(address string) (checkModule, bool) {
	for _, m := range checkModules() {
		if m.Route.String() == address {
			return m, true
		}
	}
	return checkModule{}, false
}

// scanTundraModules asks every module in checkModules for its codes, and each code for its freeze frames.
// Toyota names are added by the caller, as for the standard scan.
func scanTundraModules(bus *wican.Client, samples []signalEntry, report func(diag.Module)) {
	for _, c := range checkModules() {
		m := diag.Module{Name: c.Name, Address: c.Route.String()}
		reply, err := bus.ReadRouteCodes(c.Route)
		if err == nil {
			m.Codes, err = diag.ParseUDSCodes(reply)
		}
		m.Result = diag.Result(m.Codes, err)
		for i := range m.Codes {
			m.Codes[i].FreezeFrame = readFreezeFrame(bus, c, samples, m.Codes[i].Code)
		}
		report(m)
	}
}

func readFreezeFrame(bus *wican.Client, c checkModule, samples []signalEntry, code string) []string {
	raw, err := hex.DecodeString(code)
	if err != nil || len(raw) != 3 {
		return nil
	}
	data, err := bus.ReadRouteFreezeFrame(c.Route, [3]byte(raw))
	var nrc wican.MainBodyNRC
	if errors.As(err, &nrc) && nrc == 0x31 {
		return nil // no snapshot stored for this code
	}
	if err != nil {
		return []string{"Freeze frame not read: " + err.Error()}
	}
	module, _ := moduleByFile(c.Files)
	return decodeFreezeFrame(data, module, samples)
}

func moduleByFile(files []string) (catalogModule, bool) {
	for _, file := range files {
		for _, m := range loadModules() {
			if m.File == file {
				return m, true
			}
		}
	}
	return catalogModule{}, false
}

// decodeFreezeFrame reads a 0x19 04 reply after its service byte: 04, the code and its status, then each snapshot
// record as its number, its identifier count and each identifier followed by its value. A value's length comes from
// the bytes captured on the truck where MacStream has them, otherwise from the last bit the catalog's fields use. At
// an identifier of unknown length the rest of the reply is shown as raw bytes, since the next boundary is unknown.
func decodeFreezeFrame(data []byte, module catalogModule, samples []signalEntry) []string {
	if len(data) < 5 || data[0] != 0x04 {
		return []string{fmt.Sprintf("Freeze frame reply not understood: % X", data)}
	}
	lengths, fields := map[uint16]int{}, map[uint16][]moduleField{}
	for _, f := range module.Fields {
		id, err := strconv.ParseUint(strings.TrimPrefix(f.DID, "0x"), 16, 16)
		if err != nil {
			continue
		}
		fields[uint16(id)] = append(fields[uint16(id)], f)
		if len(f.Bits) == 2 {
			lengths[uint16(id)] = max(lengths[uint16(id)], f.Bits[1]/8+1)
		}
	}
	for _, s := range samples {
		if s.ECU == module.Name {
			lengths[s.DID] = len(s.Sample) / 2
		}
	}
	var lines []string
	rest := data[5:]
	for len(rest) >= 2 {
		prefix := fmt.Sprintf("Record %d · ", rest[0])
		count := int(rest[1])
		rest = rest[2:]
		for range count {
			if len(rest) < 2 {
				return append(lines, prefix+"the reply ends early")
			}
			id := uint16(rest[0])<<8 | uint16(rest[1])
			n, known := lengths[id]
			if !known || len(rest) < 2+n {
				return append(lines, fmt.Sprintf("%s0x%04X and after: % X", prefix, id, rest[2:]))
			}
			value := rest[2 : 2+n]
			rest = rest[2+n:]
			for _, f := range fields[id] {
				lines = append(lines, prefix+f.Label+": "+decodeField(f, value))
			}
		}
	}
	return lines
}
