package hardware

import (
	"fmt"
	"sort"
	"strings"

	"github.com/duck1201/monitor-de-usados/internal/rules"
)

// The product rules: the object sold must be the object asked for, and
// mentioning a part is not selling it. Ported from the legacy
// guardrails_produto.py; each rule's motivating case is a test.

// Family is a vocabulary entry: an alias that names a product family.
type Family struct {
	Name  string
	Alias string
}

// Vocabulary is the reviewed seed the legacy shipped approved (schema.sql,
// vocabulario_busca). Only these aliases may identify a family.
var Vocabulary = []Family{
	{"cpu", "processador"}, {"cpu", "cpu"}, {"cpu", "ryzen"}, {"cpu", "intel core"},
	{"gpu", "placa de video"}, {"gpu", "placa grafica"}, {"gpu", "gpu"},
	{"gpu", "rtx"}, {"gpu", "gtx"}, {"gpu", "radeon"},
	{"ram", "memoria ram"}, {"ram", "memoria"}, {"ram", "ram"}, {"ram", "pente"}, {"ram", "modulo"},
	{"monitor", "monitor"},
}

var originalFamilies = map[string]bool{"cpu": true, "gpu": true, "ram": true, "monitor": true}

var (
	introRe = compile(`^(?:(?:vendo|venda de|promocao|oportunidade|novo|usado|completo)\s+|loja fisica\s+)`)
	kindRes = func() []struct {
		kind    string
		pattern string
		re      re
	} {
		kinds := [][2]string{
			{"placa_arm", `(?:raspberry\s*pi|orange\s*pi|placa arm)`},
			{"computador", `(?:servidor|mini\s*(?:pc|computador)|thin client|pc|computador|desktop)`},
			{"notebook", `(?:notebook|laptop|computador portatil)`},
			{"acessorio", `(?:case|carcaca|capa)`},
			{"cooler", `cpu cooler`},
			{"cpu", `(?:processadores?|cpu|xeon|threadripper|pentium|celeron|athlon|epyc|core i[3579]|` +
				`core\s*2\s*(?:duo|quad)|i[3579])`},
			{"gpu", `rx\s*\d{3,4}`},
			{"ssd", `(?:ssd|unidade de estado solido)`},
			{"hdd", `(?:hd|hdd|disco rigido)`},
			{"placa_mae", `placa mae`}, {"fonte", `fonte`},
			{"cooler", `(?:cooler|dissipador|water cooler|watercooler)`},
			{"gabinete", `gabinete`}, {"mouse", `mouse`}, {"teclado", `teclado`},
			{"cabo", `cabo`}, {"adaptador", `adaptador`},
			{"caixa_vazia", `(?:caixa vazia|somente (?:a )?caixa)`},
			{"celular", `(?:celular|smartphone|iphone|telefone celular)`},
			{"geladeira", `(?:geladeira|refrigerador)`},
			{"lavadora", `(?:maquina de lavar|lavadora(?: de roupas)?|lava e seca)`},
			{"sofa", `sofa`}, {"mesa", `mesa`}, {"cadeira", `cadeira`},
			{"bicicleta", `(?:bicicleta|bike)`},
			{"furadeira", `furadeira`}, {"parafusadeira", `parafusadeira`},
			{"microondas", `(?:microondas|micro ondas|forno microondas|forno micro ondas)`},
		}
		out := make([]struct {
			kind    string
			pattern string
			re      re
		}, len(kinds))
		for i, k := range kinds {
			out[i].kind, out[i].pattern = k[0], k[1]
			out[i].re = compile(`^(?:` + k[1] + `)(?:\s|$)`)
		}
		return out
	}()
	setStartRe     = compile(`^(?:kit|combo|conjunto|setup)\b`)
	modulesRe      = compile(`\b[2-9]\s*[x×]\s*\d+\s*(?:gb|gigas)\b`)
	modulesStartRe = compile(`^[2-9]\s*[x×]\s*\d+\s*(?:gb|gigas)\b`)
	partSplitRe    = compileI(`\+|\be\b`)
	noGiftRe       = compile(`\b(?:sem brinde|nao.*brinde|brinde nao)\b`)
	giftRe         = compile(`\bde brinde\b`)
	giftStartRe    = compile(`^brinde\b`)
	kitPrefixRe    = compile(`^(?:kit|combo|conjunto)(?: de)?\s+`)
	machineCPURe   = compile(`^(?:xeon|ryzen|core|intel core)\b`)
	supportRe      = compile(`\b(?:para|suporta|compativel|compatibilidade)\b`)
	machineGPURe   = compile(`\b(?:r[579]\s+\d{3}|rx\s*\d{3,4}|[rg]tx\s*\d{3,4})\b`)
	machineRAMRe   = compile(`\b\d+\s*gb\s+(?:de\s+)?ram\b`)
	cpuPlusCooler  = compileI(`\bcpu\s*\+\s*cooler\b`)
)

func stripIntro(text string) string {
	text = normalize(text)
	for {
		clean := introRe.replaceFirst(text, "")
		if clean == text {
			return text
		}
		text = clean
	}
}

// stripGifts only removes separate free extras; it never turns a kit into
// a single item.
func stripGifts(text string) string {
	parts := partSplitRe.split(text)
	kept := parts[:1]
	for _, p := range parts[1:] {
		name := normalize(p)
		negated := noGiftRe.search(name)
		free := giftRe.search(name) || giftStartRe.search(name)
		if negated || !free {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " + ")
}

// MainObject is the kind of object text sells, or "" when it does not say.
func MainObject(text string) string {
	noGifts := stripGifts(text)
	name := stripIntro(noGifts)
	name = kitPrefixRe.replaceFirst(name, "")
	// A machine spec may start with the CPU without saying "PC". Requiring
	// an explicit GPU and RAM keeps a CPU spec from becoming a PC.
	if machineCPURe.search(name) && !supportRe.search(name) &&
		machineGPURe.search(name) && machineRAMRe.search(name) {
		return "computador"
	}
	for _, k := range kindRes {
		if k.re.search(name) {
			// Normalizing drops '+'. "CPU + cooler" sells a CPU, while "CPU
			// cooler" is the compound noun of a cooling system.
			if k.pattern == "cpu cooler" && cpuPlusCooler.search(noGifts) {
				continue
			}
			return k.kind
		}
	}
	// Without an explicit main object, abstaining is safer than guessing the
	// part sold: a machine would be blocked for mentioning its RAM.
	fam := localFamily(name)
	if fam == "" || fam == "outro" {
		return ""
	}
	for _, v := range Vocabulary {
		alias := normalize(v.Alias)
		if v.Name == fam && (name == alias || strings.HasPrefix(name, alias+" ")) {
			return fam
		}
	}
	return ""
}

var (
	orSplitRe  = compile(`\b(?:ou|e)\b`)
	specRe     = compile(`^(?:\d+(?: \d+)?\s*(?:nucleos|cores|threads|hz|mhz|ghz)|(?:hd|fhd|qhd|uhd) a \d+\s*hz|(?:hdmi|displayport|usb|vga|dvi)(?: [0-9c]+){0,2})$`)
	storageRe  = compile(`^(?:cartao (?:de )?memoria|memorias? (?:flash|rom|interna))\b`)
	ramWordRe  = compile(`\b(?:ram|ddr[2-5])\b`)
	machineCtx = compile(`\b(?:notebook|laptop|pc|computador)\b`)
	principals = func() []struct {
		family string
		re     re
	} {
		ps := [][2]string{
			{"ram", `(?:kit (?:de )?)?(?:memoria|ram|pente|modulo)`},
			{"cpu", `(?:processador|cpu)`},
			{"gpu", `(?:placa de video|placa grafica|gpu)`},
			{"monitor", `monitor`},
			{"notebook", `(?:notebook|laptop|computador portatil|pc portatil)`},
			{"computador", `(?:mini pc|pc|computador|desktop|all in one)`},
			{"outro", `(?:placa mae|ssd|hdd|hd|fonte|cooler|dissipador|ventoinha|` +
				`gabinete|cabo|adaptador|mouse|teclado|roteador|nobreak|headset)`},
		}
		out := make([]struct {
			family string
			re     re
		}, len(ps))
		for i, p := range ps {
			out[i].family = p[0]
			out[i].re = compile(`^(?:` + p[1] + `)(?:\s|$)`)
		}
		return out
	}()
)

// localFamily is the legacy familia_local: the announced main noun wins
// over components cited in the name.
func localFamily(product string) string {
	name := normalize(product)
	parts := orSplitRe.split(name)
	if len(parts) > 1 {
		// Known attributes are not other products; "HDMI e uma RTX" stays doubt.
		for _, p := range parts[1:] {
			if !specRe.search(strings.TrimSpace(p)) {
				return ""
			}
		}
	}
	// Storage is also called memory; not RAM.
	if storageRe.search(name) {
		return "outro"
	}
	if strings.HasPrefix(name, "memorias ") && ramWordRe.search(name) {
		return "ram"
	}
	for _, p := range principals {
		if p.re.search(name) {
			return p.family
		}
	}
	if machineCtx.search(name) {
		return "" // composite context without a clear main object
	}
	type hit struct {
		words  int
		family string
	}
	var hits []hit
	for _, v := range Vocabulary {
		if !originalFamilies[v.Name] || uselessAlias(v.Name, v.Alias) {
			continue
		}
		alias := normalize(v.Alias)
		if alias != "" && strings.Contains(" "+name+" ", " "+alias+" ") {
			hits = append(hits, hit{len(strings.Fields(alias)), v.Name})
		}
	}
	if len(hits) == 0 {
		return ""
	}
	most := 0
	for _, h := range hits {
		most = max(most, h.words)
	}
	fams := map[string]bool{}
	for _, h := range hits {
		if h.words == most {
			fams[h.family] = true
		}
	}
	// Two equally strong contexts call for restraint, not a lexical bet.
	if len(fams) != 1 {
		return ""
	}
	for f := range fams {
		return f
	}
	return ""
}

func uselessAlias(family, alias string) bool {
	if family != "cpu" {
		return false
	}
	name := normalize(alias)
	for _, phrase := range []string{"cerebro do computador", "cerebro computador", "coracao do computador"} {
		if name == phrase || strings.HasPrefix(name, phrase+" ") {
			return true
		}
	}
	return false
}

var (
	kitOfRe         = compile(`^(?:kit|combo|conjunto)(?:\s+(?:de|com))?\s+`)
	countPrefixRe   = compile(`^(?:\d+\s*x?|dois|duas)\s+(?:(?:pentes?|modulos?)\s+(?:de\s+)?)?`)
	capacityStartRe = compile(`^(?:\d+\s*(?:x\s*\d+\s*)?gb\s+)+`)
	ddrRe           = compile(`\bddr[2-5]\b`)
	fitsInRe        = compile(`\b(?:para|pra|de|p)\s+(?:o\s+|um\s+)?(?:pc|notebook|desktop|computador|laptop)\b`)
	overclockRe     = compile(`\b(?:intel\s+)?xmp\b|\b(?:amd\s+)?expo\b`)
	otherPartRe     = compile(`\b(?:pc|computador|ryzen|intel|core|xeon|processador|cpu|placa|ssd|nvme|hd|gabinete|fonte)\b`)
)

// IsStickKit tells whether text sells several sticks of RAM, which are
// ONE product sold under one code ("Kit 2x16GB DDR5", "Memória 32GB
// (2x16GB)"), not a set of different objects.
// Owner's decision on 03/10/2026: a stick kit meets the request when the
// capacity matches (checked apart, in CheckProduct). Before that, every
// "2x16GB" fell as an unrequested kit: 210 legitimate listings of "Memória
// DDR5 32GB+ 6000MHz+" and 28 of the 16GB one.
func IsStickKit(text string) bool {
	name := stripIntro(stripGifts(text))
	name = kitOfRe.replaceFirst(name, "")
	name = countPrefixRe.replaceFirst(name, "")
	// "Kit 16GB 2x8GB DDR5": the capacity may come before the memory noun.
	name = capacityStartRe.replaceFirst(name, "")
	// "2X16GB LEXAR THOR", "Kit Corsair 32GB DDR5": sellers starting with
	// the brand. Another machine or part cited undoes the reading.
	memory := IsRAMRequest(name) || modulesStartRe.search(stripIntro(text)) || ddrRe.search(name)
	// "para PC", "de notebook" say where the stick fits, not what is sold.
	noContext := fitsInRe.replaceAll(name, "")
	// "Intel XMP 3.0" and "AMD EXPO" are the overclock profile on the stick
	// itself. Until 09/10/2026 the "intel" here turned 7 legitimate Corsair
	// and G.Skill kits into PC kits.
	noContext = overclockRe.replaceAll(noContext, "")
	if !memory || otherPartRe.search(noContext) {
		return false
	}
	// A second object ("+ Ryzen 5", "e placa mãe") makes it a set again.
	for _, p := range partSplitRe.split(stripGifts(text)) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if k := MainObject(p); k != "" && k != "ram" {
			return false
		}
	}
	return true
}

var (
	kitWordRe = compile(`\b(?:kit|combo|conjunto)\s+(?:com|de|[2-9])\b`)
	notKitRe  = compile(`\b(?:para(?: o| um)?|sem|suporta|compativel com|nao inclui)$`)
)

func kinds(text string) []string {
	var out []string
	for _, p := range partSplitRe.split(text) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, MainObject(p))
		}
	}
	return out
}

// SellsSet tells whether text sells a set of different objects.
func SellsSet(text string) bool {
	if IsStickKit(text) {
		return false
	}
	text = stripGifts(text)
	name := stripIntro(text)
	parts := partSplitRe.split(text)
	ks := kinds(text)
	if len(ks) == 2 && ks[0] == "cpu" && ks[1] == "cooler" {
		return false // owner: a CPU with its cooler is still a CPU
	}
	if setStartRe.search(name) {
		return true
	}
	for _, m := range kitWordRe.findAll(name) {
		before := strings.TrimSpace(string([]rune(name)[:m.Index]))
		if !notKitRe.search(before) {
			return true
		}
	}
	if modulesRe.search(name) && (MainObject(text) == "ram" || modulesStartRe.search(name)) {
		return true
	}
	// The '+' of "240Hz+" is not a sum of products: a set needs objects on
	// both sides. "CPU + 6 núcleos" stays a CPU.
	known := 0
	for _, k := range ks {
		if k != "" {
			known++
		}
	}
	return len(parts) > 1 && known >= 2
}

// registeredRe: RDIMM/LRDIMM is registered server memory and does not fit a
// desktop board. Found on 10/10/2026: "Memória RAM DDR5 ECC RDIMM 16GB"
// approved for the 16GB request. "ECC" alone is not enough: every DDR5
// has on-die ECC and ordinary sellers write it.
var registeredRe = compile(`\b(?:l?r\s*dimm|registrad[ao]|registered|reg\s+ecc|ecc\s+reg)\b`)

func capacityMismatch(product, title string) *Mismatch {
	gb, floor, ok := RequestedGB(product)
	sold, okSold := TotalGB(title)
	if !ok || !okSold {
		return nil // no readable capacity: uncertainty, not rejection
	}
	if sold < gb || (!floor && sold != gb) {
		exp := fmt.Sprintf("%dGB", gb)
		if floor {
			exp += "+"
		}
		return &Mismatch{Expected: exp, Got: fmt.Sprintf("%dGB", sold), Reason: "capacidade total diferente do pedido"}
	}
	// Owner's rule, 10/10/2026: the requested capacity is EACH stick's, exact
	// or as a floor. "Memória ram 16GB DDR5" is one stick of 16, and "16GB
	// (2x8GB)" reaches the total but takes two slots. The owner labeled 151
	// test pairs: 42 kits 2x16 "no" against 11 "yes", the 11 confirmed slips.
	stick, okStick := StickGB(title)
	if _, reqKit := StickGB(product); okStick && stick < gb && !reqKit {
		exp := fmt.Sprintf("pente de %dGB", gb)
		if floor {
			exp += " ou mais"
		}
		got := fmt.Sprintf("pentes de %dGB", stick)
		if sold > 0 {
			got = fmt.Sprintf("%dx%dGB", sold/stick, stick)
		}
		return &Mismatch{Expected: exp, Got: got, Reason: "a capacidade do pedido é por pente; anúncio é kit de pentes menores"}
	}
	return nil
}

func serverMemory(product, title string) *Mismatch {
	p := normalize(product)
	if registeredRe.search(p) || strings.Contains(p, "servidor") {
		return nil
	}
	if registeredRe.search(normalize(title)) {
		return &Mismatch{Expected: "memória de desktop", Got: "RDIMM (servidor)", Reason: "memória registrada não encaixa em desktop"}
	}
	return nil
}

func kindSet(text string) map[string]bool {
	out := map[string]bool{}
	for _, p := range partSplitRe.split(text) {
		if k := MainObject(p); k != "" {
			out[k] = true
		}
	}
	return out
}

func joinSorted(set map[string]bool) string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, " + ")
}

func sameSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

// Mismatch says why a title does not sell what the product asks for.
type Mismatch = rules.Mismatch

// CheckProduct compares the product name with the listing title.
func CheckProduct(product, title string) *Mismatch {
	expected := MainObject(product)
	setAsked := SellsSet(product)
	setSold := SellsSet(title)
	if setSold && !setAsked {
		exp := expected
		if exp == "" {
			exp = product
		}
		return &Mismatch{Expected: exp, Got: "kit/conjunto", Reason: "pedido avulso; anúncio é conjunto"}
	}
	got := MainObject(title)
	if setAsked && !setSold && got != "" {
		return &Mismatch{Expected: "conjunto solicitado", Got: got, Reason: "venda avulsa não atende ao conjunto"}
	}
	if setAsked && setSold {
		asked, sold := kindSet(product), kindSet(title)
		if len(asked) > 1 && len(sold) > 1 && !sameSet(asked, sold) {
			return &Mismatch{Expected: joinSorted(asked), Got: joinSorted(sold), Reason: "conjunto incompleto ou diferente"}
		}
	}
	if expected != "" && got != "" && expected != got {
		return &Mismatch{Expected: expected, Got: got, Reason: "objeto principal diferente do pedido"}
	}
	if IsRAMRequest(product) || IsStickKit(product) {
		if m := capacityMismatch(product, title); m != nil {
			return m
		}
		if m := serverMemory(product, title); m != nil {
			return m
		}
	}
	// The seller's category and missing words prove nothing either way.
	return nil
}
