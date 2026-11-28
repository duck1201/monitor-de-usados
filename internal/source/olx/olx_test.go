package olx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/duck1201/monitor-de-usados/internal/crawler"
	"github.com/duck1201/monitor-de-usados/internal/source"
)

const pages = "../../../testdata/pages"

// Real search pages: August 2026 (legacy fixture, monitors) and November
// 2026 (captured with this crawler, DDR5 memory). Both must keep parsing.
var searchPages = []string{"olx_busca_2026-08.html", "olx_busca_2026-11.html"}

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(pages, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parseSearch(t *testing.T, name string) []source.Listing {
	t.Helper()
	p, err := ParseSearch(read(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(p.Warnings) != 0 {
		t.Fatalf("%s: unexpected warnings %v", name, p.Warnings)
	}
	return p.Listings
}

func TestSearchURL(t *testing.T) {
	cases := []struct {
		term, region string
		page         int
		want         string
	}{
		{"monitor oled", "", 1, "https://www.olx.com.br/brasil?q=monitor+oled&sf=1"},
		{"bicicleta", "estado-sp/vale-do-paraiba-e-litoral-norte", 1,
			"https://www.olx.com.br/estado-sp/vale-do-paraiba-e-litoral-norte?q=bicicleta&sf=1"},
		{"monitor", "/estado-sp/", 3, "https://www.olx.com.br/estado-sp?q=monitor&sf=1&o=3"},
		{"memória 2x16", "", 2, "https://www.olx.com.br/brasil?q=mem%C3%B3ria+2x16&sf=1&o=2"},
	}
	for _, c := range cases {
		got, err := SearchURL(c.term, c.region, c.page)
		if err != nil || got != c.want {
			t.Errorf("SearchURL(%q, %q, %d) = %q, %v; want %q", c.term, c.region, c.page, got, err, c.want)
		}
	}
	if _, err := SearchURL("x", "", 0); err == nil {
		t.Error("page 0 accepted")
	}
}

func TestParseSearchReadsWholePage(t *testing.T) {
	for _, name := range searchPages {
		t.Run(name, func(t *testing.T) {
			ls := parseSearch(t, name)
			if len(ls) != 50 {
				t.Fatalf("got %d listings, want 50", len(ls))
			}
			seen := map[string]bool{}
			for _, l := range ls {
				if l.Source != Name || l.Title == "" || !strings.HasPrefix(l.URL, "https://") {
					t.Fatalf("bad identity: %+v", l)
				}
				if !regexp.MustCompile(`^\d+$`).MatchString(l.ExternalID) {
					t.Fatalf("external id %q is not numeric", l.ExternalID)
				}
				if seen[l.ExternalID] {
					t.Fatalf("duplicate id %s", l.ExternalID)
				}
				seen[l.ExternalID] = true
				// Cents, not reais: nothing in these searches costs under R$ 100.
				if !l.HasPrice || l.PriceCents < 10000 {
					t.Fatalf("%s: price %d (has=%v)", l.ExternalID, l.PriceCents, l.HasPrice)
				}
				if l.PostedAt.IsZero() || l.PostedAt.Location().String() != "UTC" {
					t.Fatalf("%s: posted at %v", l.ExternalID, l.PostedAt)
				}
			}
		})
	}
}

func TestParseSearchAttributesUseVisibleLabels(t *testing.T) {
	ls := parseSearch(t, "olx_busca_2026-08.html")
	withScreen, oled := 0, false
	for _, l := range ls {
		for k := range l.Attributes {
			if strings.Contains(k, "info_monitors") {
				t.Fatalf("internal name leaked as key: %s", k)
			}
		}
		if v, ok := l.Attributes["tipo_de_tela"]; ok {
			withScreen++
			oled = oled || v == "OLED"
		}
	}
	if withScreen < 40 || !oled {
		t.Fatalf("tipo_de_tela on %d listings, OLED seen=%v", withScreen, oled)
	}
}

func TestParseSearchKeepsAccents(t *testing.T) {
	// Broken encoding shows as "Ã" followed by another symbol; a bare "Ã"
	// is valid Portuguese ("NÃO TROCO").
	for _, name := range searchPages {
		var titles strings.Builder
		cond := false
		for _, l := range parseSearch(t, name) {
			titles.WriteString(l.Title + " ")
			cond = cond || strings.HasPrefix(l.Attributes["condicao"], "Usado")
		}
		text := titles.String()
		for _, bad := range []string{"Ã£", "Ã§", "Ã©", "Ãª", "Ã\u00ad", "Ã³", "Ãº", "Ã¡"} {
			if strings.Contains(text, bad) {
				t.Fatalf("%s: broken encoding %q", name, bad)
			}
		}
		if !strings.ContainsAny(text, "ãçéíóú") {
			t.Fatalf("%s: no accented letters left", name)
		}
		if !cond {
			t.Fatalf("%s: condicao never starts with Usado", name)
		}
	}
}

func TestParseSearchStructuredFields(t *testing.T) {
	for _, name := range searchPages {
		ls := parseSearch(t, name)
		var loc, brand, imgs, delivery int
		for _, l := range ls {
			if l.Municipality != "" {
				loc++
			}
			if l.State != "" && len(l.State) != 2 {
				t.Fatalf("%s: uf %q", name, l.State)
			}
			if l.Brand != "" {
				brand++
			}
			if len(l.Images) > 0 {
				imgs++
				for _, u := range l.Images {
					if !strings.HasPrefix(u, "https://") {
						t.Fatalf("%s: image %q", name, u)
					}
				}
			}
			if l.Delivery != source.Unknown {
				delivery++
			}
		}
		if loc < 40 || brand < 40 || imgs < 40 || delivery < 40 {
			t.Fatalf("%s: loc=%d brand=%d imgs=%d delivery=%d", name, loc, brand, imgs, delivery)
		}
	}
}

func TestParseSearchUnknownPageIsFormatChanged(t *testing.T) {
	_, err := ParseSearch([]byte("<html><body>página qualquer</body></html>"))
	if !errors.Is(err, source.ErrFormatChanged) {
		t.Fatalf("err = %v, want ErrFormatChanged", err)
	}
	// Blocks present but no "ads": the data moved.
	_, err = ParseSearch([]byte(`<script>self.__next_f.push([1,"{\"outra\":1}"])</script>`))
	if !errors.Is(err, source.ErrFormatChanged) {
		t.Fatalf("err = %v, want ErrFormatChanged", err)
	}
}

func TestParseSearchEmptyPageIsTheEnd(t *testing.T) {
	// An empty result list is how the full sweep learns it reached the end;
	// it must not be mistaken for a format change.
	p, err := ParseSearch([]byte(`<script>self.__next_f.push([1,"{\"ads\":[]}"])</script>`))
	if err != nil || len(p.Listings) != 0 {
		t.Fatalf("got %d listings, err %v", len(p.Listings), err)
	}
}

func TestParseSearchWarnsWhenPricesVanish(t *testing.T) {
	page := `<script>self.__next_f.push([1,"{\"ads\":[{\"listId\":1,\"subject\":\"a\"},{\"listId\":2,\"subject\":\"b\"},{\"listId\":3,\"subject\":\"c\",\"priceValue\":\"R$ 10\"}]}"])</script>`
	p, err := ParseSearch([]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Listings) != 3 || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "1 de 3") {
		t.Fatalf("listings=%d warnings=%v", len(p.Listings), p.Warnings)
	}
}

func TestParseDetail(t *testing.T) {
	d, err := ParseDetail(read(t, "olx_detalhe_2026-08.html"))
	if err != nil {
		t.Fatal(err)
	}
	// Anonymized fixture: stable 36-char id kept as a placeholder.
	if len(d.SellerID) != 36 || d.Neighbourhood != "Savassi" {
		t.Fatalf("seller=%q neighbourhood=%q", d.SellerID, d.Neighbourhood)
	}
	if d.PhoneVerified != source.Yes || d.OnlinePayment != source.Yes {
		t.Fatalf("phone=%v pay=%v", d.PhoneVerified, d.OnlinePayment)
	}
	// The name="description" meta is cut at ~250 chars; og:description is whole.
	if len(d.Description) < 900 || strings.HasSuffix(d.Description, "...") ||
		!strings.Contains(strings.ToLower(d.Description), "confira meu perfil") {
		t.Fatalf("description (%d chars) looks cut: %q", len(d.Description), d.Description)
	}
	if strings.Contains(d.Description, "<br") || strings.Contains(d.Description, "&lt;") || !strings.Contains(d.Description, "\n") {
		t.Fatalf("description still has markup: %q", d.Description)
	}
}

func TestParseDetailCurrentFormat(t *testing.T) {
	d, err := ParseDetail(read(t, "olx_detalhe_2026-11.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.SellerID) != 36 || !strings.Contains(d.Description, "DDR5") {
		t.Fatalf("detail = %+v", d)
	}
}

func TestParseDetailMissingSellerSignalsKeepDescription(t *testing.T) {
	html := string(read(t, "olx_detalhe_2026-08.html"))
	html = strings.ReplaceAll(html, "&quot;phoneVerified&quot;", "&quot;x&quot;")
	html = strings.ReplaceAll(html, `"olxPay":`, `"y":`)
	d, err := ParseDetail([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	if d.PhoneVerified != source.Unknown || d.OnlinePayment != source.Unknown {
		t.Fatalf("phone=%v pay=%v, want unknown", d.PhoneVerified, d.OnlinePayment)
	}
	if d.Description == "" || d.SellerID == "" {
		t.Fatal("description or seller lost")
	}
}

func TestParseDetailUnknownPageIsFormatChanged(t *testing.T) {
	if _, err := ParseDetail([]byte("<html><body>página qualquer</body></html>")); !errors.Is(err, source.ErrFormatChanged) {
		t.Fatalf("err = %v", err)
	}
}

type route struct{ prefix, page string }

// fixtureFetcher serves saved pages: the network is the external boundary.
type fixtureFetcher struct {
	t     *testing.T
	pages []route // first matching prefix wins
	err   error
	urls  []string
}

func (f *fixtureFetcher) Fetch(_ context.Context, u string) (*crawler.Page, error) {
	f.urls = append(f.urls, u)
	if f.err != nil {
		return nil, f.err
	}
	for _, r := range f.pages {
		if strings.HasPrefix(u, r.prefix) {
			return &crawler.Page{URL: u, Status: 200, Body: read(f.t, r.page)}, nil
		}
	}
	f.t.Fatalf("unexpected url %s", u)
	return nil, nil
}

func TestReaderSearchAndDetail(t *testing.T) {
	f := &fixtureFetcher{t: t, pages: []route{
		{"https://www.olx.com.br/", "olx_busca_2026-11.html"},
		{"https://", "olx_detalhe_2026-11.html"},
	}}
	r := New(f)
	p, err := r.Search(context.Background(), "memoria ddr5", "", 1)
	if err != nil || len(p.Listings) != 50 {
		t.Fatalf("search: %d listings, %v", len(p.Listings), err)
	}
	if f.urls[0] != "https://www.olx.com.br/brasil?q=memoria+ddr5&sf=1" {
		t.Fatalf("fetched %s", f.urls[0])
	}
	l, err := r.Detail(context.Background(), p.Listings[0])
	if err != nil || l.Detail == nil || l.Detail.Description == "" {
		t.Fatalf("detail: %+v, %v", l.Detail, err)
	}
}

func TestReaderPropagatesBlock(t *testing.T) {
	blocked := &crawler.BlockedError{Host: "www.olx.com.br", Status: 403}
	r := New(&fixtureFetcher{t: t, err: blocked})
	if _, err := r.Search(context.Background(), "x", "", 1); !errors.Is(err, crawler.ErrBlocked) {
		t.Fatalf("search err = %v", err)
	}
	l := source.Listing{URL: "https://sp.olx.com.br/x/1"}
	got, err := r.Detail(context.Background(), l)
	if !errors.Is(err, crawler.ErrBlocked) || got.Detail != nil {
		t.Fatalf("detail err = %v, detail = %v", err, got.Detail)
	}
}
