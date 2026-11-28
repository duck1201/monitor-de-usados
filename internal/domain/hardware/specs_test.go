package hardware

import (
	"testing"

	"github.com/duck1201/monitor-de-usados/internal/source"
)

// Ported from teste_coletor_olx.py (capacity, Hz, MHz). In the legacy these
// lived in the OLX reader; here they are the domain's.

func TestTotalGB(t *testing.T) {
	cases := []struct {
		title string
		want  int // 0 = none
	}{
		{"Memória RAM DDR5 32GB 6000MHz", 32},
		{"Memória RAM DDR5 32Gb (2x16) RGB 5200MHz", 32},
		{"MEMÓRIA GAMER DDR5 2X16GB (32GB) LANCER BLADE", 32},
		{"MEMORIA CORSAIR VENGEANCE 2X24GB (48GB) DDR5", 48},
		{"Memória RAM para notebook 64GB, sendo 2x32GB", 64},
		{"Corsair Vengeance 5600mhz DDR5 32GB 1x32", 32},
		{"Memória Ddr5 16gb (2x 8gb)", 16},
		{"Kit Memórias RAM DDR4 2x8GB 2666Mhz (16GB RAM)", 16},
		{"G.skill trident z5 rgb preta 6000mhz Cl36 2x16gb", 32},
		{"Memória RAM DDR5 16GB 5600MHz", 16},
		// Reversed, size first (real case of 09/10/2026).
		{"Memória RAM DDR5 Kingston renegade 16X2 7200mhz cl 36", 32},
		{"Memoria DDR4 8x2 3200mhz", 16},
		{"Monitor 16x10 com 16GB de brinde", 16}, // aspect ratio is not a kit
		{"Monitor OLED 27 polegadas 240Hz", 0},
		{"Monitor 27 polegadas 16x9 240Hz", 0}, // "16x9" is not 144 GB
	}
	for _, c := range cases {
		got, ok := TotalGB(c.title)
		if (c.want == 0 && ok) || (c.want != 0 && got != c.want) {
			t.Errorf("TotalGB(%q) = %d, %v; want %d", c.title, got, ok, c.want)
		}
	}
}

func fieldsOf(title, desc string) map[string]any {
	l := source.Listing{Title: title}
	if desc != "" {
		l.Detail = &source.Detail{Description: desc}
	}
	return Domain{}.Fields(l)
}

func TestHzComesFromTitle(t *testing.T) {
	f := fieldsOf("Monitor OLED LG 27 240Hz", "")
	if f["hz_titulo"] != 240 || f["hz"] != 240 {
		t.Fatalf("fields = %v", f)
	}
	if _, ok := f["mhz"]; ok {
		t.Fatal("monitor Hz became memory MHz")
	}
}

func TestDescriptionFillsTitleGap(t *testing.T) {
	// Real case: "240mhz" in the title (wrong unit, correctly ignored) and
	// "240Hz" in the description.
	if f := fieldsOf("Monitor OLED husky 240mhz", ""); f["hz"] != nil {
		t.Fatalf("hz from wrong unit: %v", f["hz"])
	}
	f := fieldsOf("Monitor OLED husky 240mhz", "Monitor OLED 27 polegadas, 240Hz, QHD.")
	if f["hz_descricao"] != 240 || f["hz"] != 240 || f["hz_titulo"] != nil {
		t.Fatalf("fields = %v", f)
	}
}

func TestTitleWinsOverDescription(t *testing.T) {
	f := fieldsOf("Monitor OLED LG 27 240Hz", "Bem melhor que os monitores de 360hz da concorrência.")
	if f["hz_titulo"] != 240 || f["hz_descricao"] != 360 || f["hz"] != 240 {
		t.Fatalf("fields = %v", f)
	}
}

func TestMemorySpeed(t *testing.T) {
	for title, want := range map[string]int{"DDR5 32GB 6000MHz": 6000, "Kingston 6400Mts CL32": 6400, "DDR5 5600 mhz": 5600} {
		if got := fieldsOf(title, "")["mhz"]; got != want {
			t.Errorf("mhz(%q) = %v, want %d", title, got, want)
		}
	}
	f := fieldsOf("Memória DDR5 32GB 6000MHz", "")
	if f["hz"] != nil || f["mhz"] != 6000 {
		t.Fatalf("memory MHz became monitor Hz: %v", f)
	}
}

func TestMemoryMeasurementsFromDescription(t *testing.T) {
	if f := fieldsOf("Corsair Vengeance RGB branca CL36", ""); f["gb"] != nil || f["mhz"] != nil {
		t.Fatalf("fields without detail = %v", f)
	}
	f := fieldsOf("Corsair Vengeance RGB branca CL36", "Kit 2x16GB DDR5 6000MHz, lacrado.")
	if f["gb"] != 32 || f["mhz"] != 6000 {
		t.Fatalf("fields = %v", f)
	}
}

func TestXeonRevision(t *testing.T) {
	cases := map[string]string{
		"Xeon E5 2680 v4":                   "4",
		"Processador Intel Xeon E5-2630 V3": "3",
		"Xeon E5 2680":                      "",
		"Xeon E5 2680 v3 e E5 2670 v2":      "", // two models: no single revision
	}
	for title, want := range cases {
		if got := XeonRevision(source.Listing{Title: title}); got != want {
			t.Errorf("XeonRevision(%q) = %q, want %q", title, got, want)
		}
	}
}
