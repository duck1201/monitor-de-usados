package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/alert"
	"github.com/duck1201/monitor-de-usados/internal/config"
	"github.com/duck1201/monitor-de-usados/internal/crawler"
	"github.com/duck1201/monitor-de-usados/internal/domain/hardware"
	"github.com/duck1201/monitor-de-usados/internal/notify/discord"
	"github.com/duck1201/monitor-de-usados/internal/rules"
	"github.com/duck1201/monitor-de-usados/internal/source/olx"
	"github.com/duck1201/monitor-de-usados/internal/storage"
)

// End to end over one radar round: real SQLite, the real OLX parser, the
// real hardware rules and the real Discord webhook client. Only the two
// external boundaries are fake: OLX's network (a Fetcher serving pages) and
// Discord (a local TLS server).

type fakeOLX struct {
	t      *testing.T
	mu     sync.Mutex
	search map[string][]rawAd // term → ads on the first page
	block  map[string]bool    // terms answered with 403
	detail error              // when set, every detail visit fails
}

type rawAd struct {
	id    int
	title string
	price string
}

func (f *fakeOLX) Fetch(_ context.Context, u string) (*crawler.Page, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.HasPrefix(u, "https://www.olx.com.br/") {
		for term, ads := range f.search {
			want, _ := olx.SearchURL(term, "", 1)
			if u != want {
				continue
			}
			if f.block[term] {
				return nil, &crawler.BlockedError{Host: "www.olx.com.br", Status: 403}
			}
			return &crawler.Page{URL: u, Status: 200, Body: searchPage(f.t, ads)}, nil
		}
		f.t.Fatalf("unexpected search url %s", u)
	}
	if f.detail != nil {
		return nil, f.detail
	}
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pages", "olx_detalhe_2026-11.html"))
	if err != nil {
		f.t.Fatal(err)
	}
	return &crawler.Page{URL: u, Status: 200, Body: body}, nil
}

// searchPage renders ads in the OLX search format (the format itself is
// covered against real pages in internal/source/olx).
func searchPage(t *testing.T, ads []rawAd) []byte {
	t.Helper()
	var list []map[string]any
	for _, a := range ads {
		list = append(list, map[string]any{
			"listId": a.id, "subject": a.title, "priceValue": a.price,
			"url":             fmt.Sprintf("https://sp.olx.com.br/sao-paulo-e-regiao/informatica/memoria-ram/x-%d", a.id),
			"date":            1795835952,
			"professionalAd":  false,
			"locationDetails": map[string]any{"municipality": "São Paulo", "uf": "SP"},
		})
	}
	inner, err := json.Marshal(map[string]any{"ads": list})
	if err != nil {
		t.Fatal(err)
	}
	chunk, _ := json.Marshal(string(inner))
	return []byte(`<html><script>self.__next_f.push([1,` + string(chunk) + `])</script></html>`)
}

type fakeDiscord struct {
	mu     sync.Mutex
	titles [][]string // per post, embed titles
	descs  []string
}

func (d *fakeDiscord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Embeds []struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		} `json:"embeds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var ts []string
	for _, e := range p.Embeds {
		ts = append(ts, e.Title)
		d.descs = append(d.descs, e.Description)
	}
	d.titles = append(d.titles, ts)
	w.WriteHeader(http.StatusNoContent)
}

func (d *fakeDiscord) posts() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.titles)
}

type rig struct {
	sched *Scheduler
	olx   *fakeOLX
	hook  *fakeDiscord
	clock *time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	db, err := storage.Open(context.Background(), filepath.Join(t.TempDir(), "usados.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	hook := &fakeDiscord{}
	srv := httptest.NewTLSServer(hook)
	t.Cleanup(srv.Close)
	w, err := discord.New(srv.URL+"/api/webhooks/1/x", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeOLX{t: t, search: map[string][]rawAd{}, block: map[string]bool{}}
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	r := &rig{olx: f, hook: hook, clock: &now}
	r.sched = &Scheduler{
		Source: olx.Name, Reader: olx.New(f), Store: db, Notifier: w,
		Evaluator: rules.Evaluator{Domain: hardware.Domain{}}, Warnings: hardware.Warnings,
		Now: func() time.Time { return *r.clock },
	}
	return r
}

func (r *rig) round(t *testing.T, p config.Product) Report {
	t.Helper()
	*r.clock = r.clock.Add(10 * time.Minute)
	return r.sched.RunProduct(context.Background(), p)
}

var ram = config.Product{Name: "Memória ram 16GB DDR5", Searches: []string{"memoria ddr5"}}

var (
	adA = rawAd{1001, "Memória RAM Kingston Fury Beast 16GB DDR5 5600MHz", "R$ 450"}
	adB = rawAd{1002, "Memória Samsung 16gb Ddr5 4800mhz - Pc - M323r2ga3bb0 - Nova (Usado)", "R$ 380"}
	adC = rawAd{1003, "Memória DDR5 16GB ECC 5600MHz", "R$ 400"}
	// Real title the product rules reject for a 16GB request (two sticks of 8).
	kit = rawAd{1004, "Memória RAM 16GB (2x8GB) Kingston FURY Beast DDR5 5200MHz", "R$ 300"}
)

func TestSeedThenAlertNewThenNoRepeat(t *testing.T) {
	r := newRig(t)
	r.olx.search["memoria ddr5"] = []rawAd{adA, adB}
	rep := r.round(t, ram)
	if rep.Seen != 2 || rep.Alerted != 0 || r.hook.posts() != 0 || len(rep.Failures) != 0 {
		t.Fatalf("seeding round = %+v, posts %d", rep, r.hook.posts())
	}

	r.olx.search["memoria ddr5"] = []rawAd{adC, kit, adA, adB}
	rep = r.round(t, ram)
	if rep.Alerted != 1 || rep.Delivered != 1 || len(rep.Failures) != 0 {
		t.Fatalf("second round = %+v", rep)
	}
	if got := r.hook.titles[0]; len(got) != 1 || got[0] != adC.title {
		t.Fatalf("alerted %v, want only the new listing that passes the rules", got)
	}

	rep = r.round(t, ram)
	if rep.Alerted != 0 || r.hook.posts() != 1 {
		t.Fatalf("third round = %+v, posts %d", rep, r.hook.posts())
	}
}

func TestDetailFailureSendsIncompleteAlert(t *testing.T) {
	r := newRig(t)
	r.olx.search["memoria ddr5"] = []rawAd{adA}
	r.round(t, ram)
	r.olx.search["memoria ddr5"] = []rawAd{adC, adA}
	r.olx.detail = &crawler.BlockedError{Host: "sp.olx.com.br", Status: 403}
	rep := r.round(t, ram)
	if rep.Delivered != 1 || !strings.Contains(r.hook.descs[0], "incompleto") {
		t.Fatalf("report %+v, description %q", rep, r.hook.descs)
	}
}

func TestBlockedSearchDoesNotStopTheOthers(t *testing.T) {
	r := newRig(t)
	p := config.Product{Name: ram.Name, Searches: []string{"bloqueada", "memoria ddr5"}}
	r.olx.search["bloqueada"] = nil
	r.olx.block["bloqueada"] = true
	r.olx.search["memoria ddr5"] = []rawAd{adA}
	rep := r.round(t, p)
	if rep.Seen != 1 || len(rep.Failures) != 1 || !errors.Is(rep.Failures[0], crawler.ErrBlocked) {
		t.Fatalf("report = %+v", rep)
	}
}

func TestTargetPriceAlertsSeededListingCrossingDown(t *testing.T) {
	r := newRig(t)
	p := ram
	p.TargetCents = 40000
	r.olx.search["memoria ddr5"] = []rawAd{adA}
	r.round(t, p)
	cheaper := adA
	cheaper.price = "R$ 399"
	r.olx.search["memoria ddr5"] = []rawAd{cheaper}
	if rep := r.round(t, p); rep.Delivered != 1 {
		t.Fatalf("report = %+v", rep)
	}
}

func TestFailedSendStaysPending(t *testing.T) {
	r := newRig(t)
	r.olx.search["memoria ddr5"] = []rawAd{adA}
	r.round(t, ram)
	r.olx.search["memoria ddr5"] = []rawAd{adC, adA}
	good := r.sched.Notifier
	r.sched.Notifier = failingNotifier{}
	if rep := r.round(t, ram); rep.Delivered != 0 || len(rep.Failures) != 1 {
		t.Fatalf("failing round = %+v", rep)
	}
	r.sched.Notifier = good
	if rep := r.round(t, ram); rep.Delivered != 1 {
		t.Fatalf("retry round = %+v", rep)
	}
}

type failingNotifier struct{}

func (failingNotifier) Send(context.Context, []alert.Alert) (int, error) {
	return 0, errors.New("Discord fora do ar")
}
