// Package discord sends alerts to a Discord webhook.
package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/alert"
	"github.com/duck1201/monitor-de-usados/internal/money"
	"github.com/duck1201/monitor-de-usados/internal/notify"
	"github.com/duck1201/monitor-de-usados/internal/source"
)

// Discord limits: at most 10 embeds per message and 256 characters in an
// embed title.
const (
	maxEmbeds     = 10
	maxTitle      = 250
	maxEmbedDesc  = 4000
	defaultTimout = 15 * time.Second
)

// Colors are read before any word, in order of urgency.
const (
	colorTarget  = 0x2ECC71 // green: reached the price you want
	colorNew     = 0x1ABC9C // teal, quieter: worth a look
	colorWarning = 0xE67E22 // orange: incomplete or with a caveat
)

// Webhook is a Discord webhook notifier.
type Webhook struct {
	url    string
	client *http.Client
}

var _ notify.Notifier = (*Webhook)(nil)

// New validates the URL. client may be nil.
func New(url string, client *http.Client) (*Webhook, error) {
	if !strings.HasPrefix(url, "https://") {
		return nil, errors.New("a URL do webhook do Discord precisa começar com https://")
	}
	if client == nil {
		client = &http.Client{Timeout: defaultTimout}
	}
	return &Webhook{url: url, client: client}, nil
}

// Send posts alerts in batches of 10 and stops at the first failure.
func (w *Webhook) Send(ctx context.Context, alerts []alert.Alert) (int, error) {
	delivered := 0
	for start := 0; start < len(alerts); start += maxEmbeds {
		batch := alerts[start:min(start+maxEmbeds, len(alerts))]
		if err := w.post(ctx, message(alerts, start, batch)); err != nil {
			return delivered, err
		}
		delivered += len(batch)
	}
	return delivered, nil
}

func (w *Webhook) post(ctx context.Context, msg payload) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.client.Do(req)
	if err != nil {
		return fmt.Errorf("não consegui falar com o Discord: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		text, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return fmt.Errorf("o Discord recusou (HTTP %d): %s", resp.StatusCode, text)
	}
	return nil
}

type payload struct {
	Content string  `json:"content"`
	Embeds  []embed `json:"embeds"`
}

type embed struct {
	Title       string  `json:"title"`
	URL         string  `json:"url,omitempty"`
	Color       int     `json:"color"`
	Description string  `json:"description,omitempty"`
	Fields      []field `json:"fields"`
	Footer      *footer `json:"footer,omitempty"`
	Thumbnail   *image  `json:"thumbnail,omitempty"`
}

type field struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type footer struct {
	Text string `json:"text"`
}

type image struct {
	URL string `json:"url"`
}

// message builds the webhook payload for batch, which starts at index start
// of all.
func message(all []alert.Alert, start int, batch []alert.Alert) payload {
	p := payload{Content: heading(all, start)}
	for _, a := range batch {
		p.Embeds = append(p.Embeds, block(a))
	}
	return p
}

func heading(all []alert.Alert, start int) string {
	if start > 0 {
		return "…continuação"
	}
	word := "oportunidades"
	if len(all) == 1 {
		word = "oportunidade"
	}
	names := map[string]bool{}
	for _, a := range all {
		names[a.Product.Name] = true
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	return fmt.Sprintf("🔔 **%d %s** — %s", len(all), word, strings.Join(sorted, ", "))
}

func block(a alert.Alert) embed {
	l := a.Listing
	e := embed{
		Title: truncate(l.Title, maxTitle),
		URL:   l.URL,
		Color: color(a),
		Fields: []field{
			{Name: "Preço", Value: "**" + money.FormatBRL(l.PriceCents) + "**", Inline: true},
			targetField(a),
			{Name: "Onde", Value: place(l), Inline: true},
		},
		Footer: &footer{Text: footerText(a)},
	}
	if drop := dropField(a); drop != nil {
		e.Fields = append(e.Fields, *drop)
	}
	switch l.Professional {
	case source.Yes:
		e.Fields = append(e.Fields, field{Name: "Vendedor", Value: "loja", Inline: true})
	case source.No:
		e.Fields = append(e.Fields, field{Name: "Vendedor", Value: "pessoa física", Inline: true})
	}
	var lines []string
	if a.Partial {
		lines = append(lines, "⚠️ **Alerta incompleto:** não consegui abrir a página do anúncio; os dados vêm da busca.")
	}
	for _, w := range a.Warnings {
		lines = append(lines, "⚠️ "+w)
	}
	if len(lines) > 0 {
		e.Description = truncate(strings.Join(lines, "\n"), maxEmbedDesc)
	}
	if len(l.Images) > 0 {
		e.Thumbnail = &image{URL: l.Images[0]}
	}
	return e
}

// targetField shows the price the owner asked for or, without one, why it
// fired: a "Seu alvo" field saying "sem preço" next to "Preço" reads as if
// the LISTING had no price.
func targetField(a alert.Alert) field {
	if a.Product.TargetCents > 0 {
		return field{Name: "Seu alvo", Value: money.FormatBRL(a.Product.TargetCents), Inline: true}
	}
	return field{Name: "Por quê", Value: "anúncio novo nos seus filtros", Inline: true}
}

func dropField(a alert.Alert) *field {
	l := a.Listing
	was := l.OldPriceCents
	if a.PreviousCents > was {
		was = a.PreviousCents
	}
	if was <= l.PriceCents {
		return nil
	}
	pct := (was - l.PriceCents) * 100 / was
	if pct <= 0 {
		return nil
	}
	return &field{Name: "Queda", Value: fmt.Sprintf("−%d%% (era %s)", pct, money.FormatBRL(was)), Inline: true}
}

func footerText(a alert.Alert) string {
	if a.Product.TargetCents > 0 {
		return "até o seu preço-alvo"
	}
	return "anúncio novo que passou nos filtros (critério provisório, sem fórmula de preço)"
}

func color(a alert.Alert) int {
	switch {
	case a.Partial || len(a.Warnings) > 0:
		return colorWarning
	case a.Product.TargetCents > 0:
		return colorTarget
	default:
		return colorNew
	}
}

func place(l source.Listing) string {
	switch {
	case l.Municipality != "" && l.State != "":
		return l.Municipality + " - " + l.State
	case l.Municipality != "":
		return l.Municipality
	case l.State != "":
		return l.State
	default:
		return "—"
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
