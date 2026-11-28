// Package alert decides what becomes an alert. It sends nothing: the split
// keeps the anti-spam rules testable, and they are the difference between a
// tool used for years and one muted in the second week.
//
// The disciplines, ported from the legacy (regras_alerta.py):
//
//  1. Alert on the transition, not the state: the criterion is "not alerted
//     yet", which only happens once.
//  2. One alert per (listing, product, level), re-alerted only after a
//     price drop of RealertMinDrop, or an undecided seller fills the inbox.
//     A republication (same seller, same product, within RepublishDays)
//     counts as the same listing, including copies in the same round (on
//     01/10/2026 three copies of one stick went out together). A seller
//     without id is not recognizable, so it alerts.
//  3. Nothing while seeding: on a search's first collection every cheap
//     listing looks new, and the whole collection would fire at once.
//
// Only alerts that were actually delivered are recorded, so a Discord
// outage leaves them pending for the next round instead of losing them.
package alert

import (
	"context"
	"sort"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/source"
	"github.com/duck1201/monitor-de-usados/internal/storage"
)

// Level is why a listing alerts.
type Level string

// Provisional is the stage-1 criterion (decision 25 in docs/decisoes.md),
// replaced by the good-deal formula in stage 2: the listing passed the
// filters and product rules and, when the product has a target price, is
// at or below it. Without a target only listings that appeared after the
// search was seeded qualify, since every seeded listing would otherwise
// pass at once.
const Provisional Level = "provisorio"

const (
	// RealertMinDrop is how far below the last alerted price a listing must
	// fall to alert again. Without it, R$ 50 swings become notifications.
	RealertMinDrop = 0.10
	// RepublishDays is the window in which another listing of the same seller
	// in the same product is a republication. The 7 repeated alerts of
	// 03/10/2026 fit in 8 days.
	RepublishDays = 14
)

// Product is what the alert needs to know about the product.
type Product struct {
	Name        string
	TargetCents int64 // 0 when the owner set no target
}

// Candidate is a listing that passed the product's filters and rules.
type Candidate struct {
	Product Product
	Listing source.Listing
	// Seeding: the search that found it is on its first collection.
	Seeding bool
	// AfterSeeding: the listing first appeared after its search was seeded.
	// It stays true until the listing alerts, so a failed send is retried.
	AfterSeeding bool
	// Partial: the detail page failed; the alert goes out with the search
	// data, marked incomplete.
	Partial bool
	// Warnings are shown in the alert and never block it (scam seal, …).
	Warnings []string
}

// Alert is a decided alert, ready for a notifier.
type Alert struct {
	Level    Level
	Product  Product
	Listing  source.Listing
	Partial  bool
	Warnings []string
	// PreviousCents is the price of the last alert when this is a re-alert.
	PreviousCents int64
}

// Store is the persistence alert needs; *storage.DB implements it.
type Store interface {
	LastAlert(ctx context.Context, source, externalID, product, level string) (storage.SentAlert, bool, error)
	LastSellerAlert(ctx context.Context, product, level, sellerID string, since time.Time) (storage.SentAlert, bool, error)
	RecordAlert(ctx context.Context, a storage.SentAlert) error
}

// Decider applies the disciplines.
type Decider struct {
	Store Store
	Now   func() time.Time
}

func (d Decider) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func sellerID(l source.Listing) string {
	if l.Detail == nil {
		return ""
	}
	return l.Detail.SellerID
}

// Select returns the alerts to send now.
func (d Decider) Select(ctx context.Context, cands []Candidate) ([]Alert, error) {
	// Cheapest first: in a round with several copies, the cheapest goes out.
	sorted := append([]Candidate(nil), cands...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Listing.PriceCents < sorted[j].Listing.PriceCents
	})
	since := d.now().AddDate(0, 0, -RepublishDays)
	type sellerKey struct{ product, seller string }
	roundSellers := map[sellerKey]bool{}

	var out []Alert
	for _, c := range sorted {
		l := c.Listing
		if c.Seeding || !l.HasPrice {
			continue
		}
		if c.Product.TargetCents > 0 && l.PriceCents > c.Product.TargetCents {
			continue
		}
		last, alerted, err := d.Store.LastAlert(ctx, l.Source, l.ExternalID, c.Product.Name, string(Provisional))
		if err != nil {
			return nil, err
		}
		// Without a target, a seeded listing only comes back as a re-alert.
		if c.Product.TargetCents == 0 && !c.AfterSeeding && !alerted {
			continue
		}
		if alerted && !dropped(l.PriceCents, last.PriceCents) {
			continue
		}
		if s := sellerID(l); s != "" {
			key := sellerKey{c.Product.Name, s}
			if roundSellers[key] {
				continue
			}
			prev, ok, err := d.Store.LastSellerAlert(ctx, c.Product.Name, string(Provisional), s, since)
			if err != nil {
				return nil, err
			}
			if ok && prev.ExternalID != l.ExternalID && !dropped(l.PriceCents, prev.PriceCents) {
				continue
			}
			roundSellers[key] = true
		}
		a := Alert{Level: Provisional, Product: c.Product, Listing: l, Partial: c.Partial, Warnings: c.Warnings}
		if alerted {
			a.PreviousCents = last.PriceCents
		}
		out = append(out, a)
	}
	return out, nil
}

func dropped(price, previous int64) bool {
	if previous <= 0 {
		return false
	}
	return float64(price) <= float64(previous)*(1-RealertMinDrop)
}

// Record stores delivered alerts so they never repeat.
func (d Decider) Record(ctx context.Context, delivered []Alert) error {
	now := d.now()
	for _, a := range delivered {
		err := d.Store.RecordAlert(ctx, storage.SentAlert{
			Source: a.Listing.Source, ExternalID: a.Listing.ExternalID, Product: a.Product.Name,
			Level: string(a.Level), PriceCents: a.Listing.PriceCents, SellerID: sellerID(a.Listing), SentAt: now,
		})
		if err != nil {
			return err
		}
	}
	return nil
}
