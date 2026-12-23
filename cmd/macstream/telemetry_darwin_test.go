package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSendUsageMatchesUmami(t *testing.T) {
	var got struct {
		Type    string
		Payload map[string]any
	}
	var agent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent = r.UserAgent()
		json.NewDecoder(r.Body).Decode(&got)
	}))
	defer server.Close()
	if err := sendUsage(server.URL, usageEvent{"site", "macstream.app", "/live-data", "", nil}); err != nil {
		t.Fatal(err)
	}
	if got.Type != "event" || got.Payload["url"] != "/live-data" || got.Payload["website"] != "site" {
		t.Fatalf("payload %+v", got)
	}
	if _, named := got.Payload["name"]; named {
		t.Fatal("a page view must not carry an event name")
	}
	if !strings.HasPrefix(agent, "Mozilla/5.0 (Macintosh;") {
		t.Fatalf("Umami treats %q as a bot", agent)
	}
}

func TestCrashReportURL(t *testing.T) {
	if crashReportURL("\n") != "" {
		t.Fatal("no crash, no report")
	}
	report := "panic: bad reply from JTDDEM00000000001\n\ngoroutine 1 [running]:\n" + strings.Repeat("main.frame()\n", 2000)
	link := crashReportURL(report)
	if len(link) > 8000 {
		t.Fatalf("link is %d bytes", len(link))
	}
	query, err := url.ParseQuery(strings.SplitN(link, "?", 2)[1])
	if err != nil {
		t.Fatal(err)
	}
	if query.Get("title") != "Crash: panic: bad reply from [VIN removed]" || strings.Contains(query.Get("body"), "JTDDEM") {
		t.Fatalf("title %q, VIN left in the body", query.Get("title"))
	}
	if !strings.Contains(query.Get("body"), "goroutine 1 [running]") {
		t.Fatal("truncation dropped the crashing goroutine")
	}
}
