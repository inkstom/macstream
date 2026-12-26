package tse

// ErrorReport records an attachment inventory. The body stays in the
// source file. A stored filename never becomes a local filesystem path.
type ErrorReport struct {
	Number             uint32        `json:"number"`
	Header             [2]string     `json:"header_texts"`
	Time               [8]uint16     `json:"time_words"`
	HeaderValue        uint32        `json:"header_value"`
	Texts              [4]string     `json:"texts"`
	Word               uint16        `json:"word"`
	Screenshots        []Attachment  `json:"screenshots"`
	Fixed              [3]Attachment `json:"fixed_attachments"`
	Log                Attachment    `json:"vim_log"`
	Others             []Attachment  `json:"additional_attachments"`
	FirstWords         [2]uint16     `json:"first_detail_words"`
	FirstTexts         [7]string     `json:"first_detail_texts"`
	SecondWords        [11]uint16    `json:"second_detail_words"`
	SecondTexts        [12]string    `json:"second_detail_texts"`
	ThirdTexts         [7]string     `json:"third_detail_texts"`
	DetailValue        uint32        `json:"detail_value"`
	DetailWord         uint16        `json:"detail_word"`
	CountryWord        uint16        `json:"country_word"`
	CountryCode        [4]byte       `json:"country_code"`
	CountryDescription [80]byte      `json:"country_description"`
}

type Attachment struct {
	Name string `json:"name"`
	Extent
}

func (r *ErrorReport) RecordedAt() string { return recordedAt(r.Time) }

func (c *cursor) attachment(end int) Attachment {
	a := Attachment{Name: c.text()}
	body := c.block()
	a.Extent = Extent{end - len(*c) - len(body), len(body)}
	check(int(c.long()) == len(body), "inconsistent attachment lengths")
	return a
}

func (c *cursor) reportTexts(texts []string) {
	for i := range texts {
		texts[i] = c.text()
	}
}
func (c *cursor) reportWords(words []uint16) {
	for i := range words {
		words[i] = c.word()
	}
}

func errorReports(c cursor, end int) []ErrorReport {
	c.header(0xffffffff, 0x2009)
	var reports []ErrorReport
	for range c.word() {
		r := ErrorReport{Number: c.long()}
		offsets := c.entries("VimLog CountryInfo", "")
		c.reportTexts(r.Header[:])
		c.reportWords(r.Time[:])
		r.HeaderValue = c.long()
		c.reportTexts(r.Texts[:])
		r.Word = c.word()
		check(c.long() == 0, "unsupported attachment mode")
		for range c.word() {
			r.Screenshots = append(r.Screenshots, c.attachment(end))
		}
		for i := range r.Fixed {
			r.Fixed[i] = c.attachment(end)
		}
		check(end-len(c) == offsets["VimLog"], "invalid VimLog offset")
		r.Log = c.attachment(end)
		for range c.word() {
			r.Others = append(r.Others, c.attachment(end))
		}
		c.reportWords(r.FirstWords[:])
		c.reportTexts(r.FirstTexts[:])
		c.reportWords(r.SecondWords[:])
		c.reportTexts(r.SecondTexts[:])
		c.reportTexts(r.ThirdTexts[:])
		r.DetailValue, r.DetailWord = c.long(), c.word()
		c.take(32)
		check(end-len(c) == offsets["CountryInfo"], "invalid CountryInfo offset")
		r.CountryWord = c.word()
		copy(r.CountryCode[:], c.take(4))
		copy(r.CountryDescription[:], c.take(80))
		c.take(116)
		reports = append(reports, r)
	}
	c.done()
	return reports
}
