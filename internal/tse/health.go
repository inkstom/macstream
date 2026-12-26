package tse

import "strings"

// HealthReport preserves each visit and its two independently ordered lists.
// Neither list has a verified mapping to the Enhanced or Generic tab.
type HealthReport struct {
	Name         string         `json:"name"`
	Time         [8]uint16      `json:"time_words"`
	Mode         uint32         `json:"body_mode"`
	Lists        [2][]ResultRow `json:"lists"`
	Results      []ECUResult    `json:"extended_results"`
	HasPermanent *bool          `json:"has_permanent_dtc_flag,omitempty"`
	HasTabs      *bool          `json:"has_enhanced_generic_tab_flag,omitempty"`
}

type ResultRow struct {
	Text         string    `json:"text"`
	Detail       string    `json:"detail_text"`
	Bytes        [3]byte   `json:"bytes"`
	Numbers      [6]uint32 `json:"numbers"`
	DetailNumber uint32    `json:"detail_number"`
}

type ECUResult struct {
	Category        uint32       `json:"category_key"`
	DirectoryIndex  *int         `json:"directory_index"`
	Text            string       `json:"text"`
	Detail          string       `json:"detail"`
	First           []ReportCode `json:"first_codes"`
	Second          []ReportCode `json:"second_codes"`
	Faults          []Fault      `json:"faults"`
	Permanent       []ReportCode `json:"permanent_codes"`
	CalibrationWord uint16       `json:"stored_calibration_word"`
	ResponseWord    uint16       `json:"calibration_response_word"`
	Updates         []Update     `json:"calibration_update_rows"`
}

type Update struct {
	Data         string  `json:"data"`
	Name         string  `json:"name"`
	Result       *string `json:"result_text"`
	Availability string  `json:"availability"`
}

func (c *cursor) timestamp() (words [8]uint16) {
	check(c.word() == 16, "invalid timestamp length")
	for i := range words {
		words[i] = c.word()
	}
	return words
}

func (c *cursor) skipTexts(n int) {
	for range n {
		c.take(int(c.word()))
	}
}

// A permanent-code descriptor uses a 16-bit key on the reader path and
// a 32-bit key on the writer path. Retry only if the whole section fails.
func healthChecks(data cursor, owners []uint32) []HealthReport {
	data.header(0xffffff03, 0x1027)
	n := data.word()
	indices := map[uint32]int{}
	for i, key := range owners {
		if _, ok := indices[key]; !ok {
			indices[key] = i
		}
	}
	if reports, ok := readReports(data, n, indices, 2); ok {
		return reports
	}
	reports, _ := readReports(data, n, indices, 4)
	return reports
}

func readReports(c cursor, count uint16, indices map[uint32]int, width int) (reports []HealthReport, ok bool) {
	if width == 2 {
		defer func() {
			if v := recover(); v != nil {
				if _, invalid := v.(formatError); !invalid {
					panic(v)
				}
				reports = nil
				ok = false
			}
		}()
	}
	reports = []HealthReport{}
	for range count {
		c.word()
		r := HealthReport{Name: c.text(), Time: c.timestamp()}
		c.skipTexts(1)
		c.long()
		c.timestamp()
		r.Mode = c.long()
		c.take(5)
		check(r.Mode <= 1, "unsupported Health Check mode")
		if r.Mode == 1 {
			c.take(24)
			r.HasPermanent, r.HasTabs = new(bool), new(bool)
			for i := range r.Lists {
				for range c.word() {
					var x ResultRow
					copy(x.Bytes[:2], c.take(2))
					x.Text = c.text()
					x.Bytes[2] = c.take(1)[0]
					x.Numbers = [6]uint32{c.long(), c.long(), c.long(), uint32(c.word()), uint32(c.take(1)[0]), uint32(c.word())}
					x.DetailNumber = c.long()
					x.Detail = c.text()
					r.Lists[i] = append(r.Lists[i], x)
				}
			}
		}
		c.skipTexts(3)
		c.long()
		c.skipTexts(1)
		c.skipTexts(2 * int(c.word()))
		c.skipTexts(4 * int(c.word()))
		for range c.word() {
			row := c.healthResult(&r, width)
			if i, found := indices[row.Category]; found {
				row.DirectoryIndex = &i
			}
			r.Results = append(r.Results, row)
		}
		c.take(6 + 7*4 + 80)
		reports = append(reports, r)
	}
	c.done()
	return reports, true
}

func (c *cursor) healthResult(r *HealthReport, width int) ECUResult {
	c.take(8)
	x := ECUResult{Text: c.text(), Category: c.long()}
	c.long()
	x.Detail = c.text()
	c.take(3)
	if r.Mode == 0 {
		c.take(32)
	} else {
		c.take(16)
		x.First = c.reportCodes(0)
		for range c.word() {
			x.Faults = append(x.Faults, c.fault())
		}
		x.Permanent = c.reportCodes(width)
		for range c.word() {
			c.skipTexts(1)
			for range c.word() {
				c.skipTexts(1)
				c.long()
				c.skipTexts(1)
				c.take(12)
				c.take(3 * int(c.word()))
			}
		}
		for range c.word() {
			c.skipTexts(2)
			c.take(13)
		}
		tabs, permanent := c.long(), c.long()
		if tabs == 1 {
			*r.HasTabs = true
		}
		if permanent == 1 {
			*r.HasPermanent = true
		}
		c.take(22)
		x.Second = c.reportCodes(0)
		c.take(2 * int(c.word()))
		c.take(2 * int(c.word()))
	}
	for range c.word() {
		c.take(int(c.word()))
		c.long()
		c.skipTexts(1)
		c.take(14)
	}
	x.CalibrationWord = c.word()
	for range c.word() {
		x.Updates = append(x.Updates, Update{Data: c.text(), Name: c.text(), Availability: "NA"})
	}
	c.skipTexts(2 * int(c.word()))
	for i := range int(c.word()) {
		token := c.text()
		c.skipTexts(1)
		if i >= len(x.Updates) {
			continue
		}
		u := &x.Updates[i]
		u.Result = &token
		value, _, _ := strings.Cut(token, "\x00")
		switch value {
		case "true":
			u.Availability = "YES"
		case "false":
			u.Availability = "NO"
		case "error":
			u.Availability = "ERROR"
		}
	}
	x.ResponseWord = x.CalibrationWord
	if x.ResponseWord == 99 {
		x.ResponseWord = 0
		if x.Category == 233 {
			x.ResponseWord = 1
			if len(x.Updates) > 0 && !strings.HasPrefix(x.Updates[0].Name, "DCM") {
				x.ResponseWord = 2
			}
		}
	}
	c.skipTexts(2)
	c.word()
	c.timestamp()
	c.take(12)
	return x
}
