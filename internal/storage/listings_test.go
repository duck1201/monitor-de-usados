package storage

import (
	"context"
	"testing"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/source"
)

func TestUpsertListingStatusAndDetailKept(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	t1 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	l := source.Listing{Source: "olx", ExternalID: "1", Title: "Memória", URL: "https://x/1", PriceCents: 50000, HasPrice: true,
		Attributes: map[string]string{"marca": "Kingston"}}

	r, err := db.UpsertListing(ctx, l, t1)
	if err != nil || r.Status != ListingNew || !r.FirstSeenAt.Equal(t1) {
		t.Fatalf("first upsert = %+v, %v", r, err)
	}
	r, err = db.UpsertListing(ctx, l, t1.Add(time.Hour))
	if err != nil || r.Status != ListingUnchanged || !r.FirstSeenAt.Equal(t1) {
		t.Fatalf("second upsert = %+v, %v", r, err)
	}

	withDetail := l
	withDetail.Detail = &source.Detail{Description: "pente único", SellerID: "s1"}
	if _, err := db.UpsertListing(ctx, withDetail, t1.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	// A later search page has no detail: the stored one must survive.
	l.PriceCents = 45000
	r, err = db.UpsertListing(ctx, l, t1.Add(3*time.Hour))
	if err != nil || r.Status != ListingPriceChanged || r.PreviousCents != 50000 {
		t.Fatalf("price change = %+v, %v", r, err)
	}
	got, ok, err := db.Listing(ctx, "olx", "1")
	if err != nil || !ok || got.Detail == nil || got.Detail.SellerID != "s1" || got.PriceCents != 45000 || got.Attributes["marca"] != "Kingston" {
		t.Fatalf("stored = %+v (ok=%v, err=%v)", got, ok, err)
	}
}

func TestSearchSeedingIsSetOnce(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if _, ok, err := db.SearchSeededAt(ctx, "p", "olx", "ddr5"); ok || err != nil {
		t.Fatalf("new search seeded: ok=%v err=%v", ok, err)
	}
	t1 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	if err := db.MarkSearchCollected(ctx, "p", "olx", "ddr5", t1); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkSearchCollected(ctx, "p", "olx", "ddr5", t1.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, ok, err := db.SearchSeededAt(ctx, "p", "olx", "ddr5")
	if err != nil || !ok || !got.Equal(t1) {
		t.Fatalf("seeded at %v (ok=%v, err=%v), want %v", got, ok, err, t1)
	}
	// Another product with the same term seeds on its own.
	if _, ok, _ := db.SearchSeededAt(ctx, "q", "olx", "ddr5"); ok {
		t.Fatal("seeding leaked across products")
	}
}
