// Package money converts Brazilian price text to integer cents and back.
// Money is never a float: comparing a price with a target must be exact.
package money

import (
	"strconv"
	"strings"
)

// ParseBRL converts "R$ 3.500", "R$ 1.234,56" or "940" to cents. ok is
// false when the text has no number ("Sob consulta", empty): a missing
// price is recorded as missing, never as zero.
func ParseBRL(s string) (cents int64, ok bool) {
	var b strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || r == '.' || r == ',' {
			b.WriteRune(r)
		}
	}
	clean := b.String()
	if clean == "" {
		return 0, false
	}
	// Brazilian format: comma separates cents, dots separate thousands.
	reais, centsPart := clean, "00"
	if i := strings.LastIndexByte(clean, ','); i >= 0 {
		reais = clean[:i]
		centsPart = (clean[i+1:] + "00")[:2]
	}
	reais = strings.ReplaceAll(reais, ".", "")
	if reais == "" {
		reais = "0"
	}
	r, err := strconv.ParseInt(reais, 10, 64)
	if err != nil {
		return 0, false
	}
	c, err := strconv.ParseInt(centsPart, 10, 64)
	if err != nil {
		return 0, false
	}
	return r*100 + c, true
}

// FormatBRL renders cents as "R$ 3.500,00".
func FormatBRL(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	reais := strconv.FormatInt(cents/100, 10)
	var b strings.Builder
	for i, r := range reais {
		if i > 0 && (len(reais)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	sign := ""
	if neg {
		sign = "-"
	}
	return sign + "R$ " + b.String() + "," + pad2(cents%100)
}

func pad2(n int64) string {
	if n < 10 {
		return "0" + strconv.FormatInt(n, 10)
	}
	return strconv.FormatInt(n, 10)
}
