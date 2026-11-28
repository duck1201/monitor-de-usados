package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/source"
)

// ListingStatus says what an upsert changed.
type ListingStatus int

// Upsert outcomes.
const (
	ListingNew ListingStatus = iota + 1
	ListingPriceChanged
	ListingUnchanged
)

// UpsertResult describes a stored listing after an upsert.
type UpsertResult struct {
	Status      ListingStatus
	FirstSeenAt time.Time
	// PreviousCents is the stored price before this upsert (0 if none).
	PreviousCents int64
}

// UpsertListing inserts or refreshes l, keyed by (source, external id). A
// stored detail is kept when l comes from a search page without one.
func (d *DB) UpsertListing(ctx context.Context, l source.Listing, now time.Time) (UpsertResult, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return UpsertResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var (
		firstSeen string
		price     sql.NullInt64
		data      string
	)
	err = tx.QueryRowContext(ctx,
		`SELECT first_seen_at, price_cents, data FROM listing WHERE source = ? AND external_id = ?`,
		l.Source, l.ExternalID).Scan(&firstSeen, &price, &data)
	found := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return UpsertResult{}, fmt.Errorf("ler anúncio %s/%s: %w", l.Source, l.ExternalID, err)
	}

	res := UpsertResult{Status: ListingNew, FirstSeenAt: now.UTC().Truncate(time.Second)}
	if found {
		if res.FirstSeenAt, err = parseTime(firstSeen); err != nil {
			return UpsertResult{}, err
		}
		res.PreviousCents = price.Int64
		res.Status = ListingUnchanged
		if price.Valid != l.HasPrice || price.Int64 != l.PriceCents {
			res.Status = ListingPriceChanged
		}
		if l.Detail == nil {
			var stored source.Listing
			if json.Unmarshal([]byte(data), &stored) == nil {
				l.Detail = stored.Detail
			}
		}
	}

	blob, err := json.Marshal(l)
	if err != nil {
		return UpsertResult{}, err
	}
	var priceArg, sellerArg any
	if l.HasPrice {
		priceArg = l.PriceCents
	}
	if l.Detail != nil && l.Detail.SellerID != "" {
		sellerArg = l.Detail.SellerID
	}
	ts := FormatTime(now)
	_, err = tx.ExecContext(ctx,
		`INSERT INTO listing (source, external_id, title, url, price_cents, seller_id, data, first_seen_at, last_seen_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (source, external_id) DO UPDATE SET
		   title = excluded.title, url = excluded.url, price_cents = excluded.price_cents,
		   seller_id = COALESCE(excluded.seller_id, listing.seller_id),
		   data = excluded.data, last_seen_at = excluded.last_seen_at, gone_at = NULL`,
		l.Source, l.ExternalID, l.Title, l.URL, priceArg, sellerArg, string(blob), ts, ts)
	if err != nil {
		return UpsertResult{}, fmt.Errorf("gravar anúncio %s/%s: %w", l.Source, l.ExternalID, err)
	}
	return res, tx.Commit()
}

// Listing returns the stored listing with its detail, if any.
func (d *DB) Listing(ctx context.Context, src, externalID string) (source.Listing, bool, error) {
	var data string
	err := d.sql.QueryRowContext(ctx,
		`SELECT data FROM listing WHERE source = ? AND external_id = ?`, src, externalID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return source.Listing{}, false, nil
	}
	if err != nil {
		return source.Listing{}, false, err
	}
	var l source.Listing
	if err := json.Unmarshal([]byte(data), &l); err != nil {
		return source.Listing{}, false, fmt.Errorf("anúncio %s/%s ilegível no banco: %w", src, externalID, err)
	}
	return l, true, nil
}

// SearchSeededAt returns when the search finished its first collection;
// ok is false while it was never collected (it is seeding).
func (d *DB) SearchSeededAt(ctx context.Context, product, src, term string) (time.Time, bool, error) {
	var seeded sql.NullString
	err := d.sql.QueryRowContext(ctx,
		`SELECT seeded_at FROM search_state WHERE product = ? AND source = ? AND term = ?`,
		product, src, term).Scan(&seeded)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !seeded.Valid) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("ler estado da busca %q: %w", term, err)
	}
	t, err := parseTime(seeded.String)
	return t, err == nil, err
}

// MarkSearchCollected records a radar pass; the first one also seeds.
func (d *DB) MarkSearchCollected(ctx context.Context, product, src, term string, now time.Time) error {
	ts := FormatTime(now)
	_, err := d.sql.ExecContext(ctx,
		`INSERT INTO search_state (product, source, term, seeded_at, last_radar_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (product, source, term) DO UPDATE SET
		   seeded_at = COALESCE(search_state.seeded_at, excluded.seeded_at),
		   last_radar_at = excluded.last_radar_at`,
		product, src, term, ts, ts)
	if err != nil {
		return fmt.Errorf("gravar estado da busca %q: %w", term, err)
	}
	return nil
}
