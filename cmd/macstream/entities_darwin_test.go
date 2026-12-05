package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The signal list names the WiCAN parameter that publishes each Main Body record; it must match the vehicle profile.
func TestSignalEntitiesMatchWiCANProfile(t *testing.T) {
	data, err := os.ReadFile("../../vehicle_profiles/toyota/tundra_2023_limited.json")
	if err != nil {
		t.Fatal(err)
	}
	var profile struct {
		PIDs []struct {
			PID        string
			PIDInit    string `json:"pid_init"`
			Parameters []struct{ Name string }
		} `json:"pids"`
	}
	if err := json.Unmarshal(data, &profile); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, pid := range profile.PIDs {
		if strings.HasPrefix(pid.PID, "22") && strings.Contains(pid.PIDInit, "ATSH750") {
			want["0x"+pid.PID[2:]] = pid.Parameters[0].Name
		}
	}
	var signals []struct{ ECU, ID, Entity string }
	if err := json.Unmarshal([]byte(tundraSignals), &signals); err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, signal := range signals {
		if signal.Entity == "" {
			continue
		}
		if signal.ECU != "Main Body" || want[signal.ID] != signal.Entity {
			t.Errorf("%s %s names %q, profile has %q", signal.ECU, signal.ID, signal.Entity, want[signal.ID])
		}
		found++
	}
	if found != len(want) || found == 0 {
		t.Errorf("signal list names %d entities, profile publishes %d", found, len(want))
	}
}
