package tse

// OperationHistory belongs to one directory entry. A repeated ECU number
// alone cannot establish that two reports came from the same entry.
type OperationHistory struct {
	ECU            uint32              `json:"ecu"`
	DirectoryIndex int                 `json:"directory_index"`
	Index          int                 `json:"index"`
	Name           string              `json:"text"`
	Time           [8]uint16           `json:"time_words"`
	Text           string              `json:"second_text"`
	Words          [6]uint16           `json:"header_words"`
	Flag           byte                `json:"header_byte"`
	Metadata       []OperationMetadata `json:"metadata_rows"`
	Groups         []OperationGroup    `json:"groups"`
	Extended       []OperationGroup    `json:"extended_groups"`
	Details        [3]StampSection     `json:"details"`
	Sets           [][12]StampDetail   `json:"detail_groups"`
}

type OperationMetadata struct {
	Name   string `json:"text"`
	Number uint32 `json:"number"`
	Text   string `json:"second_text"`
	Word   uint16 `json:"word"`
}

type OperationGroup struct {
	Numbers [3]uint32       `json:"numbers"`
	Name    string          `json:"text"`
	Items   []OperationItem `json:"items"`
}

type OperationItem struct {
	Number  uint32           `json:"number"`
	Flag    byte             `json:"byte"`
	Name    string           `json:"text"`
	Text    string           `json:"second_text"`
	Value   *uint32          `json:"value,omitempty"`
	Note    string           `json:"third_text"`
	Details *[3]StampSection `json:"details,omitempty"`
	Word    uint16           `json:"final_word"`
}

func (r OperationHistory) RecordedAt() string { return recordedAt(r.Time) }

func (c *cursor) operationGroups(extended bool) []OperationGroup {
	var out []OperationGroup
	for range c.word() {
		g := OperationGroup{Numbers: [3]uint32{c.long(), c.long(), uint32(c.take(1)[0])}, Name: c.text()}
		for range c.word() {
			item := OperationItem{Number: c.long(), Flag: c.take(1)[0], Name: c.text(), Text: c.text()}
			if !extended {
				v := c.long()
				item.Value = &v
			}
			item.Note = c.text()
			if extended {
				details := c.stampTriple()
				item.Details = &details
			}
			item.Word = c.word()
			g.Items = append(g.Items, item)
		}
		out = append(out, g)
	}
	return out
}

func (c *cursor) operationHistory(owner uint32, directory, index int) OperationHistory {
	r := OperationHistory{ECU: owner, DirectoryIndex: directory, Index: index, Name: c.text(), Time: c.timestamp(), Text: c.text()}
	for i := range r.Words {
		r.Words[i] = c.word()
	}
	r.Flag = c.take(1)[0]
	for range c.word() {
		r.Metadata = append(r.Metadata, OperationMetadata{c.text(), c.long(), c.text(), c.word()})
	}
	r.Groups = c.operationGroups(false)
	r.Extended = c.operationGroups(true)
	r.Details = c.stampTriple()
	for range c.word() {
		r.Sets = append(r.Sets, c.stampGroup())
	}
	c.take(80)
	return r
}
