package hardware

import (
	"strings"
	"time"
	"unicode"

	"github.com/dlclark/regexp2"
	"golang.org/x/text/unicode/norm"
)

// The rules are ported verbatim from the Python legacy, which relies on
// lookahead and on Unicode \b and \w ("mãe" has no word boundary before the
// "e"). Go's RE2 has neither, so this package uses regexp2, whose
// backtracking semantics match Python's re for these patterns.

// The longest text matched is a listing description (a few KB); a second
// is orders of magnitude above any real match and only guards a pathological
// backtrack from stalling the radar.
const matchTimeout = time.Second

type re struct{ *regexp2.Regexp }

func compile(pattern string) re {
	r := regexp2.MustCompile(pattern, regexp2.None)
	r.MatchTimeout = matchTimeout
	return re{r}
}

func compileI(pattern string) re {
	r := regexp2.MustCompile(pattern, regexp2.IgnoreCase)
	r.MatchTimeout = matchTimeout
	return re{r}
}

// search is Python's re.search(...) is not None. A timeout counts as no
// match: the rule abstains instead of guessing.
func (r re) search(s string) bool {
	ok, err := r.MatchString(s)
	return err == nil && ok
}

// find returns the first match, or nil.
func (r re) find(s string) *regexp2.Match {
	m, err := r.FindStringMatch(s)
	if err != nil {
		return nil
	}
	return m
}

// findAll returns every non-overlapping match, like re.finditer.
func (r re) findAll(s string) []*regexp2.Match {
	var out []*regexp2.Match
	m := r.find(s)
	for m != nil {
		out = append(out, m)
		next, err := r.FindNextMatch(m)
		if err != nil {
			break
		}
		m = next
	}
	return out
}

// groups returns the captured groups 1..n of every match, like re.findall
// with groups.
func (r re) groups(s string) [][]string {
	var out [][]string
	for _, m := range r.findAll(s) {
		gs := m.Groups()
		row := make([]string, 0, len(gs)-1)
		for _, g := range gs[1:] {
			row = append(row, g.String())
		}
		out = append(out, row)
	}
	return out
}

// replaceFirst is re.sub(pattern, "", s, count=1).
func (r re) replaceFirst(s, repl string) string {
	out, err := r.Replace(s, repl, 0, 1)
	if err != nil {
		return s
	}
	return out
}

// replaceAll is re.sub(pattern, repl, s).
func (r re) replaceAll(s, repl string) string {
	out, err := r.Replace(s, repl, -1, -1)
	if err != nil {
		return s
	}
	return out
}

// split is re.split(pattern, s) without capture groups.
func (r re) split(s string) []string {
	runes := []rune(s)
	var out []string
	last := 0
	for _, m := range r.findAll(s) {
		out = append(out, string(runes[last:m.Index]))
		last = m.Index + m.Length
	}
	return append(out, string(runes[last:]))
}

// stripAccents is the legacy sem_acento: NFKD without combining marks.
func stripAccents(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// normalize is the legacy normalizar/_texto: accent-free lowercase tokens
// of [a-z0-9] joined by one space. Symbols such as "+" and "×" vanish.
func normalize(s string) string {
	low := strings.ToLower(stripAccents(s))
	var tokens []string
	start := -1
	for i, r := range low {
		alnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		switch {
		case alnum && start < 0:
			start = i
		case !alnum && start >= 0:
			tokens = append(tokens, low[start:i])
			start = -1
		}
	}
	if start >= 0 {
		tokens = append(tokens, low[start:])
	}
	return strings.Join(tokens, " ")
}

// foldKeepSymbols is the legacy _texto_com_mais: accent-free, case-folded,
// symbols kept ("32GB+" stays "32gb+").
func foldKeepSymbols(s string) string { return strings.ToLower(stripAccents(s)) }
