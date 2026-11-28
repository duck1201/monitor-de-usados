package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// HostState is what the crawler remembers about a host between runs.
type HostState struct {
	Host       string
	Tier       string
	Interval   time.Duration
	LastStatus int
	// BlockedUntil is set while the host is backing off after a block or a
	// challenge; zero otherwise.
	BlockedUntil time.Time
	UpdatedAt    time.Time
}

// HostState returns the saved state for host; ok is false when none exists.
func (d *DB) HostState(ctx context.Context, host string) (HostState, bool, error) {
	var (
		s            HostState
		intervalMS   int64
		lastStatus   sql.NullInt64
		blockedUntil sql.NullString
		updatedAt    string
	)
	err := d.sql.QueryRowContext(ctx,
		`SELECT host, tier, interval_ms, last_status, blocked_until, updated_at
		   FROM host_state WHERE host = ?`, host).
		Scan(&s.Host, &s.Tier, &intervalMS, &lastStatus, &blockedUntil, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return HostState{}, false, nil
	}
	if err != nil {
		return HostState{}, false, fmt.Errorf("ler estado do host %s: %w", host, err)
	}
	s.Interval = time.Duration(intervalMS) * time.Millisecond
	s.LastStatus = int(lastStatus.Int64)
	if blockedUntil.Valid {
		if s.BlockedUntil, err = parseTime(blockedUntil.String); err != nil {
			return HostState{}, false, err
		}
	}
	if s.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return HostState{}, false, err
	}
	return s, true, nil
}

// SaveHostState inserts or replaces the state of s.Host.
func (d *DB) SaveHostState(ctx context.Context, s HostState) error {
	var lastStatus, blockedUntil any
	if s.LastStatus != 0 {
		lastStatus = s.LastStatus
	}
	if !s.BlockedUntil.IsZero() {
		blockedUntil = FormatTime(s.BlockedUntil)
	}
	_, err := d.sql.ExecContext(ctx,
		`INSERT INTO host_state (host, tier, interval_ms, last_status, blocked_until, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT (host) DO UPDATE SET
		   tier = excluded.tier,
		   interval_ms = excluded.interval_ms,
		   last_status = excluded.last_status,
		   blocked_until = excluded.blocked_until,
		   updated_at = excluded.updated_at`,
		s.Host, s.Tier, s.Interval.Milliseconds(), lastStatus, blockedUntil, FormatTime(s.UpdatedAt))
	if err != nil {
		return fmt.Errorf("gravar estado do host %s: %w", s.Host, err)
	}
	return nil
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(TimeLayout, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("data fora do formato ISO-8601 UTC no banco: %q", s)
	}
	return t, nil
}
