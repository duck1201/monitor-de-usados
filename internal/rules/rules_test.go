package rules

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/duck1201/monitor-de-usados/internal/source"
)

// Ported from teste_filtros.py. The core knows no category, so the derived
// measurements come from a fixed-value domain; the hardware domain has its
// own tests over real titles.

type fixedDomain struct {
	fields   map[string]any
	mismatch *Mismatch
}

func (d fixedDomain) Fields(source.Listing) map[string]any { return d.fields }
func (d fixedDomain) FieldNames() []string                 { return nil }
func (d fixedDomain) CheckProduct(string, string) *Mismatch {
	return d.mismatch
}

type ad struct {
	title   string
	desc    string
	price   int64
	noPrice bool
	attrs   map[string]string
	derived map[string]any
	pro     source.Flag
}

func monitor() ad {
	return ad{
		title:   "Monitor OLED LG UltraGear 27 240Hz",
		price:   320_000,
		attrs:   map[string]string{"tipo_de_tela": "OLED", "condicao": "Usado - Excelente", "polegadas": "27 polegadas"},
		derived: map[string]any{"hz_titulo": 240, "hz": 240},
	}
}

func (a ad) eval(t *testing.T, filters ...Filter) Result {
	t.Helper()
	l := source.Listing{Title: a.title, PriceCents: a.price, HasPrice: !a.noPrice, Attributes: a.attrs, Professional: a.pro}
	if l.Attributes == nil {
		l.Attributes = map[string]string{}
	}
	if a.desc != "" {
		l.Detail = &source.Detail{Description: a.desc}
	}
	r, err := Evaluator{Domain: fixedDomain{fields: a.derived}}.Evaluate("", l, filters)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

var productFilters = []Filter{
	{"tipo_de_tela", "=", "OLED"},
	{"hz", ">=", "240"},
	{"condicao", "!=", "Com defeito ou avarias"},
	{"preco_centavos", ">=", "150000"},
}

func fields(r Result) []string {
	var out []string
	for _, x := range r.Rejections {
		out = append(out, x.Filter.Field)
	}
	sort.Strings(out)
	return out
}

func TestGoodListingPassesEverything(t *testing.T) {
	r := monitor().eval(t, productFilters...)
	if !r.Approved || len(r.Rejections) != 0 {
		t.Fatalf("result = %+v", r)
	}
}

func TestDefectiveMonitorIsRejected(t *testing.T) {
	// Real case: "Monitor gamer 27 240hz", R$ 200, "Com defeito ou avarias".
	a := monitor()
	a.title, a.price = `Monitor gamer 27" 240hz`, 20_000
	a.attrs = map[string]string{"tipo_de_tela": "OLED", "condicao": "Com defeito ou avarias"}
	r := a.eval(t, productFilters...)
	if r.Approved || !reflect.DeepEqual(fields(r), []string{"condicao", "preco_centavos"}) {
		t.Fatalf("rejections = %v", r.Rejections)
	}
}

func TestTooCheapMonitorIsRejected(t *testing.T) {
	// Real case: "Monitor Samsung 17polegas", R$ 140, declared OLED.
	a := monitor()
	a.title, a.price, a.derived = "Monitor Samsung 17polegas", 14_000, map[string]any{}
	a.attrs = map[string]string{"tipo_de_tela": "OLED", "condicao": "Usado - Bom"}
	r := a.eval(t, productFilters...)
	if !reflect.DeepEqual(fields(r), []string{"hz", "preco_centavos"}) {
		t.Fatalf("rejections = %v", r.Rejections)
	}
}

func TestAllRejectionsAreRecorded(t *testing.T) {
	a := monitor()
	a.price, a.derived, a.attrs = 1_000, map[string]any{}, map[string]string{"tipo_de_tela": "LCD"}
	if r := a.eval(t, productFilters...); len(r.Rejections) != 3 {
		t.Fatalf("rejections = %v", r.Rejections)
	}
}

func TestMissingDataRejectsPositiveOperator(t *testing.T) {
	a := monitor()
	a.title, a.attrs = "Monitor LG UltraGear 27 240Hz", map[string]string{"condicao": "Usado - Bom"}
	r := a.eval(t, Filter{"tipo_de_tela", "=", "OLED"})
	if r.Approved || !r.Rejections[0].Missing {
		t.Fatalf("result = %+v", r)
	}
}

func TestMissingDataPassesNegativeOperator(t *testing.T) {
	a := monitor()
	a.attrs = map[string]string{"tipo_de_tela": "OLED"}
	if r := a.eval(t, Filter{"condicao", "!=", "Com defeito ou avarias"}); !r.Approved {
		t.Fatalf("rejections = %v", r.Rejections)
	}
}

func TestEmptyTextCountsAsMissing(t *testing.T) {
	a := monitor()
	a.title, a.attrs = "Monitor LG UltraGear 27 240Hz", map[string]string{"tipo_de_tela": ""}
	if a.eval(t, Filter{"tipo_de_tela", "=", "OLED"}).Approved {
		t.Fatal("empty field approved")
	}
}

func TestMissingPriceIsMissing(t *testing.T) {
	a := monitor()
	a.noPrice = true
	r := a.eval(t, Filter{"preco_centavos", ">=", "1"})
	if r.Approved || !r.Rejections[0].Missing {
		t.Fatalf("result = %+v", r)
	}
}

func TestTextIgnoresCaseAndAccents(t *testing.T) {
	a := monitor()
	a.attrs = map[string]string{"condicao": "Usado - Excelente"}
	if !a.eval(t, Filter{"condicao", "=", "usado - excelente"}).Approved {
		t.Fatal("case-insensitive equality failed")
	}
	a.attrs = map[string]string{"condicao": "Condição Nova"}
	if !a.eval(t, Filter{"condicao", "=", "condicao nova"}).Approved {
		t.Fatal("accent-insensitive equality failed")
	}
}

func TestNumberFromTextWithUnit(t *testing.T) {
	a := monitor()
	if !a.eval(t, Filter{"polegadas", ">=", "27"}).Approved || a.eval(t, Filter{"polegadas", ">=", "32"}).Approved {
		t.Fatal("number with unit not compared")
	}
}

func TestTextFieldJoinsTitleAndDescription(t *testing.T) {
	// Real case: "Monitor Gamer BenQ ZOWIE XL2546K" (TN) marked OLED in the form.
	rule := Filter{"texto", "contem", "oled"}
	fake := monitor()
	fake.title = "Monitor Gamer BenQ ZOWIE XL2546K 240Hz"
	if fake.eval(t, rule).Approved {
		t.Fatal("form OLED passed the free-text rule")
	}
	byTitle := monitor()
	byTitle.title = "Monitor OLED Corsair Xeneon 27 240Hz"
	if !byTitle.eval(t, rule).Approved {
		t.Fatal("title OLED rejected")
	}
	byDesc := monitor()
	byDesc.title, byDesc.desc = "Monitor Corsair Xeneon 27 240Hz", "Painel OLED, QHD, como novo."
	if !byDesc.eval(t, rule).Approved {
		t.Fatal("description OLED rejected")
	}
}

func TestContainsAndNotContains(t *testing.T) {
	a := monitor()
	if !a.eval(t, Filter{"titulo", "contem", "ultragear"}).Approved ||
		!a.eval(t, Filter{"titulo", "nao_contem", "dell"}).Approved ||
		a.eval(t, Filter{"titulo", "contem", "samsung"}).Approved {
		t.Fatal("contem/nao_contem wrong")
	}
}

func TestBooleanComparedWithSimNao(t *testing.T) {
	rule := Filter{"anunciante_profissional", "=", "nao"}
	shop, person := monitor(), monitor()
	shop.pro, person.pro = source.Yes, source.No
	if !person.eval(t, rule).Approved || shop.eval(t, rule).Approved {
		t.Fatal("boolean comparison wrong")
	}
}

func TestNumericComparisonWithNonNumericRejects(t *testing.T) {
	a := monitor()
	a.derived = map[string]any{}
	if a.eval(t, Filter{"tipo_de_tela", ">=", "240"}).Approved {
		t.Fatal("OLED >= 240 approved")
	}
}

func TestUnknownOperatorFails(t *testing.T) {
	_, err := Evaluator{}.Evaluate("", source.Listing{Title: "x"}, []Filter{{"titulo", "parecido_com", "monitor"}})
	if err == nil || !strings.Contains(err.Error(), "parecido_com") {
		t.Fatalf("err = %v", err)
	}
}

func TestTitleSaysWordWithDigitForMissingField(t *testing.T) {
	// Real case of 09/10/2026: `tipo` blank, DDR5 written in the title.
	a := ad{title: "MEMORIA RAM DESKTOP DDR5 16GB 5600MHZ PICHAU HUBBLE CL 42", attrs: map[string]string{"compatibilidade": "Desktop"}}
	if !a.eval(t, Filter{"tipo", "=", "DDR5"}).Approved || a.eval(t, Filter{"tipo", "=", "DDR4"}).Approved {
		t.Fatal("title word did not stand for the missing field")
	}
	oled := ad{title: `Monitor Gamer Acer Predator X27U 27" WQHD 240HZ Oled`}
	without := ad{title: `Monitor Gamer Acer Predator X27U 27" WQHD 240HZ`}
	if !oled.eval(t, Filter{"tipo_de_tela", "=", "OLED"}).Approved || without.eval(t, Filter{"tipo_de_tela", "=", "OLED"}).Approved {
		t.Fatal("OLED in title not honored")
	}
}

func TestQuantityInTitleDoesNotStandForMissingField(t *testing.T) {
	if (ad{title: "PC gamer 16 GB ram"}).eval(t, Filter{"tamanho", "=", "16 GB"}).Approved {
		t.Fatal("quantity stood for missing field")
	}
	// "240" in the title is no proof of Hz: it may be the price or the model.
	if (ad{title: "Monitor OLED 27GX240", derived: map[string]any{}}).eval(t, Filter{"hz", ">=", "240"}).Approved {
		t.Fatal("number stood for missing hz")
	}
}

func TestTitleWordNeedsUnicodeBoundary(t *testing.T) {
	// "mãe": no word boundary before "e"; "ãe" must not count as "e".
	if (ad{title: "Placa mãe"}).eval(t, Filter{"marca", "contem", "e"}).Approved {
		t.Fatal("letter inside an accented word matched as a word")
	}
}

func TestDomainMismatchIsReportedFirst(t *testing.T) {
	l := source.Listing{Title: "PC Gamer", Attributes: map[string]string{}}
	d := fixedDomain{mismatch: &Mismatch{Expected: "cpu", Got: "computador", Reason: "objeto principal diferente do pedido"}}
	r, err := Evaluator{Domain: d}.Evaluate("CPU", l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Approved || r.Rejections[0].Filter.Field != ProductField || !strings.Contains(r.Rejections[0].String(), "computador") {
		t.Fatalf("result = %+v", r)
	}
	// Without a product name there is nothing to check.
	if r, _ := (Evaluator{Domain: d}).Evaluate("", l, nil); !r.Approved {
		t.Fatal("product check ran without a product")
	}
}

func TestCheckFieldsDenouncesTypo(t *testing.T) {
	a := monitor()
	l := source.Listing{Title: a.title, Attributes: a.attrs}
	e := Evaluator{Domain: fixedDomain{fields: a.derived}}
	got := e.CheckFields([]Filter{{"tipo_de_tella", "=", "OLED"}, {"hz", ">=", "240"}}, []source.Listing{l, l})
	if !reflect.DeepEqual(got, []string{"tipo_de_tella"}) {
		t.Fatalf("unknown = %v", got)
	}
	if got := e.CheckFields(productFilters, []source.Listing{l}); len(got) != 0 {
		t.Fatalf("valid fields denounced: %v", got)
	}
	// Without a sample there is no way to know; accusing would be a false alarm.
	if got := e.CheckFields([]Filter{{"qualquer_coisa", "=", "x"}}, nil); len(got) != 0 {
		t.Fatalf("empty sample denounced %v", got)
	}
}

func TestValidateFilter(t *testing.T) {
	if err := ValidateFilter(Filter{"hz", ">=", "240"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateFilter(Filter{"", "=", "x"}); err == nil {
		t.Fatal("empty field accepted")
	}
}
