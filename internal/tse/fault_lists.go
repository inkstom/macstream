package tse

// Legacy and Phase 5 records share eight ordered collections. A stored
// descriptor is not tied to a specific code unless its parent says so.
type FaultLists struct {
	Codes   []ReportCode      `json:"codes"`
	First   []DescriptorGroup `json:"first_descriptor_groups"`
	Second  []DescriptorGroup `json:"second_descriptor_groups"`
	Details []TextDetails     `json:"text_detail_lists"`
	Third   []DescriptorGroup `json:"third_descriptor_groups"`
	Groups  []FaultGroup      `json:"member_groups"`
	Names   []NamedRow        `json:"named_rows"`
	Pairs   [][][2]uint16     `json:"word_pair_lists"`
}

type DescriptorGroup struct {
	Values      []uint32     `json:"values"`
	Descriptors []FaultField `json:"descriptors"`
	Tail        []byte       `json:"trailing_bytes,omitempty"`
}
type TextDetails struct {
	Flag  byte       `json:"byte"`
	Items []TextItem `json:"items"`
}
type TextItem struct {
	Values [3]uint32 `json:"values"`
	Name   string    `json:"text"`
	Text   string    `json:"second_text"`
}
type FaultGroup struct {
	Name    string        `json:"text"`
	Members []FaultMember `json:"members"`
}
type FaultMember struct {
	Name   string      `json:"text"`
	Number uint32      `json:"number"`
	Text   string      `json:"second_text"`
	Values []uint32    `json:"values"`
	Pairs  [][2]uint16 `json:"pairs"`
}
type NamedRow struct {
	Name   string   `json:"text"`
	Text   string   `json:"second_text"`
	Values []uint32 `json:"values"`
}
type AuxiliaryList struct {
	Items  []StoredItem     `json:"items"`
	Groups []AuxiliaryGroup `json:"groups"`
}
type StoredItem struct {
	Bytes  []byte   `json:"bytes"`
	Number uint32   `json:"number"`
	Name   string   `json:"text"`
	Values []uint32 `json:"values"`
}
type AuxiliaryGroup struct {
	Bytes   []byte       `json:"bytes"`
	Details []FaultField `json:"details"`
}

// Widths are part of the section layout, never supplied by the event.
func (c *cursor) numbers(widths ...int) []uint32 {
	values := make([]uint32, len(widths))
	for i, w := range widths {
		switch w {
		case 1:
			values[i] = uint32(c.take(1)[0])
		case 2:
			values[i] = uint32(c.word())
		case 4:
			values[i] = c.long()
		default:
			panic("invalid record member width")
		}
	}
	return values
}

func (c *cursor) namedRows() []NamedRow {
	var rows []NamedRow
	for range c.word() {
		rows = append(rows, NamedRow{c.text(), c.text(), c.numbers(2, 2, 1, 2, 4, 2)})
	}
	return rows
}

func (c *cursor) faultGroups() []FaultGroup {
	var groups []FaultGroup
	for range c.word() {
		g := FaultGroup{Name: c.text()}
		for range c.word() {
			m := FaultMember{Name: c.text(), Number: c.long(), Text: c.text(), Values: c.numbers(1, 4, 1, 2, 4)}
			for range c.word() {
				m.Pairs = append(m.Pairs, [2]uint16{c.word(), uint16(c.take(1)[0])})
			}
			g.Members = append(g.Members, m)
		}
		groups = append(groups, g)
	}
	return groups
}

func (c *cursor) descriptorGroups(tail bool, widths ...int) []DescriptorGroup {
	var groups []DescriptorGroup
	for range c.word() {
		g := DescriptorGroup{Values: c.numbers(widths...)}
		for range c.word() {
			g.Descriptors = append(g.Descriptors, c.descriptor(0, false))
		}
		if tail {
			g.Tail = c.take(2)
		}
		groups = append(groups, g)
	}
	return groups
}

func (c *cursor) faultLists() *FaultLists {
	v := &FaultLists{Codes: c.reportCodes(0)}
	v.First = c.descriptorGroups(false, 2, 1, 4)
	v.Second = c.descriptorGroups(true, 1)
	for range c.word() {
		d := TextDetails{Flag: c.take(1)[0]}
		for range c.word() {
			d.Items = append(d.Items, TextItem{[3]uint32{c.long(), c.long(), c.long()}, c.text(), c.text()})
		}
		v.Details = append(v.Details, d)
	}
	v.Third = c.descriptorGroups(false, 1, 4, 4)
	v.Groups = c.faultGroups()
	v.Names = c.namedRows()
	for range c.word() {
		var pairs [][2]uint16
		for range c.word() {
			pairs = append(pairs, [2]uint16{c.word(), c.word()})
		}
		v.Pairs = append(v.Pairs, pairs)
	}
	return v
}

func (c *cursor) auxiliaryFields(widths ...int) []FaultField {
	var fields []FaultField
	for range c.word() {
		x := c.descriptor(4, true)
		x.Descriptor.Values = c.numbers(widths...)
		fields = append(fields, x)
	}
	return fields
}

func (c *cursor) auxiliaryLists() []AuxiliaryList {
	lists := make([]AuxiliaryList, 2)
	for i := range lists {
		for range c.word() {
			x := StoredItem{c.take(int(c.word())), c.long(), c.text(), c.numbers(4, 2, 2, 2, 4)}
			lists[i].Items = append(lists[i].Items, x)
		}
		for range c.word() {
			g := AuxiliaryGroup{c.take(int(c.word())), c.auxiliaryFields(4, 2, 4, 2, 4)}
			lists[i].Groups = append(lists[i].Groups, g)
		}
	}
	return lists
}
