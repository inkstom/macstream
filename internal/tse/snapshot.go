package tse

import (
	"fmt"
	"strings"
	"time"
)

// Preserve the recorded wall clock. Missing and impossible dates stay blank.
func recordedAt(w [8]uint16) string {
	if w[0] < 1601 || w[0] > 9999 || w[1] < 1 || w[1] > 12 || w[3] == 0 || w[4] > 23 || w[5] > 59 || w[6] > 59 || w[7] > 999 {
		return ""
	}
	d := time.Date(int(w[0]), time.Month(w[1]), int(w[3]), int(w[4]), int(w[5]), int(w[6]), 0, time.UTC)
	if d.Day() != int(w[3]) {
		return ""
	}
	return d.Format("01/02/2006 15:04:05")
}

// Snapshot exports one row per recorded packet. Only fields from the same
// system can share that clock. Ordinals retain repeated names and item IDs.
func (p *Playback) Snapshot(system int, ordinals []int) (string, error) {
	if system < 0 || system >= len(p.capture.Systems) || len(ordinals) == 0 {
		return "", fmt.Errorf("select numeric signals from one ECU")
	}
	signals := p.capture.Systems[system].Signals
	var columns []*Signal
	previous := -1
	for _, index := range ordinals {
		if index <= previous || index >= len(signals) {
			return "", fmt.Errorf("invalid signal order")
		}
		previous = index
		columns = append(columns, &signals[index])
	}
	return snapshotText(p.capture.Index+1, recordedAt(p.capture.Time), columns)
}

func snapshotText(number int, stamp string, columns []*Signal) (string, error) {
	if len(columns) == 0 || len(columns[0].Samples) == 0 {
		return "", fmt.Errorf("no recorded samples")
	}
	clock := columns[0].Samples
	var out strings.Builder
	fmt.Fprintf(&out, "Tester Snapshot Data %d \t%s\r\nSample Time", number, stamp)
	for _, s := range columns {
		if len(s.Samples) != len(clock) {
			return "", fmt.Errorf("selected signals have different packet counts")
		}
		if strings.ContainsAny(s.Label+s.Unit, "\r\n\t\x00") {
			return "", fmt.Errorf("a signal label or unit contains a table separator")
		}
		out.WriteByte('\t')
		out.WriteString(s.Label)
	}
	out.WriteString("\r\nMM:SS.mmm")
	for _, s := range columns {
		out.WriteByte('\t')
		out.WriteString(s.Unit)
	}
	out.WriteString("\r\n")
	var origin uint32
	for i, x := range clock {
		if origin == 0 {
			origin = x.Tick
		}
		ms := x.Tick - origin
		fmt.Fprintf(&out, "%02d:%02d.%03d", ms/60000, ms/1000%60, ms%1000)
		for _, s := range columns {
			v := s.Samples[i].Snapshot
			if v == "" {
				return "", fmt.Errorf("item %d has no verified snapshot conversion at packet %d", s.Item, i)
			}
			out.WriteByte('\t')
			out.WriteString(v)
		}
		out.WriteString("\r\n")
		if out.Len() > MaxSize {
			return "", fmt.Errorf("snapshot exceeds 64 MiB")
		}
	}
	return out.String(), nil
}
