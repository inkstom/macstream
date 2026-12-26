package tse

type ReportCode struct {
	Code        string       `json:"code"`
	Name        string       `json:"name"`
	Memo        string       `json:"memo"`
	Descriptors []FaultField `json:"descriptors,omitempty"`
}

type Fault struct {
	Type   uint32       `json:"diagnostic_type_bits"`
	Status uint32       `json:"status_bits"`
	Packed uint32       `json:"packed_code"`
	Code   string       `json:"code"`
	Name   string       `json:"name"`
	Detail string       `json:"detail"`
	Fields []FaultField `json:"fields"`
	Slots  []FaultField `json:"fixed_slots,omitempty"`
}

type FaultField struct {
	Slot          *int          `json:"slot,omitempty"`
	ID            uint16        `json:"field_key"`
	DescriptorKey *uint32       `json:"descriptor_key,omitempty"`
	Label         string        `json:"field_text"`
	Unit          string        `json:"unit_text"`
	Samples       []FaultSample `json:"samples"`
}

type FaultSample struct {
	Raw  uint32 `json:"word_0"`
	Text string `json:"stored_text"`
}

func (c *cursor) reportCodes(width int) []ReportCode {
	var codes []ReportCode
	for range c.word() {
		c.word()
		x := ReportCode{Code: c.text()}
		c.long()
		x.Name = c.text()
		c.take(5)
		x.Memo = c.text()
		if width == 0 {
			for range c.word() {
				c.take(9)
				c.skipTexts(2)
				c.take(1)
			}
			c.skipTexts(4)
			c.take(16)
			c.skipTexts(1)
			c.take(1)
		} else {
			for _, size := range []int{8, 8, 4} {
				c.take(size)
				d := FaultField{ID: c.word()}
				var key uint32
				if width == 2 {
					key = uint32(c.word())
				} else {
					key = c.long()
				}
				d.DescriptorKey = &key
				// The three stored strings do not have confirmed label or unit roles.
				c.skipTexts(3)
				c.take(2)
				c.fieldSamples(&d, true)
				x.Descriptors = append(x.Descriptors, d)
			}
		}
		codes = append(codes, x)
	}
	return codes
}

func (c *cursor) fieldSamples(d *FaultField, permanent bool) {
	c.take(17) // conversion fields
	for range c.word() {
		c.long()
		c.skipTexts(1)
		c.take(9)
	}
	c.take(16) // data and graph bounds
	for range c.word() {
		x := FaultSample{Raw: c.long(), Text: c.text()}
		c.take(1)
		if !permanent {
			c.long()
		}
		d.Samples = append(d.Samples, x)
	}
}

func (c *cursor) faultField() FaultField {
	d := FaultField{ID: c.word()}
	c.long()
	d.Label = c.text()
	c.long()
	d.Unit = c.text()
	c.take(3)
	c.fieldSamples(&d, false)
	return d
}

func (c *cursor) fault() Fault {
	f := Fault{Type: c.long(), Status: c.long(), Packed: c.long(), Code: c.text()}
	c.long()
	f.Name = c.text()
	c.long()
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
		if d.ID != 0 || d.Label != "" || d.Unit != "" || len(d.Samples) > 0 {
			d.Slot = &i
			f.Slots = append(f.Slots, d)
		}
	}
	return f
}
