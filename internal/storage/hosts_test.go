package storage

import (
	"context"
	"testing"
	"time"
)

func TestHostStateRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)

	if _, ok, err := db.HostState(ctx, "www.olx.com.br"); err != nil || ok {
		t.Fatalf("empty db: ok=%v err=%v", ok, err)
	}

	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	want := HostState{
		Host:         "www.olx.com.br",
		Tier:         "http",
		Interval:     12 * time.Second,
		LastStatus:   429,
		BlockedUntil: now.Add(12 * time.Second),
		UpdatedAt:    now,
	}
	if err := db.SaveHostState(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := db.HostState(ctx, want.Host)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if got != want {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}

	// Recovering clears the block and keeps a single row per host.
	want.LastStatus = 200
	want.BlockedUntil = time.Time{}
	want.Interval = 9 * time.Second
	if err := db.SaveHostState(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, _, err = db.HostState(ctx, want.Host)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("after update got %+v\nwant %+v", got, want)
	}
	var rows int
	if err := db.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM host_state`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("rows = %d, want 1", rows)
	}
}
