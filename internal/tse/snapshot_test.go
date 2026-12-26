package tse

import (
	"encoding/json"
	"strings"
	"testing"
)

func checkSnapshotMap(t *testing.T, read func(string) []byte) {
	var input struct {
		Number  int
		Stamp   string   `json:"recorded_at"`
		Times   []uint32 `json:"sample_times_ms"`
		Columns []struct {
			Name, Unit string
			Values     []string
		}
	}
	if err := json.Unmarshal(read("synthetic-snapshot-graph.json"), &input); err != nil {
		t.Fatal(err)
	}
	var signals []*Signal
	for _, column := range input.Columns {
		s := &Signal{Label: column.Name, Unit: column.Unit}
		for i, value := range column.Values {
			s.Samples = append(s.Samples, Sample{Tick: input.Times[i], Snapshot: value})
		}
		signals = append(signals, s)
	}
	text, err := snapshotText(input.Number, input.Stamp, signals)
	if err != nil || text != string(read("synthetic-snapshot-table.txt")) {
		t.Fatalf("snapshot text mismatch: %v", err)
	}
	event, err := Parse(read("synthetic-decimal-playback.tse"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewPlayback(&event.Captures[1])
	if err != nil {
		t.Fatal(err)
	}
	data, err := p.Snapshot(0, []int{0, 1})
	if err != nil || !strings.HasSuffix(data, "00:00.000\t1.240000\t124.000000\r\n00:00.041\t-0.140000\t-14.000000\r\n00:00.099\t0.010000\t1.000000\r\n") {
		t.Fatalf("wrong numeric rows: %v %q", err, data)
	}
}

func TestSnapshotTable(t *testing.T) {
	c := Capture{Index: 1, Time: [8]uint16{2026, 12, 6, 5, 14, 30, 0, 0}, Systems: []System{clockSystem(42, 0, 41, 99)}}
	s := &c.Systems[0].Signals[0]
	for i := range s.Samples {
		s.Samples[i].Snapshot = "1.000000"
	}
	b := *s
	b.Unit = "V"
	c.Systems[0].Signals = append(c.Systems[0].Signals, b)
	p, err := NewPlayback(&c)
	if err != nil {
		t.Fatal(err)
	}
	text, err := p.Snapshot(0, []int{0, 1})
	want := "Tester Snapshot Data 2 \t12/05/2026 14:30:00\r\nSample Time\tDuplicate\tDuplicate\r\nMM:SS.mmm\t\tV\r\n" +
		"00:00.000\t1.000000\t1.000000\r\n00:00.000\t1.000000\t1.000000\r\n00:00.058\t1.000000\t1.000000\r\n"
	if err != nil || text != want {
		t.Fatalf("wrong snapshot: %q %v", text, err)
	}
	for _, bad := range [][]int{nil, {0, 0}, {1, 0}, {-1}, {2}} {
		if _, err := p.Snapshot(0, bad); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	if _, err := p.Snapshot(1, []int{0}); err == nil {
		t.Fatal("unknown system")
	}
	c.Systems[0].Signals[1].Samples = nil
	if _, err := p.Snapshot(0, []int{0, 1}); err == nil {
		t.Fatal("ragged snapshot")
	}
	c.Systems[0].Signals[0].Samples[0].Snapshot = ""
	if _, err := p.Snapshot(0, []int{0}); err == nil {
		t.Fatal("missing conversion")
	}
}

func TestSnapshotClockWrap(t *testing.T) {
	if recordedAt([8]uint16{2026, 2, 0, 29}) != "" || recordedAt([8]uint16{}) != "" {
		t.Fatal("invented date")
	}
	s := Signal{Samples: []Sample{{Tick: 0xfffffff0, Snapshot: "1"}, {Tick: 25, Snapshot: "2"}}}
	text, err := snapshotText(1, "", []*Signal{&s})
	if err != nil || !strings.HasSuffix(text, "00:00.041\t2\r\n") {
		t.Fatalf("clock wrap: %v %s", err, text)
	}
	s.Label = "bad\tlabel"
	if _, err := snapshotText(1, "", []*Signal{&s}); err == nil {
		t.Fatal("accepted tab in label")
	}
}
