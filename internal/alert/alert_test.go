package alert

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/source"
	"github.com/duck1201/monitor-de-usados/internal/storage"
)

// Every test runs against a real SQLite file: dedup lives in the database.

var t0 = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

type env struct {
	t   *testing.T
	db  *storage.DB
	now time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := storage.Open(context.Background(), filepath.Join(t.TempDir(), "usados.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &env{t: t, db: db, now: t0}
}

func (e *env) decider() Decider { return Decider{Store: e.db, Now: func() time.Time { return e.now }} }

// round selects and records everything selected, as a successful send would.
func (e *env) round(cands ...Candidate) []Alert {
	e.t.Helper()
	ctx := context.Background()
	got, err := e.decider().Select(ctx, cands)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := e.decider().Record(ctx, got); err != nil {
		e.t.Fatal(err)
	}
	return got
}

func ad(id string, price int64, seller string) source.Listing {
	l := source.Listing{Source: "olx", ExternalID: id, Title: "Memória DDR5 " + id, URL: "https://x/" + id, PriceCents: price, HasPrice: true}
	if seller != "" {
		l.Detail = &source.Detail{SellerID: seller}
	}
	return l
}

var ram = Product{Name: "Memória DDR5 32GB"}

func ids(alerts []Alert) []string {
	var out []string
	for _, a := range alerts {
		out = append(out, a.Listing.ExternalID)
	}
	return out
}

func expect(t *testing.T, got []Alert, want ...string) {
	t.Helper()
	g := ids(got)
	if len(g) != len(want) {
		t.Fatalf("alerts = %v, want %v", g, want)
	}
	for i := range want {
		if g[i] != want[i] {
			t.Fatalf("alerts = %v, want %v", g, want)
		}
	}
}

func TestSeedingNeverAlerts(t *testing.T) {
	e := newEnv(t)
	expect(t, e.round(Candidate{Product: ram, Listing: ad("1", 50000, ""), Seeding: true, AfterSeeding: true}))
}

func TestNewListingAlertsOnce(t *testing.T) {
	e := newEnv(t)
	c := Candidate{Product: ram, Listing: ad("1", 50000, ""), AfterSeeding: true}
	expect(t, e.round(c), "1")
	expect(t, e.round(c))
}

func TestRealertOnlyAfterTenPercentDrop(t *testing.T) {
	e := newEnv(t)
	expect(t, e.round(Candidate{Product: ram, Listing: ad("1", 100000, ""), AfterSeeding: true}), "1")
	// 5% lower: an undecided seller, not news.
	expect(t, e.round(Candidate{Product: ram, Listing: ad("1", 95000, "")}))
	got := e.round(Candidate{Product: ram, Listing: ad("1", 90000, "")})
	expect(t, got, "1")
	if got[0].PreviousCents != 100000 {
		t.Fatalf("previous = %d, want the last alerted price", got[0].PreviousCents)
	}
	// The reference is now the re-alerted price.
	expect(t, e.round(Candidate{Product: ram, Listing: ad("1", 85000, "")}))
}

func TestSeededListingWithoutTargetDoesNotAlert(t *testing.T) {
	// Stored by the seeding, never alerted: without a target, alerting it now
	// would flood the inbox with the whole collection.
	e := newEnv(t)
	expect(t, e.round(Candidate{Product: ram, Listing: ad("1", 50000, "")}))
}

func TestTargetPrice(t *testing.T) {
	e := newEnv(t)
	p := Product{Name: "Memória DDR5 32GB", TargetCents: 60000}
	// Above the target: nothing, new or not.
	expect(t, e.round(Candidate{Product: p, Listing: ad("1", 60001, ""), AfterSeeding: true}))
	// An old listing crossing down to the target is the transition to alert.
	expect(t, e.round(Candidate{Product: p, Listing: ad("1", 60000, "")}), "1")
	expect(t, e.round(Candidate{Product: p, Listing: ad("1", 59000, "")}))
}

func TestNoPriceNeverAlerts(t *testing.T) {
	e := newEnv(t)
	l := ad("1", 0, "")
	l.HasPrice = false
	expect(t, e.round(Candidate{Product: ram, Listing: l, AfterSeeding: true}))
}

func TestRepublicationBySameSeller(t *testing.T) {
	e := newEnv(t)
	expect(t, e.round(Candidate{Product: ram, Listing: ad("1", 100000, "s1"), AfterSeeding: true}), "1")
	e.now = t0.Add(48 * time.Hour)
	// Same seller, new listing id, same price: a republication.
	expect(t, e.round(Candidate{Product: ram, Listing: ad("2", 100000, "s1"), AfterSeeding: true}))
	// ...unless it dropped enough.
	expect(t, e.round(Candidate{Product: ram, Listing: ad("3", 90000, "s1"), AfterSeeding: true}), "3")
	// Another product is another interest.
	other := Product{Name: "Memória DDR5 16GB"}
	expect(t, e.round(Candidate{Product: other, Listing: ad("4", 100000, "s1"), AfterSeeding: true}), "4")
}

func TestRepublicationWindowExpires(t *testing.T) {
	e := newEnv(t)
	expect(t, e.round(Candidate{Product: ram, Listing: ad("1", 100000, "s1"), AfterSeeding: true}), "1")
	e.now = t0.AddDate(0, 0, RepublishDays+1)
	expect(t, e.round(Candidate{Product: ram, Listing: ad("2", 100000, "s1"), AfterSeeding: true}), "2")
}

func TestCopiesInTheSameRoundAlertOnceCheapestFirst(t *testing.T) {
	e := newEnv(t)
	got := e.round(
		Candidate{Product: ram, Listing: ad("a", 120000, "s1"), AfterSeeding: true},
		Candidate{Product: ram, Listing: ad("b", 100000, "s1"), AfterSeeding: true},
		Candidate{Product: ram, Listing: ad("c", 110000, "s1"), AfterSeeding: true},
	)
	expect(t, got, "b")
}

func TestSellerWithoutIDAlwaysAlerts(t *testing.T) {
	e := newEnv(t)
	got := e.round(
		Candidate{Product: ram, Listing: ad("a", 100000, ""), AfterSeeding: true},
		Candidate{Product: ram, Listing: ad("b", 100000, ""), AfterSeeding: true},
	)
	expect(t, got, "a", "b")
}

func TestUndeliveredAlertStaysPending(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	cands := []Candidate{
		{Product: ram, Listing: ad("1", 100000, ""), AfterSeeding: true},
		{Product: ram, Listing: ad("2", 110000, ""), AfterSeeding: true},
	}
	got, err := e.decider().Select(ctx, cands)
	if err != nil {
		t.Fatal(err)
	}
	// The notifier delivered only the first before failing.
	if err := e.decider().Record(ctx, got[:1]); err != nil {
		t.Fatal(err)
	}
	// Next round the second is still pending: it still appeared after the
	// seeding and was never recorded as sent.
	again, err := e.decider().Select(ctx, cands)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, again, "2")
}

func TestPartialAndWarningsReachTheAlert(t *testing.T) {
	e := newEnv(t)
	got := e.round(Candidate{Product: ram, Listing: ad("1", 1, ""), AfterSeeding: true, Partial: true, Warnings: []string{"pede pagamento antes"}})
	if len(got) != 1 || !got[0].Partial || len(got[0].Warnings) != 1 {
		t.Fatalf("alerts = %+v", got)
	}
}
