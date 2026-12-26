package tse

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
)

// A repeated clock tick can contain several different packets from one ECU.
type instant struct {
	ms         int64
	occurrence int
}

func compareInstant(a, b instant) int {
	if c := cmp.Compare(a.ms, b.ms); c != 0 {
		return c
	}
	return cmp.Compare(a.occurrence, b.occurrence)
}

// Playback keeps one independent packet position for each recorded system.
type Playback struct {
	capture   *Capture
	origin    uint32
	timeline  []instant
	clocks    [][]instant
	positions []int
}

type Frame struct {
	Index, Count int
	ElapsedMS    int64
	Tick         uint32
	DelayMS      int64
	Rows         []Reading
	Outside      []int
}

type Reading struct {
	System      int
	ECU         uint32
	Ordinal     int
	Item        uint16
	Label, Unit string
	Sample      *Sample
}

// NewPlayback joins systems by packet time. Every sampled definition from a
// given system shares its frame clock, regardless of the display selection.
func NewPlayback(c *Capture) (*Playback, error) {
	p := &Playback{capture: c, clocks: make([][]instant, len(c.Systems)), positions: make([]int, len(c.Systems))}
	for i, s := range c.Systems {
		p.positions[i] = -1
		var samples []Sample
		for _, sig := range s.Signals {
			if len(sig.Samples) > 0 {
				samples = sig.Samples
				break
			}
		}
		if len(samples) == 0 {
			continue
		}
		if len(p.timeline) == 0 {
			p.origin = samples[0].Tick
		}
		start := int64(int32(samples[0].Tick - p.origin))
		clock := make([]instant, len(samples))
		for j, x := range samples {
			clock[j].ms = start + int64(x.Elapsed)
			if j > 0 {
				if clock[j].ms < clock[j-1].ms {
					return nil, fmt.Errorf("ECU %04d packet clock runs backwards", s.ECU)
				}
				if clock[j].ms == clock[j-1].ms {
					clock[j].occurrence = clock[j-1].occurrence + 1
				}
			}
		}
		p.clocks[i] = clock
		p.timeline = append(p.timeline, clock...)
	}
	if len(p.timeline) == 0 {
		return nil, fmt.Errorf("no recorded signal samples in this capture")
	}
	slices.SortFunc(p.timeline, compareInstant)
	p.timeline = slices.Compact(p.timeline)
	if p.timeline[len(p.timeline)-1].ms-p.timeline[0].ms >= 1<<31 {
		return nil, fmt.Errorf("ambiguous packet clock range")
	}
	return p, nil
}

// Seek steps through recorded instants, or visits the selected flag. At a
// flag outside an ECU's time range, its previous cursor stays in place.
func (p *Playback) Seek(index, flag int) (Frame, error) {
	var f Frame
	f.Count = len(p.timeline)
	var target instant
	switch {
	case flag >= 0:
		if flag >= len(p.capture.Flags) {
			return f, fmt.Errorf("unknown recording flag")
		}
		target = instant{int64(int32(p.capture.Flags[flag].Tick - p.origin)), f.Count}
		index = max(0, preceding(p.timeline, target))
	case index >= 0 && index < f.Count:
		target = p.timeline[index]
	default:
		return f, fmt.Errorf("unknown packet position")
	}
	f.Index = index
	f.Tick = p.origin + uint32(target.ms)
	f.ElapsedMS = target.ms - p.timeline[0].ms
	if index+1 < f.Count {
		f.DelayMS = p.timeline[index+1].ms - p.timeline[index].ms
	}
	for i, s := range p.capture.Systems {
		clock := p.clocks[i]
		if flag >= 0 && (len(clock) == 0 || target.ms < clock[0].ms || target.ms > clock[len(clock)-1].ms) {
			f.Outside = append(f.Outside, i)
		} else {
			p.positions[i] = preceding(clock, target)
		}
		for j := range s.Signals {
			sig := &s.Signals[j]
			row := Reading{System: i, ECU: s.ECU, Ordinal: sig.Ordinal, Item: sig.Item, Label: sig.Label, Unit: sig.Unit}
			if k := p.positions[i]; k >= 0 && k < len(sig.Samples) {
				row.Sample = &sig.Samples[k]
			}
			f.Rows = append(f.Rows, row)
		}
	}
	return f, nil
}

func preceding(clock []instant, t instant) int {
	return sort.Search(len(clock), func(i int) bool { return compareInstant(clock[i], t) > 0 }) - 1
}
