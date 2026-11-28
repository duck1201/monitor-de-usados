package discord

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/duck1201/monitor-de-usados/internal/alert"
	"github.com/duck1201/monitor-de-usados/internal/source"
)

// Discord is the external boundary: a local TLS server stands in for it
// and records what was posted.
type fakeDiscord struct {
	mu       sync.Mutex
	payloads []payload
	failFrom int // 1-based post number that starts failing; 0 = never
}

func (f *fakeDiscord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var p payload
	if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if f.failFrom > 0 && len(f.payloads)+1 >= f.failFrom {
		http.Error(w, "rate limited", http.StatusTooManyRequests)
		return
	}
	f.payloads = append(f.payloads, p)
	w.WriteHeader(http.StatusNoContent)
}

func start(t *testing.T, f *fakeDiscord) *Webhook {
	t.Helper()
	srv := httptest.NewTLSServer(f)
	t.Cleanup(srv.Close)
	w, err := New(srv.URL+"/api/webhooks/1/x", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func sample(i int) alert.Alert {
	return alert.Alert{
		Level:   alert.Provisional,
		Product: alert.Product{Name: "Memória DDR5 32GB"},
		Listing: source.Listing{
			Source: "olx", ExternalID: fmt.Sprint(i), Title: fmt.Sprintf("Memória DDR5 32GB nº %d", i),
			URL: fmt.Sprintf("https://sp.olx.com.br/x/%d", i), PriceCents: 89900, HasPrice: true,
			Municipality: "São Paulo", State: "SP", Images: []string{"https://img.olx.com.br/1.jpg"},
			Professional: source.No,
		},
	}
}

func TestSendBatchesOfTen(t *testing.T) {
	f := &fakeDiscord{}
	w := start(t, f)
	var alerts []alert.Alert
	for i := 0; i < 12; i++ {
		alerts = append(alerts, sample(i))
	}
	n, err := w.Send(context.Background(), alerts)
	if err != nil || n != 12 {
		t.Fatalf("delivered %d, err %v", n, err)
	}
	if len(f.payloads) != 2 || len(f.payloads[0].Embeds) != 10 || len(f.payloads[1].Embeds) != 2 {
		t.Fatalf("posts = %d", len(f.payloads))
	}
	if f.payloads[0].Content != "🔔 **12 oportunidades** — Memória DDR5 32GB" || f.payloads[1].Content != "…continuação" {
		t.Fatalf("headings = %q / %q", f.payloads[0].Content, f.payloads[1].Content)
	}
}

func TestEmbedCarriesTheNumbers(t *testing.T) {
	f := &fakeDiscord{}
	w := start(t, f)
	a := sample(1)
	a.Listing.OldPriceCents = 100000
	if _, err := w.Send(context.Background(), []alert.Alert{a}); err != nil {
		t.Fatal(err)
	}
	e := f.payloads[0].Embeds[0]
	if f.payloads[0].Content != "🔔 **1 oportunidade** — Memória DDR5 32GB" {
		t.Fatalf("heading = %q", f.payloads[0].Content)
	}
	if e.Title != a.Listing.Title || e.URL != a.Listing.URL || e.Thumbnail == nil || e.Color != colorNew {
		t.Fatalf("embed = %+v", e)
	}
	want := map[string]string{
		"Preço":    "**R$ 899,00**",
		"Por quê":  "anúncio novo nos seus filtros",
		"Onde":     "São Paulo - SP",
		"Queda":    "−10% (era R$ 1.000,00)",
		"Vendedor": "pessoa física",
	}
	got := map[string]string{}
	for _, fl := range e.Fields {
		got[fl.Name] = fl.Value
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("field %s = %q, want %q", k, got[k], v)
		}
	}
	if e.Description != "" {
		t.Errorf("clean alert has description %q", e.Description)
	}
}

func TestTargetPartialAndWarnings(t *testing.T) {
	f := &fakeDiscord{}
	w := start(t, f)
	a := sample(1)
	a.Product.TargetCents = 90000
	a.Partial = true
	a.Warnings = []string{"pede pagamento antes: “pix antes do envio”"}
	if _, err := w.Send(context.Background(), []alert.Alert{a}); err != nil {
		t.Fatal(err)
	}
	e := f.payloads[0].Embeds[0]
	if e.Fields[1].Name != "Seu alvo" || e.Fields[1].Value != "R$ 900,00" {
		t.Fatalf("target field = %+v", e.Fields[1])
	}
	// A caveat wins over the target color: it must not look like a clean deal.
	if e.Color != colorWarning || !strings.Contains(e.Description, "incompleto") || !strings.Contains(e.Description, "pix antes do envio") {
		t.Fatalf("embed = %+v", e)
	}
}

func TestLongTitleIsCut(t *testing.T) {
	a := sample(1)
	a.Listing.Title = strings.Repeat("á", 300)
	e := block(a)
	if n := len([]rune(e.Title)); n != maxTitle {
		t.Fatalf("title runes = %d", n)
	}
}

func TestFailureReportsWhatWasDelivered(t *testing.T) {
	f := &fakeDiscord{failFrom: 2}
	w := start(t, f)
	var alerts []alert.Alert
	for i := 0; i < 15; i++ {
		alerts = append(alerts, sample(i))
	}
	n, err := w.Send(context.Background(), alerts)
	if err == nil || n != 10 || !strings.Contains(err.Error(), "429") {
		t.Fatalf("delivered %d, err %v", n, err)
	}
}

func TestWebhookMustBeHTTPS(t *testing.T) {
	if _, err := New("http://discord.com/api/webhooks/1/x", nil); err == nil {
		t.Fatal("plain http accepted")
	}
}

func TestNothingToSendPostsNothing(t *testing.T) {
	f := &fakeDiscord{}
	w := start(t, f)
	if n, err := w.Send(context.Background(), nil); n != 0 || err != nil || len(f.payloads) != 0 {
		t.Fatalf("n=%d err=%v posts=%d", n, err, len(f.payloads))
	}
}
