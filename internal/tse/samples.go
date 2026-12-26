package tse

import (
	"encoding/binary"
	"encoding/hex"
)

type Signal struct {
	Scale      Scale `json:"scale"`
	labels     map[int32]string
	Revision   uint16   `json:"definition_revision"`
	Ordinal    int      `json:"ordinal"`
	Item       uint16   `json:"item_id"`
	Label      string   `json:"recorded_label"`
	Unit       string   `json:"unit"`
	Frame      uint16   `json:"frame"`
	First      uint16   `json:"first_bit"`
	Last       uint16   `json:"last_bit"`
	Kind       uint16   `json:"display_kind"`
	HelpEntry  *int     `json:"playback_help_entry"`
	HelpID     *uint32  `json:"playback_help_id"`
	References []uint32 `json:"references,omitempty"`
	Samples    []Sample `json:"samples"`
}

type Sample struct {
	Display  *string `json:"display_text"`
	Reason   string  `json:"display_status,omitempty"`
	Snapshot string  `json:"snapshot_value,omitempty"`
	Packet   int     `json:"packet_index"`
	Tick     uint32  `json:"tick"`
	Elapsed  uint32  `json:"elapsed_ms"`
	Source   string  `json:"source_bytes"`
	Raw      *int32  `json:"raw"`
	Status   string  `json:"status,omitempty"`
}

func (s *System) readBuffers(c *cursor, b *limits) {
	check(b.systems > 0, "too many systems")
	b.systems--
	layout, definitions, ring := c.block(), c.block(), c.block()
	version := layout.word()
	layout.word()
	n := layout.long()
	check(version >= 1 && version <= 3 && n <= 256, "unsupported frame layout")
	order, sizes := layout.take(512), layout.take(512)
	standards := map[uint32]uint32{}
	if version >= 2 {
		for range layout.long() {
			id, v := layout.long(), layout.long()
			if _, ok := standards[id]; id <= 0xffff && !ok {
				standards[id] = v
			}
		}
	}
	layout.done()
	check(definitions.word() == 1, "unsupported signal table revision")
	definitions.word()
	count := int(definitions.long())
	check(count <= b.signals && count <= len(definitions)/4, "invalid signal count")
	b.signals -= count
	s.Signals = make([]Signal, count)
	for i := range s.Signals {
		d := definitions.block()
		rev := d.word()
		check(rev >= 1 && rev <= 4, "unsupported signal revision")
		d.word()
		sig := &s.Signals[i]
		sig.Revision = rev
		sig.Ordinal = i
		sig.Item = d.word()
		if rev == 4 {
			sig.Frame = d.word()
		} else {
			sig.Frame = uint16(d.take(1)[0])
		}
		sig.First, sig.Last = d.word(), d.word()
		sig.Label = d.text()
		d.text()
		sig.Unit = d.text()
		sig.Kind = d.word()
		sig.readScale(&d)
		if rev >= 2 {
			var key uint32
			if rev == 2 {
				key = uint32(d.word())
			} else {
				key = d.long()
			}
			sig.References = []uint32{key, d.long(), d.long()}
		}
		d.done()
	}
	definitions.done()
	check(ring.word() == 1, "unsupported ring version")
	ring.word()
	phase := ring.long()
	ring.word()
	check(phase <= 1, "unknown packet phase")
	if len(ring) == 0 {
		return
	}

	// The second phase contains only the first frame of each packet.
	type span struct{ start, size int }
	frames := map[uint16]span{}
	packetSize := 4
	for i := range int(n) {
		id := binary.LittleEndian.Uint16(order[i*2:])
		_, dup := frames[id]
		check(id < 256 && !dup, "invalid frame index")
		if phase == 1 && i != 0 {
			continue
		}
		size := int(binary.LittleEndian.Uint16(sizes[id*2:]))
		check(size > 0, "empty packet frame")
		frames[id] = span{packetSize, size}
		packetSize += size
	}
	check(packetSize > 4, "no packet frames")
	capacity, free, start := int(ring.long()), int(ring.long()), ring.long()
	read, write, used, stored := int(ring.long()), int(ring.long()), int(ring.long()), int(ring.long())
	check(int(start) == read && read <= capacity && write <= capacity && free <= capacity && used <= capacity && stored == len(ring), "invalid ring bounds")
	available := capacity - free
	full := stored == capacity && used == available
	compact := read == 0 && write == used && used == stored && (used == available || (available >= packetSize && used == available+packetSize))
	check((full || compact) && available%packetSize == 0, "invalid packet storage")
	packets := available / packetSize
	check(packets <= b.samples/max(1, count), "too many samples")
	b.samples -= packets * max(1, count)
	if packets == 0 {
		return
	}
	if read == capacity {
		read = 0
	}
	var first uint32
	var scratch []byte
	for i := range packets {
		var packet []byte
		if read+packetSize <= stored {
			packet = ring[read : read+packetSize]
		} else {
			scratch = append(scratch[:0], ring[read:]...)
			packet = append(scratch, ring[:read+packetSize-stored]...)
		}
		read = (read + packetSize) % stored
		tick := binary.LittleEndian.Uint32(packet)
		if i == 0 {
			first = tick
		}
		for j := range s.Signals {
			sig := &s.Signals[j]
			if f, ok := frames[sig.Frame]; ok {
				x := Sample{Packet: i, Tick: tick, Elapsed: tick - first}
				x.decode(sig, packet[f.start:f.start+f.size], standards[uint32(sig.Item)])
				x.format(sig)
				if x.Display != nil {
					b.text += len(*x.Display)
					check(b.text <= MaxSize, "display text exceeds 64 MiB")
				}
				sig.Samples = append(sig.Samples, x)
			}
		}
	}
}

func (x *Sample) decode(sig *Signal, frame []byte, standard uint32) {
	first, last := int(sig.First), int(sig.Last)
	lo, hi := first/8, last/8+1
	wide := sig.Kind == 4 || sig.Kind == 31 || sig.Kind == 32
	if first > last || hi > len(frame) || hi-lo > 20 || (!wide && hi-lo > 4) {
		x.Status = "unsupported bit range"
		return
	}
	src := frame[lo:hi]
	x.Source = hex.EncodeToString(src)
	var raw uint32
	switch sig.Kind {
	case 4, 32:
		x.Status = "byte array"
		return
	case 31:
		for i, v := range src[max(0, len(src)-4):] {
			raw |= uint32(v) << (8 * i)
		}
	default:
		for _, v := range src {
			raw = raw<<8 | uint32(v)
		}
		raw >>= 7 - last%8
		raw &= (1 << (last - first + 1)) - 1
		raw -= standard
	}
	value := int32(raw)
	x.Raw = &value
}
