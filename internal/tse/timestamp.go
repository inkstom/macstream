package tse

// TimeStamp is a saved report. The report clock does not identify when
// a particular fault occurred, or which clock a control module uses.
type TimeStamp struct {
	Word    uint16            `json:"record_word"`
	Name    string            `json:"record_text"`
	Time    [8]uint16         `json:"time_words"`
	Text    string            `json:"second_text"`
	Pair    [2]StampSection   `json:"detail_pair"`
	Groups  [][12]StampDetail `json:"detail_groups"`
	Systems []StampSystem     `json:"system_rows"`
}

type StampSystem struct {
	Word   uint16          `json:"word"`
	Name   string          `json:"text"`
	Values [2]uint32       `json:"values"`
	Text   string          `json:"second_text"`
	Header [4]uint32       `json:"header_values"`
	Codes  []StampCode     `json:"standard_codes"`
	Faults []Fault         `json:"phase5_faults"`
	Pair   [2]StampSection `json:"detail_pair"`
	Final  uint32          `json:"final_value"`
}

type StampCode struct {
	Word    uint16       `json:"word"`
	Code    string       `json:"text"`
	Number  uint32       `json:"number"`
	Name    string       `json:"second_text"`
	Values  [2]uint32    `json:"values"`
	Texts   [5]string    `json:"texts"`
	Extra   [4]uint32    `json:"extra_values"`
	Text    string       `json:"final_text"`
	Byte    byte         `json:"final_byte"`
	Entries []StampEntry `json:"entries"`
}

type StampEntry struct {
	Number   uint32          `json:"number"`
	Text     string          `json:"text"`
	Sections [3]StampSection `json:"sections"`
	Final    uint32          `json:"final_number"`
	Details  [12]StampDetail `json:"details"`
}

type StampSection struct {
	Values []uint32    `json:"values"`
	Detail StampDetail `json:"detail"`
}

// Preserve order and widths without interpreting unsourced time units.
type StampDetail struct {
	Word    uint16      `json:"word"`
	Texts   [3]string   `json:"texts"`
	Flags   [2]byte     `json:"flags"`
	Values  [6]uint32   `json:"values"`
	Items   []StampItem `json:"items"`
	Summary [4]uint32   `json:"summary"`
	Entries []StampNote `json:"entries"`
}

type StampItem struct {
	Number uint32    `json:"number"`
	Text   string    `json:"text"`
	Values [3]uint32 `json:"values"`
}

type StampNote struct {
	Number uint32 `json:"number"`
	Text   string `json:"text"`
	Byte   byte   `json:"byte"`
}

func (s TimeStamp) RecordedAt() string { return recordedAt(s.Time) }

func (c *cursor) stampDetail() StampDetail {
	var d StampDetail
	d.Word = c.word()
	for i := range d.Texts {
		d.Texts[i] = c.text()
	}
	copy(d.Flags[:], c.take(2))
	d.Values = [6]uint32{c.long(), c.long(), c.long(), uint32(c.word()), uint32(c.take(1)[0]), uint32(c.word())}
	for range c.word() {
		d.Items = append(d.Items, StampItem{c.long(), c.text(), [3]uint32{c.long(), c.long(), uint32(c.take(1)[0])}})
	}
	for i := range d.Summary {
		d.Summary[i] = c.long()
	}
	for range c.word() {
		d.Entries = append(d.Entries, StampNote{c.long(), c.text(), c.take(1)[0]})
	}
	return d
}

func (c *cursor) stampPair() [2]StampSection {
	var p [2]StampSection
	for i := range p {
		p[i] = StampSection{[]uint32{c.long(), c.long(), c.long()}, c.stampDetail()}
	}
	return p
}

func (c *cursor) stampGroup() (g [12]StampDetail) {
	for i := range g {
		g[i] = c.stampDetail()
	}
	return g
}

func (c *cursor) stampTriple() (sections [3]StampSection) {
	pair := c.stampPair()
	copy(sections[:], pair[:])
	sections[2] = StampSection{[]uint32{c.long()}, c.stampDetail()}
	return sections
}

func (c *cursor) stampCode() StampCode {
	d := StampCode{Word: c.word(), Code: c.text(), Number: c.long(), Name: c.text()}
	d.Values = [2]uint32{c.long(), uint32(c.take(1)[0])}
	for i := range d.Texts {
		d.Texts[i] = c.text()
	}
	for i := range d.Extra {
		d.Extra[i] = c.long()
	}
	d.Text, d.Byte = c.text(), c.take(1)[0]
	for range c.word() {
		x := StampEntry{Number: c.long(), Text: c.text()}
		x.Sections = c.stampTriple()
		x.Final = c.long()
		x.Details = c.stampGroup()
		d.Entries = append(d.Entries, x)
	}
	return d
}

func (c *cursor) stampSystem() StampSystem {
	s := StampSystem{Word: c.word(), Name: c.text(), Values: [2]uint32{c.long(), c.long()}, Text: c.text()}
	s.Header = [4]uint32{c.long(), uint32(c.take(1)[0]), uint32(c.word()), c.long()}
	for range c.word() {
		s.Codes = append(s.Codes, c.stampCode())
	}
	for range c.word() {
		s.Faults = append(s.Faults, c.fault())
	}
	s.Pair = c.stampPair()
	s.Final = c.long()
	return s
}

func timeStamps(c cursor) []TimeStamp {
	c.header(0xffffff12, 0x1027)
	var reports []TimeStamp
	for range c.word() {
		r := TimeStamp{Word: c.word(), Name: c.text(), Time: c.timestamp(), Text: c.text(), Pair: c.stampPair()}
		for range c.word() {
			r.Groups = append(r.Groups, c.stampGroup())
		}
		for range c.word() {
			r.Systems = append(r.Systems, c.stampSystem())
		}
		c.take(80)
		reports = append(reports, r)
	}
	c.done()
	return reports
}
