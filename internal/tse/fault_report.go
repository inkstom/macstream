package tse

import (
	"encoding/binary"
	"slices"
)

// FaultReport owns one saved entry. A fault with the same code in a
// second entry or another ECU has a separate sample history.
type FaultReport struct {
	Kind           string          `json:"kind"`
	ECU            uint32          `json:"ecu"`
	DirectoryIndex int             `json:"directory_index"`
	Index          int             `json:"index"`
	Word           uint16          `json:"record_word"`
	Name           string          `json:"text"`
	Time           [8]uint16       `json:"time_words"`
	Text           string          `json:"second_text"`
	Header         []uint32        `json:"header_values,omitempty"`
	Faults         []Fault         `json:"faults,omitempty"`
	Enhanced       []EnhancedRow   `json:"enhanced_rows,omitempty"`
	First          *FaultLists     `json:"first_collection,omitempty"`
	Middle         uint16          `json:"middle_word"`
	Auxiliary      []AuxiliaryList `json:"auxiliary,omitempty"`
	Type4          [][]FaultField  `json:"type4_details,omitempty"`
	Permanent      []ReportCode    `json:"permanent_codes,omitempty"`
	Second         *FaultLists     `json:"second_collection,omitempty"`
	Groups         []FaultGroup    `json:"member_groups,omitempty"`
	Custom         []NamedRow      `json:"custom_list_rows,omitempty"`
	Trailer        uint32          `json:"trailer_word"`
	Words          []uint32        `json:"words,omitempty"`
	Settings       [][18]uint64    `json:"settings,omitempty"`
	Summaries      [][5]uint32     `json:"summary_rows,omitempty"`
	Summary        *[5]uint32      `json:"summary,omitempty"`
}

type EnhancedRow struct {
	Packed    uint32 `json:"packed_code"`
	Indices   []int  `json:"fault_indices"`
	Confirmed bool   `json:"confirmed"`
	Pending   bool   `json:"pending"`
	Failed    bool   `json:"test_failed"`
}

// The Enhanced grid groups by unsigned packed code. The original
// occurrences, including every raw status and snapshot, remain ordered.
func enhancedRows(faults []Fault) []EnhancedRow {
	var rows []EnhancedRow
	seen := make(map[uint32]int)
	for i, f := range faults {
		j, ok := seen[f.Packed]
		if !ok {
			j = len(rows)
			seen[f.Packed] = j
			rows = append(rows, EnhancedRow{Packed: f.Packed})
		}
		x := &rows[j]
		x.Indices = append(x.Indices, i)
		x.Confirmed = x.Confirmed || f.Type&2 != 0
		x.Pending = x.Pending || f.Type&4 != 0
		x.Failed = x.Failed || f.Type&1 != 0
	}
	slices.SortFunc(rows, func(a, b EnhancedRow) int {
		if a.Packed < b.Packed {
			return -1
		}
		if a.Packed > b.Packed {
			return 1
		}
		return 0
	})
	return rows
}

func (r FaultReport) RecordedAt() string { return recordedAt(r.Time) }

func (c *cursor) faultReport(kind string, eventType, ecu uint32, directory, index int) FaultReport {
	r := FaultReport{Kind: kind, ECU: ecu, DirectoryIndex: directory, Index: index, Word: c.word(), Name: c.text(), Time: c.timestamp(), Text: c.text()}
	if kind == "DTCMon" {
		check(eventType == 1 || eventType == 4, "unsupported legacy fault event type")
		r.First = c.faultLists()
		r.Middle = c.word()
		if eventType == 4 {
			r.Type4 = [][]FaultField{c.auxiliaryFields(4, 2), c.auxiliaryFields(2, 2, 2, 4, 2, 4, 2, 4)}
		} else {
			r.Auxiliary = c.auxiliaryLists()
		}
		r.Header = c.numbers(2, 4)
		r.Second = c.faultLists()
		c.take(80)
		return r
	}
	if kind == "PreFFD" {
		r.Header = c.numbers(4, 1, 2)
	} else {
		r.Header = c.numbers(2, 4)
	}
	for range c.word() {
		r.Faults = append(r.Faults, c.fault())
	}
	if kind == "PreFFD" {
		r.Custom = c.namedRows()
		r.Words = c.numbers(2, 2)
	} else {
		r.Enhanced = enhancedRows(r.Faults)
		r.Middle = c.word()
		r.Auxiliary = c.auxiliaryLists()
		r.Permanent = c.reportCodes(4)
		r.Second = c.faultLists()
		r.Groups = c.faultGroups()
		r.Custom = c.namedRows()
		r.Trailer = c.long()
	}
	for range c.word() {
		var row [18]uint64
		for j := range row {
			switch j {
			case 7, 9, 10, 15, 16:
				row[j] = binary.LittleEndian.Uint64(c.take(8))
			case 13, 14:
				row[j] = uint64(c.word())
			default:
				row[j] = uint64(c.long())
			}
		}
		r.Settings = append(r.Settings, row)
	}
	for range c.word() {
		r.Summaries = append(r.Summaries, c.summaryWords())
	}
	sum := c.summaryWords()
	r.Summary = &sum
	return r
}

func (c *cursor) summaryWords() [5]uint32 {
	return [5]uint32{c.long(), c.long(), c.long(), c.long(), c.long()}
}
