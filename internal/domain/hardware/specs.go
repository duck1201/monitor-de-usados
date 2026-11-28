package hardware

import (
	"strconv"

	"github.com/duck1201/monitor-de-usados/internal/source"
)

var (
	// "240Hz", "360 hz". Two to four digits avoid years and prices. It does
	// not collide with "6000MHz": there the "h" follows an "m".
	hzRe = compileI(`(\d{2,4})\s*hz\b`)
	// Memory speed: "6000MHz", "5600 mhz", "6400Mts". The OLX field stops at
	// "4266 Mhz ou maior", so the exact number only exists in the text.
	mhzRe = compileI(`(\d{3,5})\s*(?:mhz|mt/?s)\b`)
	// Capacity: "32GB", "16 Gb".
	gbRe = compileI(`(\d{1,4})\s*gb\b`)
	// Kit: "2x16GB", "2X 8gb", "1x32". The OLX size field cannot tell one
	// 32 GB stick from two of 16: some sellers fill the kit total, others
	// each stick (checked on real listings).
	kitRe = compileI(`(\d{1,2})\s*x\s*(\d{1,4})\s*(?:gb)?\b`)
	// Reversed kit, size first: "16X2 7200mhz" is two sticks of 16. Only 2
	// or 4 sticks of 8 GB or more: "16x9" and "16x10" are aspect ratios.
	// Found on 09/10/2026 ("Kingston renegade 16X2 7200mhz" read as 16) and
	// on 10/10/2026 ("(16GBx2)" passing as one 32 GB stick).
	reversedKitRe = compileI(`\b(\d{1,3})\s*(?:gb\s*)?x\s*([24])\b(?!\s*gb)`)
	xeonRe        = compile(`\b(e[357])\s*(\d{4}[lw]?)(?:\s*v\s*([1-9]\d?))?\b`)
)

// Sizes a memory stick really comes in; keeps "16x9" from being a kit.
var plausibleSticks = map[int]bool{2: true, 4: true, 8: true, 12: true, 16: true, 24: true, 32: true, 48: true, 64: true, 96: true, 128: true}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func largest(r re, text string) (int, bool) {
	best, ok := 0, false
	for _, g := range r.groups(text) {
		if n := atoi(g[0]); !ok || n > best {
			best, ok = n, true
		}
	}
	return best, ok
}

// TotalGB is the TOTAL capacity in GB, understanding multi-stick kits:
//
//	"32GB" → 32, "2x16GB" → 32, "DDR5 32Gb (2x16)" → 32, "2X24GB (48GB)" → 48,
//	"16gb (2x 8gb)" → 16, "1x32" → 32, "16X2 7200mhz" → 32
//
// It takes the LARGEST value among the "NN GB" numbers and the kit products,
// which is right both for who writes the total and for who writes each
// stick. When wrong it errs low: losing a good listing hurts less than
// alerting a wrong one as good.
func TotalGB(text string) (int, bool) {
	if text == "" {
		return 0, false
	}
	var values []int
	for _, g := range gbRe.groups(text) {
		values = append(values, atoi(g[0]))
	}
	for _, g := range kitRe.groups(text) {
		sticks, each := atoi(g[0]), atoi(g[1])
		if sticks >= 1 && sticks <= 8 && plausibleSticks[each] {
			values = append(values, sticks*each)
		}
	}
	for _, g := range reversedKitRe.groups(text) {
		size, sticks := atoi(g[0]), atoi(g[1])
		if size >= 8 && plausibleSticks[size] {
			values = append(values, size*sticks)
		}
	}
	if len(values) == 0 {
		return 0, false
	}
	best := values[0]
	for _, v := range values[1:] {
		best = max(best, v)
	}
	return best, true
}

// StickGB is the size of EACH stick when the title sells more than one:
//
//	"16GB (2x8GB)" → 8, "Kit 2 Memória 8GB [16GB Dual Channel]" → 8,
//	"Memória 16GB DDR5" → none, "KIT 2 Kingston Fury Beast 16GB" → none
//
// Without "NxM" it only counts as a kit when two capacities are cited and
// the larger is a multiple of the smaller. In doubt, none.
func StickGB(text string) (int, bool) {
	if text == "" {
		return 0, false
	}
	var sticks []int
	for _, g := range kitRe.groups(text) {
		n, each := atoi(g[0]), atoi(g[1])
		if n >= 2 && n <= 8 && plausibleSticks[each] {
			sticks = append(sticks, each)
		}
	}
	for _, g := range reversedKitRe.groups(text) {
		each := atoi(g[0])
		if each >= 8 && plausibleSticks[each] {
			sticks = append(sticks, each)
		}
	}
	if len(sticks) > 0 {
		low := sticks[0]
		for _, s := range sticks[1:] {
			low = min(low, s)
		}
		return low, true
	}
	seen := map[int]bool{}
	var cited []int
	for _, g := range gbRe.groups(text) {
		if n := atoi(g[0]); plausibleSticks[n] && !seen[n] {
			seen[n] = true
			cited = append(cited, n)
		}
	}
	if len(cited) == 2 {
		small, big := min(cited[0], cited[1]), max(cited[0], cited[1])
		if big%small == 0 {
			return small, true
		}
	}
	return 0, false
}

var floorRe = compile(`gb\s*(?:\+|ou mais|no minimo)`)

// RequestedGB is the capacity written in the product name and whether it
// is a floor ("32GB+", "32GB ou mais") or exact ("16GB").
func RequestedGB(name string) (gb int, floor, ok bool) {
	total, ok := TotalGB(name)
	if !ok {
		return 0, false, false
	}
	return total, floorRe.search(foldKeepSymbols(name)), true
}

var ramRequestRe = compile(`^(?:memorias?|ram|pente|modulo|ddr[2-5])\b`)

// IsRAMRequest tells whether the product name asks for memory.
func IsRAMRequest(name string) bool { return ramRequestRe.search(normalize(name)) }

var (
	sodimmRe    = compile(`\b(?:sodimm|so dimm|notebook|laptop|portatil)\b`)
	sodimmWord  = compile(`\b(?:sodimm|so dimm)\b`)
	dimmRe      = compile(`\b(?:dimm|udimm|u dimm|rdimm|r dimm|desktop)\b`)
	dimmForPCRe = compile(`\b(?:para pc|de pc|ram pc|memoria pc)\b`)
)

// RAMFormat is "sodimm" or "dimm" when the texts agree on one, "" otherwise:
// conflicting evidence is not certainty.
func RAMFormat(texts []string) string {
	formats := map[string]bool{}
	for _, t := range texts {
		name := normalize(t)
		if sodimmRe.search(name) {
			formats["sodimm"] = true
		}
		// SO-DIMM contains DIMM; do not count the same evidence twice.
		rest := sodimmWord.replaceAll(name, "")
		if dimmRe.search(rest) {
			formats["dimm"] = true
		}
		if dimmForPCRe.search(name) {
			formats["dimm"] = true
		}
	}
	if len(formats) != 1 {
		return ""
	}
	for f := range formats {
		return f
	}
	return ""
}

func listingRAMFormat(l source.Listing) string {
	texts := []string{l.Title}
	if l.Detail != nil {
		texts = append(texts, l.Detail.Description)
	}
	for k, v := range l.Attributes {
		switch k {
		case "compatibilidade", "formato", "tipo", "uso":
			texts = append(texts, v)
		}
	}
	return RAMFormat(texts)
}

// XeonRevision is the "v" revision when the listing names one Xeon model
// with one revision, "" otherwise.
func XeonRevision(l source.Listing) string {
	texts := []string{l.Title, l.Attributes["modelo"]}
	for k, v := range l.Attributes {
		if k == "modelo_do_processador" {
			texts = append(texts, v)
		}
	}
	bases := map[string]bool{}
	revisions := map[string]bool{}
	for _, t := range texts {
		for _, g := range xeonRe.groups(normalize(t)) {
			bases[g[0]+" "+g[1]] = true
			if g[2] != "" {
				revisions[g[2]] = true
			}
		}
	}
	if len(revisions) == 1 && len(bases) == 1 {
		for r := range revisions {
			return r
		}
	}
	return ""
}

// measurements are kept under three keys so the origin of a number is
// always visible: <m>_titulo, <m>_descricao and <m> (the effective value).
// The TITLE WINS; the description only fills a gap. A seller may cite
// ANOTHER product's number ("better than 144hz ones"), and letting that
// override the title would let a wrong listing pass. Measured on real
// listings: the description recovers ~40% of titles without the number.
func measurements(title, description string) map[string]any {
	out := map[string]any{}
	put := func(name string, t int, okT bool, d int, okD bool) {
		if okT {
			out[name+"_titulo"] = t
			out[name] = t
		}
		if okD {
			out[name+"_descricao"] = d
			if !okT {
				out[name] = d
			}
		}
	}
	ht, okHT := largest(hzRe, title)
	hd, okHD := largest(hzRe, description)
	put("hz", ht, okHT, hd, okHD)
	mt, okMT := largest(mhzRe, title)
	md, okMD := largest(mhzRe, description)
	put("mhz", mt, okMT, md, okMD)
	gt, okGT := TotalGB(title)
	gd, okGD := TotalGB(description)
	put("gb", gt, okGT, gd, okGD)
	return out
}
