package tse

import (
	"math"
	"slices"
	"sort"
)

// Trace uses elapsed milliseconds, except when scope packets share a
// timestamp. In that case X is the zero-based playback step. DurationMS
// always records the actual elapsed time, including a possible zero.
type Trace struct {
	StepCount  int
	Points     [][2]float64
	DurationMS int64
	Basis      string
}

func (p *Playback) IndexAt(ms int64) int {
	start := p.timeline[0].ms
	end := p.timeline[len(p.timeline)-1].ms
	target := start + min(max(ms, 0), end-start)
	return sort.Search(len(p.timeline), func(i int) bool { return p.timeline[i].ms > target }) - 1
}

func (p *Playback) Trace(system, ordinal int) Trace {
	if system < 0 || system >= len(p.capture.Systems) {
		return Trace{}
	}
	signals := p.capture.Systems[system].Signals
	if ordinal < 0 || ordinal >= len(signals) {
		return Trace{}
	}
	sig := &signals[ordinal]
	if len(sig.Samples) == 0 {
		return Trace{}
	}
	samples := sig.Samples
	base := p.timeline[0].ms
	result := Trace{DurationMS: p.timeline[len(p.timeline)-1].ms - base, Basis: "Raw counts"}
	scaled := sig.Kind <= 2 && sig.Scale.valid() && sig.Scale.Places <= 6 && sig.Item != 337 && sig.Item != 10000
	if scaled {
		result.Basis = "Scaled value"
		if sig.Unit != "" {
			result.Basis = sig.Unit
		}
	}
	if sig.Kind == 28 {
		result.Basis = "Floating point · " + sig.Unit
	}
	// Preserve time order within each horizontal pixel, including short peaks.
	// The packet cursor always uses the full-resolution timeline.
	const pixels = 720
	bucket := -1
	var first, low, high, last int
	var lo, hi float64
	value := func(i int) float64 {
		raw := *samples[i].Raw
		if scaled {
			return float64(sig.Scale.integer(uint32(raw), int(sig.Last)-int(sig.First)+1)) / math.Pow10(int(sig.Scale.Places))
		}
		if sig.Kind == 28 {
			return float64(math.Float32frombits(uint32(raw)))
		}
		return float64(raw)
	}
	clock := p.clocks[system]
	var steps []int
	if p.capture.Scope != nil && slices.ContainsFunc(p.timeline, func(t instant) bool { return t.occurrence > 0 }) {
		result.StepCount = len(p.timeline)
		steps = make([]int, len(clock))
		j := 0
		for i, point := range clock {
			for p.timeline[j] != point {
				j++
			}
			steps[i] = j
		}
	}
	position := func(i int) int64 {
		if steps != nil {
			return int64(steps[i])
		}
		return clock[i].ms - base
	}
	width := result.DurationMS + 1
	if steps != nil {
		width = int64(result.StepCount)
	}
	flush := func() {
		indices := []int{first, low, high, last}
		slices.Sort(indices)
		for _, i := range slices.Compact(indices) {
			result.Points = append(result.Points, [2]float64{float64(position(i)), value(i)})
		}
	}
	for i, x := range samples {
		if x.Raw == nil {
			return Trace{}
		}
		v := value(i)
		if sig.Kind == 28 && (math.IsNaN(v) || v < math.MinInt32 || v >= 1<<31) {
			return Trace{}
		}
		bin := i
		if len(samples) > pixels*2 {
			bin = int(position(i) * pixels / width)
		}
		if bin != bucket {
			if bucket >= 0 {
				flush()
			}
			bucket = bin
			first, low, high = i, i, i
			lo, hi = v, v
		}
		if v < lo {
			low, lo = i, v
		}
		if v > hi {
			high, hi = i, v
		}
		last = i
	}
	flush()
	return result
}
