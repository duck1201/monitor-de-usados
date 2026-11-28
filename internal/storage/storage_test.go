package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenAppliesMigrationsOnceAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "usados.db")

	for round := 1; round <= 2; round++ {
		db, err := Open(ctx, path)
		if err != nil {
			t.Fatalf("round %d: Open: %v", round, err)
		}
		v, err := db.SchemaVersion(ctx)
		if err != nil {
			t.Fatalf("round %d: SchemaVersion: %v", round, err)
		}
		migs, err := loadMigrations()
		if err != nil {
			t.Fatal(err)
		}
		if v != len(migs) {
			t.Fatalf("round %d: version = %d, want %d", round, v, len(migs))
		}
		var applied int
		if err := db.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migration`).Scan(&applied); err != nil {
			t.Fatal(err)
		}
		if applied != len(migs) {
			t.Fatalf("round %d: %d migration rows, want %d", round, applied, len(migs))
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInitialSchemaHasTables(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)

	for _, table := range []string{"listing", "search_state", "alert_sent", "host_state"} {
		var n int
		err := db.sql.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("table %s missing", table)
		}
	}
}

func TestHostStateRejectsUnknownTier(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)

	_, err := db.sql.ExecContext(ctx,
		`INSERT INTO host_state (host, tier, interval_ms, updated_at) VALUES ('x', 'proxy', 1000, ?)`,
		FormatTime(time.Now()))
	if err == nil {
		t.Fatal("insert with unknown tier succeeded, want CHECK failure")
	}
}

func TestOpenRefusesNewerDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "usados.db")
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.sql.ExecContext(ctx,
		`INSERT INTO schema_migration (version, name, applied_at) VALUES (999, 'future', ?)`,
		FormatTime(time.Now())); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if db, err := Open(ctx, path); err == nil {
		_ = db.Close()
		t.Fatal("Open on a newer schema succeeded, want error")
	}
}

func TestFormatTimeIsUTC(t *testing.T) {
	loc := time.FixedZone("BRT", -3*3600)
	got := FormatTime(time.Date(2026, 11, 28, 21, 30, 0, 0, loc))
	if got != "2026-11-29T00:30:00Z" {
		t.Fatalf("FormatTime = %q", got)
	}
}

func openTemp(t *testing.T) *DB {
	t.Helper()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "usados.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}
