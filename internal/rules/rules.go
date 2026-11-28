// Package rules decides whether a listing meets a product's filters and
// records the reason for every rejection: "22 rejected" is useless, "9 fell
// for missing Hz" tells which filter to fix. It knows no category; the
// domain (hardware, …) enters through Domain.
//
// Semantics ported from the legacy (monitor/nucleo/filtros.py):
//
//   - Missing data with a POSITIVE operator (=, >=, contem) rejects: a
//     listing cannot be OLED if the field does not exist. Exception: when the
//     title says the required word, it counts as the field. On 03/10/2026, 20
//     monitors with "OLED" in the title fell for an empty tipo_de_tela, among
//     them an Acer Predator OLED 240Hz at R$ 3.100, under the target.
//   - Missing data with a NEGATIVE operator (!=, nao_contem) passes: otherwise
//     condicao != 'Com defeito ou avarias' would reject every listing that
//     simply left the condition blank.
//   - Text comparison ignores case and accents.
package rules

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/duck1201/monitor-de-usados/internal/source"
	"github.com/duck1201/monitor-de-usados/internal/textnorm"
)

// Filter is a field / operator / value condition.
type Filter struct {
	Field string `yaml:"campo"`
	Op    string `yaml:"operador"`
	Value string `yaml:"valor"`
}

func (f Filter) String() string { return f.Field + " " + f.Op + " " + f.Value }

// Operators.
const (
	OpEq          = "="
	OpNe          = "!="
	OpGe          = ">="
	OpLe          = "<="
	OpGt          = ">"
	OpLt          = "<"
	OpContains    = "contem"
	OpNotContains = "nao_contem"
)

var operators = map[string]bool{OpEq: true, OpNe: true, OpGe: true, OpLe: true, OpGt: true, OpLt: true, OpContains: true, OpNotContains: true}

// ProductField is the pseudo-filter the domain's product check reports as.
const ProductField = "produto_principal"

// Rejection is one failed filter.
type Rejection struct {
	Filter  Filter
	Got     string
	Missing bool // the listing has no such data
	Reason  string
}

func (r Rejection) String() string {
	if r.Missing {
		return fmt.Sprintf("%s: ausente (exigido %s %s)", r.Filter.Field, r.Filter.Op, r.Filter.Value)
	}
	s := fmt.Sprintf("%s: obtido %q", r.Filter, r.Got)
	if r.Reason != "" {
		s += " (" + r.Reason + ")"
	}
	return s
}

// Result is the verdict with every reason.
type Result struct {
	Approved   bool
	Rejections []Rejection
}

// Mismatch is the domain saying the listing sells something else.
type Mismatch struct {
	Expected string
	Got      string
	Reason   string
}

// Domain plugs a category's knowledge into the generic core.
type Domain interface {
	// Fields returns the domain's fields for l: its own (always known as
	// names, value nil when absent) and derived measurements.
	Fields(l source.Listing) map[string]any
	// FieldNames lists the domain's own fields, which exist for every listing.
	FieldNames() []string
	// CheckProduct tells whether title sells what product asks for.
	CheckProduct(product, title string) *Mismatch
}

// ValidateFilter rejects unknown operators, so a typo fails loudly at load.
func ValidateFilter(f Filter) error {
	if !operators[f.Op] {
		ops := make([]string, 0, len(operators))
		for o := range operators {
			ops = append(ops, o)
		}
		sort.Strings(ops)
		return fmt.Errorf("operador %q em %q não existe; use um destes: %s", f.Op, f.String(), strings.Join(ops, " "))
	}
	if strings.TrimSpace(f.Field) == "" {
		return fmt.Errorf("filtro sem campo: %q", f.String())
	}
	return nil
}

// Evaluator applies filters, with an optional domain.
type Evaluator struct {
	Domain Domain
}

// Evaluate applies every filter (not stopping at the first rejection) plus
// the domain's product check when product is not empty.
func (e Evaluator) Evaluate(product string, l source.Listing, filters []Filter) (Result, error) {
	var rej []Rejection
	if product != "" && e.Domain != nil {
		if m := e.Domain.CheckProduct(product, l.Title); m != nil {
			rej = append(rej, Rejection{Filter: Filter{ProductField, OpEq, m.Expected}, Got: m.Got, Reason: m.Reason})
		}
	}
	var domainFields map[string]any
	if e.Domain != nil {
		domainFields = e.Domain.Fields(l)
	}
	for _, f := range filters {
		if err := ValidateFilter(f); err != nil {
			return Result{}, err
		}
		got := fieldValue(l, domainFields, f.Field)
		if isMissing(got) {
			if f.Op != OpNe && f.Op != OpNotContains && !titleSays(l.Title, f) {
				rej = append(rej, Rejection{Filter: f, Missing: true})
			}
			continue
		}
		if !satisfies(got, f) {
			rej = append(rej, Rejection{Filter: f, Got: display(got)})
		}
	}
	return Result{Approved: len(rej) == 0, Rejections: rej}, nil
}

// coreFields are the listing's own fields. A closed list on purpose: a
// filter on a name nobody has must be caught by CheckFields, not reject
// everything in silence.
var coreFields = map[string]func(source.Listing) any{
	"titulo":    func(l source.Listing) any { return l.Title },
	"descricao": func(l source.Listing) any { return description(l) },
	// Title and description together: what the seller writes freely, as
	// opposed to the form filled in by guess. Measured on a real collection:
	// of 10 approved listings, 5 had "OLED" in the form but were Mini LED or
	// TN by the title; requiring `texto contem oled` drops the five false.
	"texto": func(l source.Listing) any {
		if d := description(l); d != "" {
			return l.Title + " " + d
		}
		return l.Title
	},
	"preco_centavos": func(l source.Listing) any {
		if !l.HasPrice {
			return nil
		}
		return l.PriceCents
	},
	"marca":                   func(l source.Listing) any { return l.Brand },
	"modelo":                  func(l source.Listing) any { return l.Attributes["modelo"] },
	"categoria":               func(l source.Listing) any { return l.Category },
	"municipio":               func(l source.Listing) any { return l.Municipality },
	"uf":                      func(l source.Listing) any { return l.State },
	"anunciante_profissional": func(l source.Listing) any { return flag(l.Professional) },
	"tem_entrega":             func(l source.Listing) any { return flag(l.Delivery) },
}

func description(l source.Listing) string {
	if l.Detail == nil {
		return ""
	}
	return l.Detail.Description
}

func flag(f source.Flag) any {
	switch f {
	case source.Yes:
		return true
	case source.No:
		return false
	default:
		return nil
	}
}

// fieldValue looks the field up in this order: core fields, domain fields,
// source attributes. nil means the listing does not have the data.
func fieldValue(l source.Listing, domainFields map[string]any, field string) any {
	if get, ok := coreFields[field]; ok {
		return get(l)
	}
	if v, ok := domainFields[field]; ok {
		return v
	}
	if v, ok := l.Attributes[field]; ok {
		return v
	}
	return nil
}

func isMissing(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	}
	return false
}

func display(v any) string {
	if b, ok := v.(bool); ok {
		if b {
			return "sim"
		}
		return "não"
	}
	return fmt.Sprint(v)
}

var firstNumber = regexp.MustCompile(`-?\d+(?:[.,]\d+)?`)

// number extracts a comparable number; text with a unit works because
// that is how OLX writes attributes ("27 polegadas" → 27, "144 Hz ou maior"
// → 144).
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case bool:
		return 0, false
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case float64:
		return x, true
	}
	m := firstNumber.FindString(fmt.Sprint(v))
	if m == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(strings.Replace(m, ",", ".", 1), 64)
	return n, err == nil
}

func parseBool(s string) (value, ok bool) {
	switch textnorm.Fold(s) {
	case "sim", "true", "1", "verdadeiro":
		return true, true
	case "nao", "false", "0", "falso":
		return false, true
	}
	return false, false
}

func satisfies(got any, f Filter) bool {
	switch f.Op {
	case OpGe, OpLe, OpGt, OpLt:
		l, okL := number(got)
		r, okR := number(f.Value)
		if !okL || !okR {
			return false
		}
		switch f.Op {
		case OpGe:
			return l >= r
		case OpLe:
			return l <= r
		case OpGt:
			return l > r
		default:
			return l < r
		}
	case OpEq, OpNe:
		var equal bool
		if b, isBool := got.(bool); isBool {
			want, ok := parseBool(f.Value)
			equal = ok && b == want
		} else {
			equal = textnorm.Fold(fmt.Sprint(got)) == textnorm.Fold(f.Value)
		}
		return equal == (f.Op == OpEq)
	case OpContains, OpNotContains:
		inside := strings.Contains(textnorm.Fold(fmt.Sprint(got)), textnorm.Fold(f.Value))
		return inside == (f.Op == OpContains)
	}
	return false
}

var startsWithNumber = regexp.MustCompile(`^\s*[\d.,]`)

// titleSays: the field is missing, but did the seller write the required
// value in the title? Quantities do not count ("16 GB" or "240" may be the
// price or another part; measurements are the domain's job). A name with a
// digit inside is a name: until 09/10/2026 any digit disqualified, and
// `tipo = DDR5` rejected "MEMORIA RAM DESKTOP DDR5 16GB 5600MHZ PICHAU".
func titleSays(title string, f Filter) bool {
	if (f.Op != OpEq && f.Op != OpContains) || startsWithNumber.MatchString(f.Value) {
		return false
	}
	word := textnorm.Fold(f.Value)
	if word == "" {
		return false
	}
	return containsWord(textnorm.Fold(title), word)
}

// containsWord is a Unicode-aware \bword\b.
func containsWord(text, word string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], word)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(word)
		if boundary(text, start, word, true) && boundary(text, end, word, false) {
			return true
		}
		i = start + 1
	}
}

func boundary(text string, at int, word string, before bool) bool {
	var outside, inside rune
	if before {
		outside = lastRune(text[:at])
		inside = firstRune(word)
	} else {
		outside = firstRune(text[at:])
		inside = lastRune(word)
	}
	return isWord(outside) != isWord(inside)
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

func lastRune(s string) rune {
	r := rune(0)
	for _, c := range s {
		r = c
	}
	return r
}

// isWord matches Python's Unicode \w, which the legacy relied on.
func isWord(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
}

// CheckFields returns the filter fields that NO listing of the sample has.
// It is the defense against `tipo_de_tella`: such a filter would reject 100%
// of listings and nothing would say why. Fields vary by category, so a
// single filter cannot be validated alone, but one that appears nowhere is
// almost always a typo. Without a sample there is nothing to say.
func (e Evaluator) CheckFields(filters []Filter, sample []source.Listing) []string {
	if len(sample) == 0 {
		return nil
	}
	known := map[string]bool{}
	for k := range coreFields {
		known[k] = true
	}
	if e.Domain != nil {
		for _, k := range e.Domain.FieldNames() {
			known[k] = true
		}
	}
	for _, l := range sample {
		for k := range l.Attributes {
			known[k] = true
		}
		if e.Domain != nil {
			for k := range e.Domain.Fields(l) {
				known[k] = true
			}
		}
	}
	var unknown []string
	for _, f := range filters {
		if !known[f.Field] {
			unknown = append(unknown, f.Field)
		}
	}
	return unknown
}
