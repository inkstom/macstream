package tse

type ReportCode struct {
	Word        uint16       `json:"word"`
	NameKey     uint32       `json:"name_key"`
	Value       uint32       `json:"value"`
	Flag        byte         `json:"byte"`
	Items       []CodeItem   `json:"items,omitempty"`
	Texts       [4]string    `json:"texts"`
	Extra       [4]uint32    `json:"extra_values"`
	Text        string       `json:"final_text"`
	Last        byte         `json:"final_byte"`
	Code        string       `json:"code"`
	Name        string       `json:"name"`
	Memo        string       `json:"memo"`
	Descriptors []FaultField `json:"descriptors,omitempty"`
}

type CodeItem struct {
	Values [3]uint32 `json:"values"`
	Name   string    `json:"text"`
	Text   string    `json:"second_text"`
	Flag   byte      `json:"byte"`
}

type Fault struct {
	NameKey   uint32       `json:"name_key"`
	DetailKey uint32       `json:"detail_key"`
	Type      uint32       `json:"diagnostic_type_bits"`
	Status    uint32       `json:"status_bits"`
	Packed    uint32       `json:"packed_code"`
	Code      string       `json:"code"`
	Name      string       `json:"name"`
	Detail    string       `json:"detail"`
	Fields    []FaultField `json:"fields"`
	Slots     []FaultField `json:"fixed_slots,omitempty"`
}

type FaultField struct {
	NameKey       uint32           `json:"name_key"`
	UnitKey       uint32           `json:"unit_key"`
	Display       [3]byte          `json:"display_options"`
	Conversion    [6]uint32        `json:"conversion_words"`
	Patterns      []StampItem      `json:"display_patterns,omitempty"`
	Bounds        [4]uint32        `json:"bounds"`
	Descriptor    *FieldDescriptor `json:"descriptor,omitempty"`
	Slot          *int             `json:"slot,omitempty"`
	ID            uint16           `json:"field_key"`
	DescriptorKey *uint32          `json:"descriptor_key,omitempty"`
	Label         string           `json:"field_text"`
	Unit          string           `json:"unit_text"`
	Samples       []FaultSample    `json:"samples"`
}

type FieldDescriptor struct {
	Prefix []uint32  `json:"prefix,omitempty"`
	Texts  [3]string `json:"texts"`
	Flags  [2]byte   `json:"flags"`
	Values []uint32  `json:"values,omitempty"`
}

type FaultSample struct {
	Flag  byte   `json:"byte_18"`
	Extra uint32 `json:"word_1c"`
	Raw   uint32 `json:"word_0"`
	Text  string `json:"stored_text"`
}

func (c *cursor) reportCodes(width int) []ReportCode {
	var codes []ReportCode
	for range c.word() {
		x := ReportCode{Word: c.word(), Code: c.text(), NameKey: c.long(), Name: c.text(), Value: c.long(), Flag: c.take(1)[0], Memo: c.text()}
		if width == 0 {
			for range c.word() {
				x.Items = append(x.Items, CodeItem{[3]uint32{c.long(), c.long(), uint32(c.take(1)[0])}, c.text(), c.text(), c.take(1)[0]})
			}
			for i := range x.Texts {
				x.Texts[i] = c.text()
			}
			for i := range x.Extra {
				x.Extra[i] = c.long()
			}
			x.Text, x.Last = c.text(), c.take(1)[0]
		} else {
			for _, count := range []int{2, 2, 1} {
				prefix := make([]uint32, count)
				for i := range prefix {
					prefix[i] = c.long()
				}
				d := c.descriptor(width, false)
				d.Descriptor.Prefix = prefix
				x.Descriptors = append(x.Descriptors, d)
			}
		}
		codes = append(codes, x)
	}
	return codes
}

// The key and sample layouts differ between permanent codes, legacy
// descriptor groups and auxiliary detail rows.
func (c *cursor) descriptor(width int, auxiliary bool) FaultField {
	d := FaultField{ID: c.word(), Descriptor: &FieldDescriptor{}}
	if width != 0 {
		var key uint32
		if width == 2 {
			key = uint32(c.word())
		} else {
			key = c.long()
		}
		d.DescriptorKey = &key
	}
	for i := range d.Descriptor.Texts {
		d.Descriptor.Texts[i] = c.text()
	}
	copy(d.Descriptor.Flags[:], c.take(2))
	c.fieldSamples(&d, auxiliary)
	return d
}

func (c *cursor) fieldSamples(d *FaultField, auxiliary bool) {
	d.Conversion = [6]uint32{c.long(), c.long(), c.long(), uint32(c.word()), uint32(c.take(1)[0]), uint32(c.word())}
	for range c.word() {
		d.Patterns = append(d.Patterns, StampItem{c.long(), c.text(), [3]uint32{c.long(), c.long(), uint32(c.take(1)[0])}})
	}
	for i := range d.Bounds {
		d.Bounds[i] = c.long()
	}
	for range c.word() {
		x := FaultSample{Raw: c.long()}
		if !auxiliary {
			x.Text = c.text()
		}
		x.Flag = c.take(1)[0]
		if d.Descriptor == nil {
			x.Extra = c.long()
		}
		d.Samples = append(d.Samples, x)
	}
}

func (d FaultField) populated() bool {
	return d.ID != 0 || d.NameKey != 0 || d.UnitKey != 0 || d.Label != "" || d.Unit != "" || d.Display != [3]byte{} || d.Conversion != [6]uint32{} || d.Bounds != [4]uint32{} || len(d.Patterns)+len(d.Samples) > 0
}

func (c *cursor) faultField() FaultField {
	d := FaultField{ID: c.word()}
	d.NameKey = c.long()
	d.Label = c.text()
	d.UnitKey = c.long()
	d.Unit = c.text()
	copy(d.Display[:], c.take(3))
	c.fieldSamples(&d, false)
	return d
}

func (c *cursor) fault() Fault {
	f := Fault{Type: c.long(), Status: c.long(), Packed: c.long(), Code: c.text()}
	f.NameKey = c.long()
	f.Name = c.text()
	f.DetailKey = c.long()
	f.Detail = c.text()
	c.take(5)
	c.skipTexts(2)
	c.long()
	for range c.word() {
		f.Fields = append(f.Fields, c.faultField())
	}
	c.long()
	for i := range 10 {
		switch i {
		case 3:
			c.take(4)
		case 4:
			c.take(8)
		}
		d := c.faultField()
		if d.populated() {
			d.Slot = &i
			f.Slots = append(f.Slots, d)
		}
	}
	return f
}
