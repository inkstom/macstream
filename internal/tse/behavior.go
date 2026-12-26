package tse

// Vehicle-wide ROBCommon entries and per-ECU ROB entries have different
// layouts. Nil DirectoryIndex distinguishes common history even for ECU 0.
type BehaviorReport struct {
	DirectoryIndex *int                `json:"directory_index"`
	ECU            uint32              `json:"ecu,omitempty"`
	Index          int                 `json:"index"`
	Name           string              `json:"text"`
	Time           [8]uint16           `json:"time_words"`
	Text           string              `json:"second_text"`
	Number         uint32              `json:"number"`
	Pairs          [][2]uint32         `json:"pairs,omitempty"`
	Header         []uint16            `json:"header_words,omitempty"`
	Codes          []BehaviorCode      `json:"codes,omitempty"`
	Pair           [2]StampSection     `json:"detail_pair"`
	Groups         [][12]StampDetail   `json:"detail_groups"`
	Tables         []BehaviorTable     `json:"tables,omitempty"`
	Values         []OperationMetadata `json:"value_groups,omitempty"`
	Final          []uint16            `json:"final_words,omitempty"`
}

type BehaviorCode struct {
	Word     uint16          `json:"word"`
	Code     string          `json:"text"`
	Number   uint32          `json:"number"`
	Name     string          `json:"second_text"`
	Values   []uint32        `json:"values"`
	Sections [3]StampSection `json:"detail_sections"`
	Final    uint32          `json:"final_number"`
	Details  [6]StampDetail  `json:"details"`
	Fields   []BehaviorField `json:"fields"`
}

type BehaviorField struct {
	Word       uint16          `json:"word"`
	Descriptor StampDetail     `json:"descriptor"`
	Number     uint32          `json:"number"`
	Values     []BehaviorValue `json:"values"`
}

type BehaviorValue struct {
	Flag byte   `json:"byte"`
	Text string `json:"text"`
}

type BehaviorTable struct {
	Number uint32        `json:"number"`
	Word   uint16        `json:"word"`
	Name   string        `json:"text"`
	Rows   []BehaviorRow `json:"entries"`
}

type BehaviorRow struct {
	Word   uint16               `json:"word"`
	Name   string               `json:"text"`
	Groups [4]OperationMetadata `json:"groups"`
	Text   string               `json:"final_text"`
	Final  uint16               `json:"final_word"`
}

func (r *BehaviorReport) RecordedAt() string { return recordedAt(r.Time) }

func (c *cursor) behaviorCode() BehaviorCode {
	x := BehaviorCode{Word: c.word(), Code: c.text(), Number: c.long(), Name: c.text(), Values: c.numbers(1, 4, 4, 4, 4), Sections: c.stampTriple(), Final: c.long()}
	for i := range x.Details {
		x.Details[i] = c.stampDetail()
	}
	for range c.word() {
		d := BehaviorField{Word: c.word(), Descriptor: c.stampDetail(), Number: c.long()}
		for range c.word() {
			d.Values = append(d.Values, BehaviorValue{c.take(1)[0], c.text()})
		}
		x.Fields = append(x.Fields, d)
	}
	return x
}

func (c *cursor) behaviorValues(rows []OperationMetadata) {
	for i := range rows {
		rows[i] = OperationMetadata{c.text(), c.long(), c.text(), c.word()}
	}
}

func (c *cursor) behaviorReport(owner uint32, directory *int, index int) BehaviorReport {
	r := BehaviorReport{ECU: owner, DirectoryIndex: directory, Index: index, Name: c.text(), Time: c.timestamp(), Text: c.text(), Number: c.long()}
	if directory == nil {
		for range c.word() {
			r.Pairs = append(r.Pairs, [2]uint32{c.long(), uint32(c.word())})
		}
	} else {
		r.Header = make([]uint16, 4)
		c.reportWords(r.Header)
		for range c.word() {
			r.Codes = append(r.Codes, c.behaviorCode())
		}
	}
	r.Pair = c.stampPair()
	for range c.word() {
		r.Groups = append(r.Groups, c.stampGroup())
	}
	if directory == nil {
		return r
	}
	for range c.word() {
		t := BehaviorTable{Number: c.long(), Word: c.word(), Name: c.text()}
		for range c.word() {
			row := BehaviorRow{Word: c.word(), Name: c.text()}
			c.behaviorValues(row.Groups[:])
			row.Text, row.Final = c.text(), c.word()
			t.Rows = append(t.Rows, row)
		}
		r.Tables = append(r.Tables, t)
	}
	r.Values = make([]OperationMetadata, 3)
	c.behaviorValues(r.Values)
	r.Final = make([]uint16, 6)
	c.reportWords(r.Final)
	c.take(80)
	return r
}
