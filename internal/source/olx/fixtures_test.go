package olx

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The repository is public: saved OLX pages must not carry a seller's name,
// account id or postal code. Pages are anonymized before they are saved;
// this test catches a page that skipped that step.
const (
	sellerPlaceholder  = "Vendedor Exemplo"
	accountPlaceholder = "00000000-0000-4000-8000-000000000000"
	zipPlaceholder     = "00000000"
)

// q matches a JSON quote raw, backslash-escaped or HTML-escaped.
const q = `(?:\\"|&quot;|")`

var personalData = []struct {
	what        string
	re          *regexp.Regexp
	placeholder string
}{
	{"nome de vendedor", regexp.MustCompile(q + `sellerName` + q + `\s*:\s*` + q + `([^"\\&]+)`), sellerPlaceholder},
	{"conta de vendedor", regexp.MustCompile(q + `(?:seller)?[pP]ublicAccountId` + q + `\s*:\s*` + q + `([^"\\&]+)`), accountPlaceholder},
	{"CEP", regexp.MustCompile(q + `(?:zipcode|cep)` + q + `\s*:\s*` + q + `([^"\\&]+)`), zipPlaceholder},
}

func TestSavedPagesCarryNoSellerData(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(pages, "olx_*.html"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no pages: %v", err)
	}
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range personalData {
			for _, m := range c.re.FindAllSubmatch(body, -1) {
				if string(m[1]) != c.placeholder {
					t.Errorf("%s: %s sem anonimizar (troque por %q)", filepath.Base(f), c.what, c.placeholder)
					break
				}
			}
		}
	}
}
