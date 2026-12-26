package tse

// CANReport stores a vehicle-level scan. The first three lists have
// distinct wire formats and no confirmed assignment to a specific bus.
type CANReport struct {
	Word       uint16                `json:"record_word"`
	Name       string                `json:"record_text"`
	Time       [8]uint16             `json:"time_words"`
	Text       string                `json:"second_text"`
	ReportWord uint16                `json:"report_word"`
	First      []CANGroup            `json:"first_groups"`
	Second     []CANDetailGroup      `json:"second_groups"`
	Third      []CANRow              `json:"third_rows"`
	Systems    []CommunicationSystem `json:"fourth_groups"`
	Pair       [2]StampSection       `json:"detail_pair"`
	Pairs      []CANPair             `json:"additional_pairs"`
	Texts      []string              `json:"texts"`
	Final      [2]uint32             `json:"final_values"`
}

type CANGroup struct {
	Number  uint32      `json:"number"`
	Name    string      `json:"text"`
	Members []CANMember `json:"members"`
}

type CANMember struct {
	Number uint32 `json:"number"`
	Name   string `json:"text"`
	Value  uint32 `json:"value"`
	Flag   byte   `json:"byte"`
	Word   uint16 `json:"word"`
}

type CANDetailGroup struct {
	Numbers [2]uint32   `json:"numbers"`
	Name    string      `json:"text"`
	Values  [3]uint32   `json:"values"`
	Text    string      `json:"second_text"`
	Members []CANDetail `json:"members"`
}

type CANDetail struct {
	Numbers [2]uint32   `json:"numbers"`
	Name    string      `json:"text"`
	Values  [3]uint32   `json:"values"`
	Text    string      `json:"second_text"`
	Extra   [7]uint32   `json:"extra"`
	Detail  StampDetail `json:"detail"`
	Word    uint16      `json:"word"`
}

type CANRow struct {
	Numbers [2]uint32 `json:"numbers"`
	Name    string    `json:"text"`
	Values  [2]uint32 `json:"values"`
}

type CommunicationSystem struct {
	Number uint32               `json:"number"`
	Name   string               `json:"text"`
	Faults []CommunicationFault `json:"members"`
}

type CommunicationFault struct {
	Code        string `json:"dtc"`
	Description string `json:"description"`
	Flag        uint32 `json:"suffix_flag"`
	Suffix      string `json:"suffix"`
	Display     string `json:"display_description"`
}

type CANPair struct {
	Number uint32          `json:"number"`
	Pair   [2]StampSection `json:"pair"`
}

func (r CANReport) RecordedAt() string { return recordedAt(r.Time) }

func (c *cursor) canDetails() CANDetailGroup {
	g := CANDetailGroup{Numbers: [2]uint32{c.long(), c.long()}, Name: c.text(), Values: [3]uint32{uint32(c.take(1)[0]), c.long(), c.long()}, Text: c.text()}
	for range c.word() {
		x := CANDetail{Numbers: [2]uint32{c.long(), c.long()}, Name: c.text(), Values: [3]uint32{c.long(), c.long(), c.long()}, Text: c.text()}
		x.Extra = [7]uint32{c.long(), uint32(c.take(1)[0]), c.long(), uint32(c.take(1)[0]), c.long(), uint32(c.word()), c.long()}
		x.Detail = c.stampDetail()
		x.Word = c.word()
		g.Members = append(g.Members, x)
	}
	return g
}

func (c *cursor) communicationSystem() CommunicationSystem {
	s := CommunicationSystem{Number: c.long(), Name: c.text()}
	for range c.word() {
		f := CommunicationFault{Code: c.text(), Description: c.text(), Flag: c.long(), Suffix: c.text()}
		// Playback uses the stored grid, including repeated rows. The live
		// ECU code-selection rules are not applied a second time.
		f.Display = f.Description
		if f.Flag == 1 {
			f.Display += " " + f.Suffix
		}
		s.Faults = append(s.Faults, f)
	}
	return s
}

func canReports(c cursor) []CANReport {
	c.header(0xffffff16, 0x1005)
	var reports []CANReport
	for range c.word() {
		r := CANReport{Word: c.word(), Name: c.text(), Time: c.timestamp(), Text: c.text(), ReportWord: c.word()}
		for range c.word() {
			g := CANGroup{Number: c.long(), Name: c.text()}
			for range c.word() {
				g.Members = append(g.Members, CANMember{c.long(), c.text(), c.long(), c.take(1)[0], c.word()})
			}
			r.First = append(r.First, g)
		}
		for range c.word() {
			r.Second = append(r.Second, c.canDetails())
		}
		for range c.word() {
			r.Third = append(r.Third, CANRow{[2]uint32{c.long(), c.long()}, c.text(), [2]uint32{c.long(), uint32(c.word())}})
		}
		for range c.word() {
			r.Systems = append(r.Systems, c.communicationSystem())
		}
		r.Pair = c.stampPair()
		for range c.word() {
			r.Pairs = append(r.Pairs, CANPair{c.long(), c.stampPair()})
		}
		for range c.word() {
			r.Texts = append(r.Texts, c.text())
		}
		r.Final = [2]uint32{c.long(), c.long()}
		reports = append(reports, r)
	}
	c.done()
	return reports
}
