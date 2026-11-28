// Package config reads config.yaml, the single source of truth in file
// mode. Keys are Portuguese because the file is written by the user.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/duck1201/monitor-de-usados/internal/money"
	"github.com/duck1201/monitor-de-usados/internal/rules"
)

// WebhookEnv overrides discord.webhook, so the secret can stay out of the
// file.
const WebhookEnv = "USADOS_DISCORD_WEBHOOK"

const (
	// DefaultRadar is the radar interval when none is set. The legacy
	// collected every 3 hours and good offers were gone before that
	// (decision 12).
	DefaultRadar = 10 * time.Minute
	// minRadar keeps a typo ("1s") from hammering a source.
	minRadar = time.Minute
)

// Config is the whole file.
type Config struct {
	Database string
	Webhook  string
	Radar    time.Duration
	Products []Product
}

// Product is one thing the owner wants to buy.
type Product struct {
	Name        string
	TargetCents int64 // 0 = no target price
	Region      string
	Radar       time.Duration
	Searches    []string
	Filters     []rules.Filter
	line        int
}

type rawConfig struct {
	Banco   string `yaml:"banco"`
	Discord struct {
		Webhook string `yaml:"webhook"`
	} `yaml:"discord"`
	Radar    string       `yaml:"radar"`
	Produtos []rawProduct `yaml:"produtos"`
}

type rawProduct struct {
	Nome      string         `yaml:"nome"`
	PrecoAlvo string         `yaml:"preco_alvo"`
	Regiao    string         `yaml:"regiao"`
	Radar     string         `yaml:"radar"`
	Buscas    []string       `yaml:"buscas"`
	Filtros   []rules.Filter `yaml:"filtros"`
	line      int
}

func (p *rawProduct) UnmarshalYAML(n *yaml.Node) error {
	type plain rawProduct
	var v plain
	dec := n.Decode
	if err := dec(&v); err != nil {
		return err
	}
	*p = rawProduct(v)
	p.line = n.Line
	return nil
}

// Load reads and validates path. getenv may be nil (os.Getenv).
func Load(path string, getenv func(string) string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("ler configuração: %w", err)
	}
	return Parse(data, getenv)
}

// Parse validates the YAML text.
func Parse(data []byte, getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	var raw rawConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	// An unknown key is a typo that would silently do nothing.
	dec.KnownFields(true)
	if err := dec.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("config.yaml: %w", err)
	}

	var errs []error
	cfg := Config{Database: raw.Banco, Webhook: raw.Discord.Webhook, Radar: DefaultRadar}
	if cfg.Database == "" {
		cfg.Database = "usados.db"
	}
	if env := getenv(WebhookEnv); env != "" {
		cfg.Webhook = env
	}
	switch {
	case cfg.Webhook == "":
		errs = append(errs, fmt.Errorf("discord.webhook: falta a URL do webhook (ou a variável %s)", WebhookEnv))
	case !strings.HasPrefix(cfg.Webhook, "https://"):
		errs = append(errs, errors.New("discord.webhook: a URL precisa começar com https://"))
	}
	if raw.Radar != "" {
		d, err := parseRadar(raw.Radar)
		if err != nil {
			errs = append(errs, fmt.Errorf("radar: %w", err))
		}
		cfg.Radar = d
	}
	if len(raw.Produtos) == 0 {
		errs = append(errs, errors.New("produtos: cadastre ao menos um produto"))
	}

	seen := map[string]int{}
	for _, rp := range raw.Produtos {
		p, perrs := product(rp, cfg.Radar)
		where := fmt.Sprintf("produto na linha %d", rp.line)
		if rp.Nome != "" {
			where = fmt.Sprintf("produto %q (linha %d)", rp.Nome, rp.line)
		}
		for _, e := range perrs {
			errs = append(errs, fmt.Errorf("%s: %w", where, e))
		}
		if prev, dup := seen[strings.ToLower(p.Name)]; dup && p.Name != "" {
			errs = append(errs, fmt.Errorf("%s: nome repetido (já usado na linha %d)", where, prev))
		}
		seen[strings.ToLower(p.Name)] = rp.line
		cfg.Products = append(cfg.Products, p)
	}
	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return cfg, nil
}

func product(rp rawProduct, radar time.Duration) (Product, []error) {
	var errs []error
	p := Product{Name: strings.TrimSpace(rp.Nome), Region: strings.Trim(rp.Regiao, "/ "), Radar: radar, line: rp.line}
	if p.Name == "" {
		errs = append(errs, errors.New("nome: obrigatório"))
	}
	if rp.PrecoAlvo != "" {
		cents, ok := money.ParseBRL(rp.PrecoAlvo)
		if !ok || cents <= 0 {
			errs = append(errs, fmt.Errorf("preco_alvo: %q não é um preço (exemplo: \"R$ 900\")", rp.PrecoAlvo))
		}
		p.TargetCents = cents
	}
	if rp.Radar != "" {
		d, err := parseRadar(rp.Radar)
		if err != nil {
			errs = append(errs, fmt.Errorf("radar: %w", err))
		}
		p.Radar = d
	}
	for _, s := range rp.Buscas {
		if s = strings.TrimSpace(s); s != "" {
			p.Searches = append(p.Searches, s)
		}
	}
	if len(p.Searches) == 0 {
		errs = append(errs, errors.New("buscas: cadastre ao menos um termo"))
	}
	for _, f := range rp.Filtros {
		if err := rules.ValidateFilter(f); err != nil {
			errs = append(errs, fmt.Errorf("filtros: %w", err))
		}
		p.Filters = append(p.Filters, f)
	}
	return p, errs
}

func parseRadar(s string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("%q não é um intervalo (exemplos: 10m, 30m, 1h)", s)
	}
	if d < minRadar {
		return 0, fmt.Errorf("%s é curto demais; o mínimo é %s", d, minRadar)
	}
	return d, nil
}
