// Package vin decodes what the 17-character VIN standard itself defines: region, the
// manufacturer for a few Toyota WMIs, model year and the check digit. Model, engine and plant
// come from each manufacturer's own tables, which MacStream doesn't have a source for.
package vin

import "strings"

type Info struct {
	VIN          string
	Valid        bool   // 17 characters from the VIN alphabet
	WMI          string // world manufacturer identifier, positions 1–3
	Region       string // from position 1
	Country      string `json:",omitempty"`
	Manufacturer string `json:",omitempty"`
	ModelYear    int    `json:",omitempty"` // 0 when position 10 isn't a year code
	CheckDigitOK bool   // position 9 matches the 49 CFR 565.15 calculation
	Serial       string `json:",omitempty"` // positions 12–17
}

const alphabet = "0123456789ABCDEFGHJKLMNPRSTUVWXYZ" // I, O and Q are never used

// Position 10 year codes, 1980 onwards; the cycle repeats every 30 years.
const yearCodes = "ABCDEFGHJKLMNPRSTVWXY123456789"

var countries = map[byte]string{'1': "United States", '4': "United States", '5': "United States", '2': "Canada", '3': "Mexico", 'J': "Japan"}

var toyota = []string{"JT", "2T", "4T", "5T"}

func Decode(text string) Info {
	v := strings.ToUpper(strings.TrimSpace(text))
	info := Info{VIN: v}
	if len(v) != 17 {
		return info
	}
	for i := 0; i < len(v); i++ {
		if !strings.ContainsRune(alphabet, rune(v[i])) {
			return info
		}
	}
	info.Valid, info.WMI, info.Serial = true, v[:3], v[11:]
	info.Region = region(v[0])
	info.Country = countries[v[0]]
	for _, prefix := range toyota {
		if strings.HasPrefix(v, prefix) {
			info.Manufacturer = "Toyota"
		}
	}
	if i := strings.IndexByte(yearCodes, v[9]); i >= 0 {
		// For light vehicles a letter in position 7 marks the 2010–2039 cycle, a digit 1980–2009.
		info.ModelYear = 1980 + i
		if v[6] < '0' || v[6] > '9' {
			info.ModelYear += 30
		}
	}
	info.CheckDigitOK = v[8] == CheckDigit(v)
	return info
}

// CheckDigit computes position 9 for a 17-character VIN.
func CheckDigit(v string) byte {
	weights := []int{8, 7, 6, 5, 4, 3, 2, 10, 0, 9, 8, 7, 6, 5, 4, 3, 2}
	values := map[byte]int{
		'A': 1, 'B': 2, 'C': 3, 'D': 4, 'E': 5, 'F': 6, 'G': 7, 'H': 8, 'J': 1, 'K': 2, 'L': 3, 'M': 4, 'N': 5,
		'P': 7, 'R': 9, 'S': 2, 'T': 3, 'U': 4, 'V': 5, 'W': 6, 'X': 7, 'Y': 8, 'Z': 9,
	}
	sum := 0
	for i := 0; i < 17 && i < len(v); i++ {
		value, ok := values[v[i]]
		if !ok {
			value = int(v[i] - '0')
		}
		sum += value * weights[i]
	}
	if sum%11 == 10 {
		return 'X'
	}
	return byte('0' + sum%11)
}

func region(c byte) string {
	switch {
	case c >= '1' && c <= '5':
		return "North America"
	case c == '6' || c == '7':
		return "Oceania"
	case c == '8' || c == '9':
		return "South America"
	case c >= 'A' && c <= 'H':
		return "Africa"
	case c >= 'J' && c <= 'R':
		return "Asia"
	default:
		return "Europe"
	}
}
