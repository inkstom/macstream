package vin

import "testing"

func TestDecode(t *testing.T) {
	// The check digit example from 49 CFR 565 guidance: position 9 is X.
	if got := CheckDigit("1M8GDM9AXKP042788"); got != 'X' {
		t.Fatalf("check digit = %c", got)
	}
	if info := Decode("1M8GDM9AXKP042788"); !info.Valid || !info.CheckDigitOK || info.Region != "North America" {
		t.Fatalf("decode = %+v", info)
	}

	info := Decode(" 5tfdy5f11px000001 ")
	if !info.Valid || info.Manufacturer != "Toyota" || info.Country != "United States" || info.ModelYear != 2023 ||
		info.WMI != "5TF" || info.Serial != "000001" {
		t.Fatalf("decode = %+v", info)
	}
	if info.CheckDigitOK != (CheckDigit(info.VIN) == '1') {
		t.Fatal("check digit flag disagrees with the calculation")
	}
	if Decode("5TFDY5911PX000001").ModelYear != 1993 {
		t.Fatal("a digit in position 7 should select the 1980–2009 cycle")
	}

	for _, bad := range []string{"", "5TFDY5F11PX00000", "5TFDY5F11PX0000O1", "JTDDEM00000000001X"} {
		if Decode(bad).Valid {
			t.Fatalf("%q decoded as valid", bad)
		}
	}
	if Decode("JTDDEM00000000001").ModelYear != 0 {
		t.Fatal("position 10 '0' is not a year code")
	}
}
