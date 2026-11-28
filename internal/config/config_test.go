package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func noEnv(string) string { return "" }

func TestExampleConfigIsValid(t *testing.T) {
	// The example in the repository root is what new users copy: it must load.
	cfg, err := Load(filepath.Join("..", "..", "config.example.yaml"), func(k string) string {
		if k == WebhookEnv {
			return "https://discord.com/api/webhooks/0/exemplo"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Products) == 0 || cfg.Radar != DefaultRadar {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestParseFullProduct(t *testing.T) {
	yml := `
banco: dados/usados.db
discord:
  webhook: https://discord.com/api/webhooks/1/abc
radar: 15m
produtos:
  - nome: Memória DDR5 32GB+ 6000MHz+
    preco_alvo: R$ 900
    regiao: /estado-sp/
    radar: 30m
    buscas: [memoria ddr5 32gb, " ddr5 2x16 "]
    filtros:
      - {campo: mhz, operador: ">=", valor: "6000"}
  - nome: Monitor OLED
    buscas: [monitor oled]
`
	cfg, err := Parse([]byte(yml), noEnv)
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Products[0]
	if cfg.Database != "dados/usados.db" || cfg.Radar != 15*time.Minute {
		t.Fatalf("cfg = %+v", cfg)
	}
	if p.TargetCents != 90000 || p.Region != "estado-sp" || p.Radar != 30*time.Minute ||
		len(p.Searches) != 2 || p.Searches[1] != "ddr5 2x16" || p.Filters[0].Field != "mhz" || p.Filters[0].Op != ">=" {
		t.Fatalf("product = %+v", p)
	}
	// Without its own radar, a product inherits the global one.
	if cfg.Products[1].Radar != 15*time.Minute || cfg.Products[1].TargetCents != 0 {
		t.Fatalf("second = %+v", cfg.Products[1])
	}
}

func TestWebhookFromEnvironment(t *testing.T) {
	yml := "produtos:\n  - nome: X\n    buscas: [x]\n"
	if _, err := Parse([]byte(yml), noEnv); err == nil || !strings.Contains(err.Error(), WebhookEnv) {
		t.Fatalf("missing webhook: %v", err)
	}
	cfg, err := Parse([]byte(yml), func(string) string { return "https://discord.com/api/webhooks/2/env" })
	if err != nil || cfg.Webhook != "https://discord.com/api/webhooks/2/env" || cfg.Database != "usados.db" {
		t.Fatalf("cfg = %+v, %v", cfg, err)
	}
}

func TestValidationNamesFieldAndLine(t *testing.T) {
	yml := `discord:
  webhook: http://inseguro
radar: 5s
produtos:
  - nome: Memória
    preco_alvo: barato
    buscas: []
    filtros:
      - {campo: hz, operador: parecido, valor: "1"}
  - nome: memória
    buscas: [x]
`
	_, err := Parse([]byte(yml), noEnv)
	if err == nil {
		t.Fatal("invalid config accepted")
	}
	msg := err.Error()
	for _, want := range []string{
		"https://", "radar", `produto "Memória" (linha 5)`, "preco_alvo", "buscas",
		`operador "parecido"`, "nome repetido (já usado na linha 5)",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error lacks %q:\n%s", want, msg)
		}
	}
}

func TestUnknownKeyIsAnError(t *testing.T) {
	yml := "discord: {webhook: https://d/x}\nprodutos:\n  - nome: X\n    busca: [x]\n"
	if _, err := Parse([]byte(yml), noEnv); err == nil || !strings.Contains(err.Error(), "busca") {
		t.Fatalf("typo key accepted: %v", err)
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "nao-existe.yaml"), noEnv)
	if err == nil || !os.IsNotExist(unwrapAll(err)) {
		t.Fatalf("err = %v", err)
	}
}

func unwrapAll(err error) error {
	for {
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return err
		}
		err = u.Unwrap()
	}
}
