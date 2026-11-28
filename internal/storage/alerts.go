package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// SentAlert is one delivered alert.
type SentAlert struct {
	Source     string
	ExternalID string
	Product    string
	Level      string
	PriceCents int64
	SellerID   string
	SentAt     time.Time
}

// LastAlert returns the most recent delivered alert for the listing in the
// product and level; ok is false when there is none.
func (d *DB) LastAlert(ctx context.Context, source, externalID, product, level string) (SentAlert, bool, error) {
	return d.oneAlert(ctx,
		`SELECT source, external_id, product, level, price_cents, COALESCE(seller_id, ''), sent_at
		   FROM alert_sent
		  WHERE source = ? AND external_id = ? AND product = ? AND level = ?
		  ORDER BY sent_at DESC, id DESC LIMIT 1`,
		source, externalID, product, level)
}

// LastSellerAlert returns the most recent alert for any listing of seller in
// the product and level sent at or after since.
func (d *DB) LastSellerAlert(ctx context.Context, product, level, sellerID string, since time.Time) (SentAlert, bool, error) {
	return d.oneAlert(ctx,
		`SELECT source, external_id, product, level, price_cents, COALESCE(seller_id, ''), sent_at
		   FROM alert_sent
		  WHERE product = ? AND level = ? AND seller_id = ? AND sent_at >= ?
		  ORDER BY sent_at DESC, id DESC LIMIT 1`,
		product, level, sellerID, FormatTime(since))
}

func (d *DB) oneAlert(ctx context.Context, query string, args ...any) (SentAlert, bool, error) {
	var a SentAlert
	var sentAt string
	err := d.sql.QueryRowContext(ctx, query, args...).
		Scan(&a.Source, &a.ExternalID, &a.Product, &a.Level, &a.PriceCents, &a.SellerID, &sentAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SentAlert{}, false, nil
	}
	if err != nil {
		return SentAlert{}, false, fmt.Errorf("ler alerta enviado: %w", err)
	}
	if a.SentAt, err = parseTime(sentAt); err != nil {
		return SentAlert{}, false, err
	}
	return a, true, nil
}

// RecordAlert stores a delivered alert. Call it only after delivery
// succeeded: a failed send must stay pending for the next round.
func (d *DB) RecordAlert(ctx context.Context, a SentAlert) error {
	var seller any
	if a.SellerID != "" {
		seller = a.SellerID
	}
	_, err := d.sql.ExecContext(ctx,
		`INSERT INTO alert_sent (source, external_id, product, level, price_cents, seller_id, sent_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		a.Source, a.ExternalID, a.Product, a.Level, a.PriceCents, seller, FormatTime(a.SentAt))
	if err != nil {
		return fmt.Errorf("gravar alerta enviado: %w", err)
	}
	return nil
}
