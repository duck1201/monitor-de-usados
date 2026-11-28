package hardware

import (
	"strings"
	"testing"
)

// Ported from teste_selo_golpe.py: paraphrases of the 6 real scams of the
// 10/10/2026 census and the false positives measured in the collection.

func TestRealScamsSeal(t *testing.T) {
	for _, d := range []string{
		"ENTREGAS apenas via UBER e 99 Moto, mediante a pagamento antecipado durante a etapa do envio",
		"Entrega em mãos ou por motoboy após pagamento via Pix. Fora disso a venda será cancelada",
		"Desconto especial para fechamento direto pelo WhatsApp",
		"Comprando pelo nosso site não tem a taxa do OLX!",
		"Após o contato, envio o link oficial para finalização do pedido",
		"NÃO CONSIGO RESPONDER PELO CHAT DA OLX, chama no zap",
	} {
		s := Scam("Monitor Samsung Odyssey", d)
		if !s.Suspicious || s.Reason() == "" {
			t.Errorf("not sealed: %q", d)
		}
	}
}

func TestPayFirstInAnyOrder(t *testing.T) {
	for _, d := range []string{
		"Entrego pela OLX, mas o pix de 60 reais tem que ser feito antes pra liberar o envio",
		"Para reservar, sinal de 500 reais no pix",
		"O frete de 150 precisa ser pago antes via pix",
		"Eu gero o link e você paga por lá, depois eu despacho",
	} {
		if !Scam("Placa de vídeo", d).Suspicious {
			t.Errorf("not sealed: %q", d)
		}
	}
}

// A seal that fires on "aceito pix" teaches the owner to ignore it.
func TestHonestDoNotSeal(t *testing.T) {
	for _, d := range []string{
		"Aceito pix na retirada, chama no whats pra tirar dúvida 11 99999-0000",
		"Cuidado com golpe: só vendo pela OLX Pay, nada fora da plataforma",
		"Não peço sinal nem pagamento antes da retirada",
		"Pagamento não aceitamos adiantado",
		"Tela com risco leve, vendo barato para peças",
		"Pode testar antes de pagar",
		"Combine sempre antes a forma de pagamento e entrega",
		"Divida o sinal HDMI para duas telas",
		"Taxa de atualização de 165Hz, sem travamentos",
		"Parcelo no cartão pelo link de pagamento, loja com CNPJ e garantia",
		"Todas as placas são testadas quando chegam em nosso depósito antes do anúncio",
	} {
		if s := Scam("Memória DDR5 16GB", d); s.Suspicious {
			t.Errorf("sealed honest %q: %s", d, s.Reason())
		}
	}
}

func TestRefusingOLXPayAloneDoesNotSealButJoinsEvidence(t *testing.T) {
	if Scam("Monitor", "Não faço OLX Pay, só retirada").Suspicious {
		t.Fatal("refusal alone sealed")
	}
	s := Scam("Monitor", "Não faço OLX Pay. Fechamento direto pelo zap")
	if !s.Suspicious || !strings.Contains(s.Reason(), "OLX Pay") {
		t.Fatalf("seal = %+v", s)
	}
}

func TestNoDescriptionDoesNotBreak(t *testing.T) {
	if Scam("Monitor OLED", "").Suspicious {
		t.Fatal("sealed without description")
	}
}
