package main

import (
	"strings"
	"testing"
)

func TestCompareCaptures(t *testing.T) {
	const body = `{"addr":"750/40","ddb":"JBUnity_P5.ddb","reads":{"101a":{"status":"ok","data":"01"},"2276":{"status":"nrc31"},"0103":{"status":"ok","data":"02"},"221B":{"status":"noreply"},"FFFF":{"status":"ok","data":"AB"}}}`
	report, err := compareCapture([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if report.Category != 449 || len(report.Records) != 591 || report.Counts["reply"] != 2 || report.Counts["no reply"] != 1 || report.Counts["NRC 31"] != 1 || report.Counts["not sampled"] != 586 {
		t.Fatal(report.Category, report.Counts)
	}
	if r := report.Records["0103"]; len(r.Short) == 0 || len(r.Fits) == 0 {
		t.Fatal(r)
	}
	if r := report.Records["FFFF"]; r.Status != "outside catalog" || r.Response != "reply" {
		t.Fatal(r)
	}
	for _, s := range []string{`{}`, strings.Replace(body, "750/40", "700", 1), strings.Replace(body, "101a", "101g", 1), strings.Replace(body, "101a", "221b", 1), strings.Replace(body, "01\"", "GG\"", 1), strings.Replace(body, "noreply", "bogus", 1)} {
		if _, err := compareCapture([]byte(s)); err == nil {
			t.Error("bad capture accepted", s)
		}
	}
}
