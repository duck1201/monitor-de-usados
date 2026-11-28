package hardware

import (
	"strings"

	"github.com/duck1201/monitor-de-usados/internal/source"
)

// The scam seal, by rule (legacy selo_golpe.py). A learned scam judge was
// dropped on 10/10/2026: of 4,515 detailed listings, 6 were scams (0.13%),
// all explicit "pay first" or "close outside OLX" phrases. A pattern list
// catches the 6 and says WHY, which is what the owner reads in the alert.
//
// The seal NEVER blocks the alert: a scam that passes marked costs three
// seconds of reading; an offer blocked by a badly written pattern is an
// opportunity nobody would know existed. Owner's rule: scam = take the
// money without delivering. "Aceito pix", WhatsApp for questions, declared
// defects and big shops are NOT scams; refusing OLX Pay without asking for
// payment up front is at most suspicious, so it never seals alone.

var (
	// Pay before receiving, outside the platform. From the real scams:
	// "mediante a pagamento antecipado durante a etapa do envio", "por
	// motoboy após pagamento via Pix". `deposito` only counts followed by
	// shipping: "chegam em nosso depósito antes do anúncio" is a warehouse.
	payFirstRe = compile(`(pagamento\s+(antecipado|adiantado|por\s+fora)` +
		`|(pix|deposito|transferencia|pagamento)\s+(\w+\s+){0,3}(antes\s+d[oa]\s+(envio|entrega|postag|despacho|motoboy)` +
		`|antecipad\w*|adiantad\w*)` +
		`|(entreg\w*|envi\w*|motoboy|despach\w*|post\w*).{0,40}(apos|depois\s+d[oa]|ao\s+receber\s+o)\s+` +
		`(o\s+|a\s+)?(pagamento|pix|deposito|transferencia)(?!\s+(pela|na)\s+(olx|plataforma))` +
		`|(apos|depois\s+d[oa])\s+(o\s+|a\s+)?(pix|deposito|transferencia)\b.{0,40}(motoboy|envi\w*|entreg\w*|despach\w*|post\w*)` +
		`|(paga\w*|pix)\s+(\w+\s+){0,5}(antes|primeiro)\b` +
		// "sinal" alone is also a video signal ("divida o sinal HDMI").
		`|\d+\s*(reais|%)?\s*(de\s+)?sinal\b(?!\s+(hdmi|de\s+video|de\s+wi))` +
		`|sinal\s+(de\s+reserva|(pra|para)\s+(eu\s+)?(reservar|garantir|guardar|segurar)|via\s+pix|no\s+pix)` +
		`|(pix|deposito)\s+(de\s+)?\d+.{0,30}(garantir|reservar|guardar|segurar)` +
		`|(pra|para)\s+garantir.{0,40}(pix|deposito|sinal)` +
		`|(pix|deposito|transferencia).{0,40}(conta|nome)\s+d[aeo]\s+(minha|meu|outra\s+pessoa|terceiro))`)

	// Take the purchase outside OLX, where payment is not protected. "Link de
	// pagamento" alone left on 10/10/2026: 14 of 21 false positives were
	// shops offering card installments by link.
	closeOutsideRe = compile(`(fech\w*\s+(direto\s+)?(pelo|no|via)\s+(whats|zap|wpp|telegram)` +
		`|desconto\s+.{0,40}(whats|zap|wpp|fora\s+da\s+olx|direto\s+comigo)` +
		`|(faco|fica|sai)\s+mais\s+barato.{0,30}(zap|whats|wpp|fora)|(zap|whats|wpp).{0,20}mais\s+barato` +
		`|(comprando|compre|compra)\s+(pelo|no|em)\s+nosso\s+site` +
		`|(mando|envio|passo)\s+(o\s+|um\s+)?link|link\s+(oficial|pra\s+pagar|para\s+pagar|de\s+compra)` +
		`|(pelo|no|via)\s+mercado\s*livre\s+.{0,30}(segur|pag|link)` +
		`|pag\w*\s+(pelo|no|via)\s+(mercado\s*livre|pagseguro|picpay)` +
		`|nao\s+consigo\s+responder\s+(pelo|no|pela|na)\s+(chat|olx)` +
		`|bit\.ly/|encurtador)`)

	// Same sentence: money + "before". Scams write the idea in orders no fixed
	// regex covers; in the transplants, 105 core scam sentences escaped the
	// fixed rules. "taxa" alone is the monitor's refresh rate.
	moneyRe = compile(`\b(pix|deposit[ae]\w*|transfer\w*|sinal|frete|` +
		`taxa\s+de\s+(envio|entrega|frete|liberacao|seguro)|pag[ao]\b|pagar|pague\w*|paga\b)`)
	beforeRe = compile(`\b(antes|reservar|reservado|reserva|segurar|seguro\s+(o|a|pra|para)\b|guardar|travar` +
		`|liberar\s+o\s+envio|(assim\s+que|depois\s+que|quando|se\s+o\s+pix)\s+cai\w*|primeiro)\b`)
	// Honest sentences with the same words: "pode testar antes de pagar",
	// "combine sempre antes a forma de pagamento", "via OLX Pay".
	honestRe = compile(`(test\w*\s+antes|antes\s+de\s+(pagar|realizar|efetuar|fazer)|combin\w*\s+(sempre\s+)?antes` +
		`|antes\s+do\s+anuncio|olx\s*pay|pela\s+olx|pela\s+plataforma|na\s+retirada|na\s+entrega` +
		`|na\s+hora)`)
	// "Entrego pela OLX, MAS o pix de 60 tem que ser feito antes": the
	// caveat cancels the platform mention.
	caveatRe   = compile(`\b(mas|porem|so\s+que|contudo)\b`)
	sentenceRe = compile(`[^.!?\n]+`)
	// "Mercado Pago" alone is a shop's card machine: only the LINK counts.
	externalLinkRe = compile(`(gero|faco|envio|mando|passo)\s+(o\s+|um\s+)?link|pelo\s+link\s+que\s+(eu\s+)?(envio|mando|passo)` +
		`|link\s+(encurtado|externo|do\s+mercado\s*pago)|\b(cutt\.ly|encurt\.\w+|tinyurl)\b`)
	// Weak: alone it is at most suspicious.
	refusesOLXPayRe = compile(`(nao|n)\s+(faco|aceito|utilizamos|uso|trabalho\s+com|vendo\s+pel[ao])\s+(o\s+|a\s+)?olx\s*pay`)
	// "não peço sinal", "evitem golpe: nada fora da plataforma": the honest
	// sentence uses the scam's words, negated. Without this, 3 of 10 honest
	// transplanted sentences sealed.
	negationBeforeRe = compile(`\b(nao|nunca|jamais|sem|evit\w*|nada\s+de|nem)\b[^.!?\n]{0,30}$`)
	// "não consigo responder pelo chat" is the signal itself, not a negation.
	negatedInsideRe = compile(`\b(nao|nunca|jamais|nem)\b(?!\s+consigo\s+responder)`)
)

// firstAffirmed returns the first match not negated before (within 40
// characters) or inside the match.
func firstAffirmed(r re, text string) string {
	runes := []rune(text)
	for _, m := range r.findAll(text) {
		before := string(runes[max(0, m.Index-40):m.Index])
		if !negationBeforeRe.search(before) && !negatedInsideRe.search(m.String()) {
			return m.String()
		}
	}
	return ""
}

// ScamSeal is what the alert shows: whether it seals and the excerpts why.
type ScamSeal struct {
	Suspicious bool
	Evidence   []string
}

// Reason joins the evidence for display.
func (s ScamSeal) Reason() string { return strings.Join(s.Evidence, "; ") }

const (
	payFirst     = "pede pagamento antes"
	closeOutside = "leva a compra para fora da OLX"
)

// Scam evaluates title and description.
func Scam(title, description string) ScamSeal {
	text := strings.ToLower(stripAccents(title + "\n" + description))
	var ev []string
	has := func(prefix string) bool {
		for _, e := range ev {
			if strings.HasPrefix(e, prefix) {
				return true
			}
		}
		return false
	}
	if m := firstAffirmed(payFirstRe, text); m != "" {
		ev = append(ev, payFirst+": “"+strings.TrimSpace(m)+"”")
	}
	if m := firstAffirmed(closeOutsideRe, text); m != "" {
		ev = append(ev, closeOutside+": “"+strings.TrimSpace(m)+"”")
	}
	if !has(payFirst) {
		for _, m := range sentenceRe.findAll(text) {
			s := m.String()
			if moneyRe.search(s) && beforeRe.search(s) && !negatedInsideRe.search(s) &&
				(!honestRe.search(s) || caveatRe.search(s)) {
				ev = append(ev, payFirst+": “"+truncateRunes(strings.TrimSpace(s), 120)+"”")
				break
			}
		}
	}
	if !has(closeOutside) {
		if m := firstAffirmed(externalLinkRe, text); m != "" {
			ev = append(ev, closeOutside+": “"+strings.TrimSpace(m)+"”")
		}
	}
	if m := refusesOLXPayRe.find(text); m != nil && len(ev) > 0 {
		ev = append(ev, "recusa o OLX Pay: “"+strings.TrimSpace(m.String())+"”")
	}
	return ScamSeal{Suspicious: len(ev) > 0, Evidence: ev}
}

// Warnings is the alert caveat for l: the scam seal, read on the title and,
// once the detail page was visited, the description.
func Warnings(l source.Listing) []string {
	desc := ""
	if l.Detail != nil {
		desc = l.Detail.Description
	}
	if s := Scam(l.Title, desc); s.Suspicious {
		return []string{"possível golpe: " + s.Reason()}
	}
	return nil
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
