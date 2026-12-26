package tse

import "slices"

// RecordedTest describes a historical recording only.
type RecordedTest struct {
	Number        uint32   `json:"number"`
	Label         string   `json:"label"`
	SecondNumber  uint32   `json:"second_number"`
	SecondLabel   string   `json:"second_label"`
	Substitute    uint32   `json:"substitute"`
	Original      uint16   `json:"original"`
	IncludeExtras uint32   `json:"include_extras"`
	ExtraIDs      []uint16 `json:"extra_ids"`
}

func (c *cursor) recordedTest() *RecordedTest {
	t := &RecordedTest{Number: c.long(), Label: c.text(), SecondNumber: c.long(), SecondLabel: c.text()}
	// Skip grouped parameters and paired details. Only the final selection
	// controls are used for reconstructing the first playback column.
	for range c.word() {
		c.take(8)
		for range c.word() {
			c.take(8)
			c.text()
			c.take(8)
		}
	}
	for range c.word() {
		c.long()
		c.text()
		c.take(2)
		for side := range 2 {
			c.take(17)
			for range c.word() {
				c.long()
				c.text()
				if side == 0 {
					c.take(8)
				} else {
					c.take(int(c.word()))
					c.take(int(c.word()))
				}
				c.take(1)
			}
			c.take(16)
		}
	}
	t.Substitute, t.Original, t.IncludeExtras = c.long(), c.word(), c.long()
	t.ExtraIDs = c.ids()
	return t
}

func (t *RecordedTest) adjust(s *System) {
	ids := s.DisplayIDs
	if i := slices.Index(ids, t.Original); t.Original != 0 && i >= 0 {
		ids = slices.Delete(ids, i, i+1)
	}
	if t.Substitute == 1 && !slices.Contains(ids, 8500) {
		ids = append(ids, 8500)
	}
	if t.IncludeExtras != 0 {
		seen := make(map[uint16]bool, len(ids))
		for _, id := range ids {
			seen[id] = true
		}
		for _, id := range t.ExtraIDs {
			if !seen[id] {
				ids = append(ids, id)
				seen[id] = true
			}
		}
	}
	s.DisplayIDs = ids
}
