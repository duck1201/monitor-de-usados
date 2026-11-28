package textnorm

import "testing"

func TestFold(t *testing.T) {
	cases := map[string]string{
		"Condição":      "condicao",
		"  CONDIÇÃO ":   "condicao",
		"Memória DDR5":  "memoria ddr5",
		"Não troco":     "nao troco",
		"já":            "ja",
		"ﬁbra":          "fibra", // NFKD splits the ligature
		"Taxa de Atual": "taxa de atual",
	}
	for in, want := range cases {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKey(t *testing.T) {
	cases := map[string]string{
		"Tipo de Tela":        "tipo_de_tela",
		"Condição":            "condicao",
		"Taxa de Atualização": "taxa_de_atualizacao",
		"  Marca  ":           "marca",
		"Tamanho (pol.)":      "tamanho_pol",
		"":                    "",
	}
	for in, want := range cases {
		if got := Key(in); got != want {
			t.Errorf("Key(%q) = %q, want %q", in, got, want)
		}
	}
}
