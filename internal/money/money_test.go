package money

import "testing"

func TestParseBRL(t *testing.T) {
	cases := []struct {
		in    string
		cents int64
		ok    bool
	}{
		{"R$ 3.500", 350000, true},
		{"R$ 1.234,56", 123456, true},
		{"940", 94000, true},
		{"R$ 1.200", 120000, true}, // OLX uses a non-breaking space
		{"R$ 0,5", 50, true},
		{"R$ 1.234.567", 123456700, true},
		{"Sob consulta", 0, false},
		{"", 0, false},
	}
	for _, c := range cases {
		got, ok := ParseBRL(c.in)
		if got != c.cents || ok != c.ok {
			t.Errorf("ParseBRL(%q) = %d, %v; want %d, %v", c.in, got, ok, c.cents, c.ok)
		}
	}
}

func TestFormatBRL(t *testing.T) {
	cases := map[int64]string{
		350000:    "R$ 3.500,00",
		123456:    "R$ 1.234,56",
		5:         "R$ 0,05",
		99:        "R$ 0,99",
		123456789: "R$ 1.234.567,89",
		-1000:     "-R$ 10,00",
	}
	for in, want := range cases {
		if got := FormatBRL(in); got != want {
			t.Errorf("FormatBRL(%d) = %q, want %q", in, got, want)
		}
	}
}
