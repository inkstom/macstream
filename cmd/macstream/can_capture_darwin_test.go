package main

import "testing"

func TestSummarizeCAN(t *testing.T) {
	observed := summarizeCAN("t45A201F0\rt45A203F0\nT18DAF110101\rr45A2\nnot-a-frame\n")
	if len(observed) != 2 || observed["45A/2"] != (observedFrame{2, "01f0", "fc0f"}) ||
		observed["18DAF110/1"] != (observedFrame{1, "01", "fe"}) {
		t.Fatalf("unexpected frame summary: %+v", observed)
	}
}
