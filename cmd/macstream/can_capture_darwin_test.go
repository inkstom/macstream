package main

import (
	"strings"
	"testing"

	"macstream/internal/diag"
)

func TestSummarizeCAN(t *testing.T) {
	observed := summarizeCAN("t45A201F0\rt45A203F0\nT18DAF110101\rr45A2\nnot-a-frame\n")
	if len(observed) != 2 || observed["45A/2"] != (observedFrame{2, "01f0", "fc0f"}) ||
		observed["18DAF110/1"] != (observedFrame{1, "01", "fe"}) {
		t.Fatalf("unexpected frame summary: %+v", observed)
	}
}

func TestBusFramesAndClearTargets(t *testing.T) {
	frames := busFrames(summarizeCAN(demoCANTraffic(10)), 10)
	if len(frames) != 4 || frames[0].ID != "0B4" || frames[0].Rate != 50 || frames[0].Changing != "5, 7" ||
		frames[2].ID != "3B7" || frames[2].Changing != "" || frames[3].Rate != 2 {
		t.Fatalf("frames = %+v", frames)
	}
	modules := []diag.Module{{Name: "Stored powertrain codes", Address: "0x7E0"}, {Name: "Pending powertrain codes", Address: "0x7E0"},
		{Name: "ABS / stability control", Address: "0x7B0"}}
	targets, err := clearTargets("0x7E0, 0x7B0,0x7E0", modules)
	if err != nil || len(targets) != 2 {
		t.Fatalf("targets = %+v, %v", targets, err)
	}
	if _, err := clearTargets("0x7E0,0x7DF", modules); err == nil {
		t.Fatal("accepted an address the scan didn't report")
	}
	demo := diag.NewDemo()
	results := clearCodes(diag.Session{Bus: demo, Address: 0x7E0}, targets, "other")
	if len(results) != 2 || !strings.HasPrefix(results[0].Result, "Not cleared: the engine is running") ||
		results[1].Result != "Not cleared: stopped because the engine is running" || demo.Cleared[0x7B0] {
		t.Fatalf("results = %+v", results)
	}
	demo.EngineOff = true
	results = clearCodes(diag.Session{Bus: demo, Address: 0x7E0}, targets, "other")
	if results[0].Module != "Powertrain ECU" || results[0].Result != "Cleared" || results[1].Result != "Cleared" {
		t.Fatalf("results = %+v", results)
	}
}
