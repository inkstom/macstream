package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// usageStats is switched from Settings, where it starts on. Tests leave it off so they never send anything.
var usageStats atomic.Bool

const (
	usageURL     = "https://telemetry.n8ce.com/api/send"
	usageWebsite = "4f10e60b-bedc-49ab-a886-9a1ce2b90a6a" // Umami at umami.brooke.farm
)

var usageClient = &http.Client{Timeout: 5 * time.Second}

type usageEvent struct {
	Website  string            `json:"website"`
	Hostname string            `json:"hostname"`
	URL      string            `json:"url"`
	Name     string            `json:"name,omitempty"`
	Data     map[string]string `json:"data,omitempty"`
}

// trackUsage sends one anonymous Umami event: a page view when event is empty, otherwise a named action.
// Callers pass only names from MacStream's own code, never VINs, readings, addresses or file names.
func trackUsage(page, event string, data map[string]string) {
	if !usageStats.Load() {
		return
	}
	// shortcut: a failed send is dropped, not queued; counts are approximate. Add a retry queue only if gaps matter.
	go sendUsage(usageURL, usageEvent{usageWebsite, "macstream.app", page, event, data})
}

func sendUsage(endpoint string, e usageEvent) error {
	body, err := json.Marshal(map[string]any{"type": "event", "payload": e})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	// Umami drops requests whose user agent looks like a bot, and reads the platform from it.
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) MacStream/"+appVersion())
	resp, err := usageClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("usage endpoint answered %s", resp.Status)
	}
	return nil
}

// trackAction counts a UI action. Only the adapter type and profile name go with it, never the other fields.
func trackAction(kind, driver string) {
	switch kind {
	case "page":
		trackUsage("/"+strings.ReplaceAll(strings.ToLower(driver), " ", "-"), "", nil)
	case "connect":
		trackUsage("/", kind, map[string]string{"adapter": driver})
	case "vehicle-profile":
		trackUsage("/", kind, map[string]string{"profile": driver})
	case "logging", "live-interval", "usage-stats": // settings sent at every launch, not choices
	default:
		trackUsage("/", kind, nil)
	}
}

// setUsageStats applies the Settings switch and counts a launch when it turns on.
func setUsageStats(on bool) {
	if !usageStats.Swap(on) && on {
		trackUsage("/", "launch", map[string]string{"version": appVersion(), "macos": macOSVersion(), "arch": runtime.GOARCH})
	}
}

func appVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return s.Value[:7]
			}
		}
	}
	return "dev"
}

func macOSVersion() string {
	v, _ := syscall.Sysctl("kern.osproductversion")
	return v
}

// lastCrash is the Go runtime's report of the previous run's fatal error, read at launch.
var lastCrash string

// recordCrashes reads the previous run's crash report and sends this run's fatal errors
// (Go panics, and AppKit aborts the runtime catches as SIGABRT) to a fresh file.
func recordCrashes() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	path := filepath.Join(home, "Library", "Logs", "MacStream", "Crash.log")
	previous, _ := os.ReadFile(path)
	if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
		if file, err := os.Create(path); err == nil {
			debug.SetCrashOutput(file, debug.CrashOptions{})
			file.Close() // SetCrashOutput keeps its own descriptor
		}
	}
	return string(previous)
}

var vinLike = regexp.MustCompile(`\b[A-HJ-NPR-Z0-9]{17}\b`)

// crashReportURL opens a prefilled GitHub issue for a crash report, or returns "" for none.
// The person reads the issue in the browser before submitting it; nothing is sent from the app.
func crashReportURL(report string) string {
	report = strings.TrimSpace(vinLike.ReplaceAllString(report, "[VIN removed]"))
	if report == "" {
		return ""
	}
	title, _, _ := strings.Cut(report, "\n")
	if len(title) > 80 {
		title = title[:80]
	}
	// GitHub refuses issue links much over 8 KB. The start names the error and the crashing goroutine, so keep that.
	for n := len(report); ; n -= 500 {
		body := fmt.Sprintf("MacStream %s on macOS %s (%s) quit unexpectedly.\n\n```\n%s\n```\n\nWhat were you doing when it happened?\n",
			appVersion(), macOSVersion(), runtime.GOARCH, report[:max(n, 0)])
		link := "https://github.com/inkstom/macstream/issues/new?" + url.Values{"title": {"Crash: " + title}, "body": {body}}.Encode()
		if len(link) <= 8000 || n <= 0 {
			return link
		}
	}
}
