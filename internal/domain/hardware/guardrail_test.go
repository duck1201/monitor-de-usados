package hardware

import (
	"strings"
	"testing"

	"github.com/duck1201/monitor-de-usados/internal/rules"
	"github.com/duck1201/monitor-de-usados/internal/source"
)

// Cases ported from the legacy tests (teste_hardware_especifico.py,
// teste_objeto_principal_filtro.py, teste_regua_objeto.py). Titles are real
// listings that motivated each rule.

func listing(title string) source.Listing {
	return source.Listing{Source: "olx", ExternalID: "1", Title: title, Attributes: map[string]string{}}
}

func evaluate(t *testing.T, product string, l source.Listing, filters ...rules.Filter) rules.Result {
	t.Helper()
	r, err := rules.Evaluator{Domain: Domain{}}.Evaluate(product, l, filters)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type pair struct{ product, title string }

func expectApproved(t *testing.T, cases []pair) {
	t.Helper()
	for _, c := range cases {
		if r := evaluate(t, c.product, listing(c.title)); !r.Approved {
			t.Errorf("pedido %q, título %q: reprovado %v, esperado aprovado", c.product, c.title, r.Rejections)
		}
	}
}

func expectRejected(t *testing.T, cases []pair) {
	t.Helper()
	for _, c := range cases {
		if r := evaluate(t, c.product, listing(c.title)); r.Approved {
			t.Errorf("pedido %q, título %q: aprovado, esperado reprovado", c.product, c.title)
		}
	}
}

func each(product string, titles ...string) []pair {
	out := make([]pair, len(titles))
	for i, title := range titles {
		out[i] = pair{product, title}
	}
	return out
}

func TestCPUWithCoolerStaysCPU(t *testing.T) {
	expectApproved(t, each("CPU",
		"Ryzen 5600X com cooler original", "Processador Xeon E5 2630 + cooler",
		"Ryzen 5600X e cooler AMD", "Kit CPU + cooler", "CPU Xeon E5 2680 + cooler"))
}

func TestCoolerDoesNotFreeOtherSets(t *testing.T) {
	expectRejected(t, each("CPU", "CPU + cooler + placa mãe", "Kit CPU + RAM", "PC Xeon com cooler"))
}

func TestRAMFormatFromAnyEvidence(t *testing.T) {
	cases := []struct {
		title, desc string
		attrs       map[string]string
	}{
		{"Kingston 16GB DDR5 SO-DIMM", "", nil},
		{"Kingston 16GB DDR5", "Formato SODIMM", nil},
		{"Kingston 16GB DDR5", "", map[string]string{"compatibilidade": "Notebook"}},
	}
	for _, c := range cases {
		l := listing(c.title)
		if c.desc != "" {
			l.Detail = &source.Detail{Description: c.desc}
		}
		for k, v := range c.attrs {
			l.Attributes[k] = v
		}
		if r := evaluate(t, "", l, rules.Filter{Field: "formato_ram", Op: "=", Value: "sodimm"}); !r.Approved {
			t.Errorf("%q: notebook rule rejected: %v", c.title, r.Rejections)
		}
		if r := evaluate(t, "", l, rules.Filter{Field: "formato_ram", Op: "=", Value: "dimm"}); r.Approved {
			t.Errorf("%q: desktop rule approved a SO-DIMM", c.title)
		}
	}
}

func TestRAMFormatConflictIsNotCertainty(t *testing.T) {
	cases := []struct {
		texts []string
		want  string
	}{
		{[]string{"DDR5 SODIMM", "Desktop"}, ""},
		{[]string{"DDR5 16GB SO DIMM"}, "sodimm"},
		{[]string{"DDR5 16GB UDIMM"}, "dimm"},
		{[]string{"DDR5 16GB"}, ""},
	}
	for _, c := range cases {
		if got := RAMFormat(c.texts); got != c.want {
			t.Errorf("RAMFormat(%q) = %q, want %q", c.texts, got, c.want)
		}
	}
}

func TestNicheItemsDoNotConfusePartMachineAndAccessory(t *testing.T) {
	expectRejected(t, []pair{
		{"Xeon E5 2630", "Servidor Xeon E5 2630 completo"},
		{"Servidor Xeon", "Processador Xeon E5 2630"},
		{"Raspberry Pi 4", "Case Raspberry Pi 4"},
		{"Orange Pi", "PC completo Orange Pi"},
		{"SSD", "Servidor com SSD"},
	})
}

func TestGapsSeenInEvalFallWithoutModel(t *testing.T) {
	expectRejected(t, []pair{
		{"RX 580", "Pc gamer i3 Rx580 completo troco em iPhone ou vídeogame"},
		{"Xeon E5 2680", "PC Xeon E5 2680 e placa de vídeo"},
	})
}

func TestSupportContextIsNotAKitSold(t *testing.T) {
	expectApproved(t, []pair{
		{"Placa mãe", "Placa mãe para kit de upgrade"},
		{"Placa mãe B550", "Placa mãe B550 suporta 2x16GB"},
	})
}

// Owner's decision on 03/10/2026: a stick kit is the product itself. Since
// 10/10/2026 the requested capacity is PER STICK, exact or as a floor.
func TestStickKitWithRightCapacityMeetsRequest(t *testing.T) {
	expectApproved(t, each("Memória DDR5 32GB+ 6000MHz+",
		"Kit Corsair 32GB DDR5 7200Mhz CL34",
		"Memória Corsair Dominator Intel Xmp 2x32gb Ddr5 C30 6000mhz",
		"Kit Memória RAM 64GB (2x32GB) DDR5 6000MHz CL30 Kingston Fury Beast",
		"Memória ram DDR5 Corsair VENGEANCE 32GB (1x32GB) 6000MT/s CL30",
		"Memória Kingston Fury Beast RGB 32GB DDR5 6000mhz"))
}

func TestStickKitWithOtherCapacityOrOtherPartFalls(t *testing.T) {
	expectRejected(t, []pair{
		{"Memória ram 16GB DDR5", "Memoria ram DDR5 2x 16gb 6000mhz CL30"},
		{"Memória ram 16GB DDR5", "Memoria RAM DDR5 32GB 2x 16GB 5600MHz"},
		{"Memória DDR5 32GB+ 6000MHz+", "Memória Ddr5 16gb (2x8gb) 6000mhz"},
		{"Memória DDR5 32GB+ 6000MHz+", "Memória Corsair Vengeance Rgb (2x16gb) 6000mhz Ddr5 Cl30"},
		{"Memória DDR5 32GB+ 6000MHz+", "2X16GB LEXAR THOR Z WHITE 6000MHZ (nova)"},
		{"Memória DDR5 32GB+ 6000MHz+", "Kit Memória Corsair Vengeance RGB DDR5 32GB (2x16GB) 6000MT/s CL36 - Intel XMP 3.0"},
		{"Memória DDR5 32GB+ 6000MHz+", "MEMORIA RAM CORSAIR VENGEANCE RGB 2X24GB (48GB) DDR5 6000MHZ"},
		{"Memória DDR5 32GB+ 6000MHz+", "Memória Ram Kingston Fury Beast DDR5 64GB 6000MHZ (4x16GB) CL36 UR0432 KF560C36B"},
		{"Memória DDR5 32GB+ 6000MHz+", "Memória RAM Crucial Pro DDR5 32GB 6400Mhz (16GBx2) CL38 CP16G64C38U5B."},
		{"Memória ram 16GB DDR5", "Kit para PC AM5 - Ryzen 5 8500G + Memória DDR5 16GB"},
		{"Memória ram 16GB DDR5", "Kit PC Ryzen 5 7600 DDR5 16GB"},
		{"Memória DDR5 32GB+ 6000MHz+", "Kit Placa mãe B650 32GB DDR5"},
		{"Memória DDR5 32GB+ 6000MHz+", "Kit Intel Core i5 14400F + 2x16GB DDR5 6000MHz XMP"},
	})
}

func TestExactCapacityRequestIsOneStick(t *testing.T) {
	expectRejected(t, []pair{
		{"RAM DDR5 16GB", "DDR5 Kingston 16GB RGB (kit com 2x pentes/módulos de 8GB)"},
		{"Memória ram 16GB DDR5", "Memória RAM 16GB (2x8GB) Kingston FURY Beast DDR5 5200MHz"},
		{"Memória ram 16GB DDR5", "Kit 2 Memória Ram 8GB DDR5 Gloway Branca [16GB Dual Channel]"},
		{"Memória ram 16GB DDR5", "Kit 2x Memória Zalia 8gb Ddr5 5600b (dell) Total 16gb (Usado)"},
		{"Memória ram 16GB DDR5", "Memora ram ddr5 fury 2x8 16gb"},
	})
}

func TestSingleOrAmbiguousStickPasses(t *testing.T) {
	expectApproved(t, each("Memória ram 16GB DDR5",
		"Memória RAM Kingston Fury Beast 16GB DDR5 5600MHz",
		"Memória Samsung 16gb Ddr5 4800mhz - Pc - M323r2ga3bb0 - Nova (Usado)",
		// "Kit 2" without each stick's size: doubt goes through.
		"KIT 2 Kingston Fury Beast DDR5 5200 16GB",
		// Every DDR5 has on-die ECC; "ECC" alone is not server memory.
		"Memória DDR5 16GB ECC 5600MHz",
		// No readable capacity: uncertainty, not rejection.
		"Memória DDR5 Kingston Fury"))
}

func TestRegisteredMemoryDoesNotMeetDesktopRequest(t *testing.T) {
	expectRejected(t, each("Memória ram 16GB DDR5",
		"Memória RAM DDR5 ECC RDIMM 16GB, PC5-5600B-RD0-1010-XT",
		"Memória RAM 16GB DDR5 RDIMM",
		"Memória DDR5 16GB Registrada Servidor Dell"))
}

func TestServerRequestAcceptsRDIMM(t *testing.T) {
	expectApproved(t, []pair{{"Memória DDR5 16GB RDIMM", "Memória DDR5 16GB RDIMM ECC"}})
}

func TestProcessorRejectsPCInWrongCategory(t *testing.T) {
	cases := []pair{
		{"Ryzen 5 5600X", "PC Gamer Ryzen 5 5600X 16GB RTX 2060"},
		{"Intel Core i5 12400F", "Computador Intel Core i5 12400F completo"},
		{"Processador Xeon E5", "Desktop Xeon E5 com 16GB de RAM"},
	}
	for _, c := range cases {
		l := listing(c.title)
		l.Category = "Processadores"
		r := evaluate(t, c.product, l, rules.Filter{Field: "categoria", Op: "=", Value: "Processadores"})
		if r.Approved {
			t.Errorf("%q approved", c.title)
			continue
		}
		if !strings.Contains(r.Rejections[0].String(), rules.ProductField) {
			t.Errorf("%q: first rejection %v, want %s", c.title, r.Rejections[0], rules.ProductField)
		}
	}
}

func TestSinglePartOrContextIsNotBlocked(t *testing.T) {
	expectApproved(t, each("Ryzen 5 5600X",
		"Ryzen 5 5600X", "Processador Ryzen 5600X para PC gamer", "Processador de notebook Ryzen 5"))
	expectApproved(t, []pair{{"PC Ryzen 5600X", "PC Ryzen 5600X"}})
}

func TestMachineSpecWithoutPCWordIsNotACPU(t *testing.T) {
	for _, title := range []string{"Xeon E5 2630 V4 R7 360 32GB RAM Wi-Fi Bluetooth", "Ryzen 5 5600X RTX 2060 16GB RAM"} {
		expectRejected(t, []pair{{"CPU", title}})
		expectApproved(t, []pair{{"PC completo", title}})
	}
}

func TestExplicitGiftIsNotAKit(t *testing.T) {
	expectApproved(t, []pair{
		{"CPU Xeon E5 2630", "CPU Xeon E5 2630 + placa mãe de brinde"},
		{"CPU Xeon E5 2630", "CPU Xeon E5 2630 + brinde: placa mãe defeituosa"},
		{"Mouse", "Mouse + teclado de brinde"},
	})
}

func TestGiftWordDoesNotFreeKitOrMachine(t *testing.T) {
	expectRejected(t, each("CPU",
		"CPU + placa mãe", "Kit CPU + placa mãe + mouse de brinde",
		"CPU + placa mãe não é brinde", "CPU + placa mãe sem brinde", "PC completo + CPU de brinde"))
}

func TestSupportDoesNotProveMachine(t *testing.T) {
	for _, title := range []string{
		"Xeon E5 2630 V4 para PC R7 360 32GB RAM",
		"Ryzen 5 5600X suporta RTX 2060 e 16GB RAM",
		"Xeon E5 2630 V4 32GB RAM suportada",
	} {
		if got := MainObject(title); got == "computador" {
			t.Errorf("MainObject(%q) = computador", title)
		}
	}
}

func TestGenericRuleRejectsMachineOrSet(t *testing.T) {
	expectRejected(t, []pair{
		{"Ryzen 5 5600X", "Kit Ryzen 5600X + Placa mãe B450"},
		{"Memória RAM DDR5 16GB", "Kit memórias DDR5 2x16GB"},
		{"SSD 512GB", "PC completo com SSD 512GB"},
		{"SSD 512GB", "SSD 512GB + HD 1TB"},
		{"Mouse", "Combo mouse e teclado"},
		{"Monitor OLED", "Notebook com tela OLED"},
		{"RTX 4060 Ti", "PC gamer RTX 4060 Ti"},
	})
}

func TestContextIsNotObjectAndSetOnlyWhenAsked(t *testing.T) {
	expectApproved(t, []pair{
		{"SSD 512GB", "SSD 512GB para PC"},
		{"Memória RAM DDR5", "Memória RAM DDR5 para notebook"},
		{"Monitor OLED 240Hz+", "Monitor OLED 240Hz+"},
		{"Kit RAM 2x16GB", "Kit RAM 2x16GB"},
		{"Kit CPU + placa mãe", "Kit CPU + placa mãe"},
	})
}

func TestSetRequestRejectsSingleOrDifferentComposition(t *testing.T) {
	expectRejected(t, []pair{
		{"PC completo Ryzen 5600X", "Processador Ryzen 5600X"},
		{"Kit CPU + placa mãe", "CPU Ryzen 5600X"},
		{"Kit CPU + placa mãe", "Placa mãe B450"},
		{"Kit CPU + placa mãe", "Kit CPU + RAM"},
		{"Kit CPU + placa mãe", "Kit CPU + placa mãe + RAM"},
		{"Kit RAM 2x16GB", "Memória RAM DDR5 16GB"},
	})
}

func TestNoExplicitMainObjectDoesNotBlockByMentionedPart(t *testing.T) {
	for _, title := range []string{
		"Lenovo ThinkPad T480 - Intel Core i5 8ª geração",
		"Lenovo Thinkpad T480 I7 8a Geração 8gb Ram Ssd 240gb usado",
		"Dell Latitude 5400 Intel Core i5 8GB RAM",
		"Marca desconhecida Intel Core i5 8GB RAM",
	} {
		if got := MainObject(title); got != "" {
			t.Errorf("MainObject(%q) = %q, want none", title, got)
		}
		expectApproved(t, []pair{{"Notebook", title}})
	}
}

func TestCompoundNounCPUCoolerIsCooler(t *testing.T) {
	for _, title := range []string{"Cpu Cooler Rgb Led Processador Intel Amd Ryzen Am4 1151 1155", "CPU cooler AM4"} {
		if got := MainObject(title); got != "cooler" {
			t.Errorf("MainObject(%q) = %q, want cooler", title, got)
		}
		expectApproved(t, []pair{{"Cooler AM4", title}})
		expectRejected(t, []pair{{"CPU", title}})
	}
}

func TestAliasAtStartIdentifiesSingle(t *testing.T) {
	want := map[string]string{"Ryzen 5 5600X": "cpu", "RTX 4060 Ti": "gpu", "RAM DDR5 16GB": "ram"}
	for title, fam := range want {
		if got := MainObject(title); got != fam {
			t.Errorf("MainObject(%q) = %q, want %q", title, got, fam)
		}
	}
}
