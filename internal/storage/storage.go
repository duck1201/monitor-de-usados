// Package storage owns every SQL statement of the project.
package storage

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go driver: the binary must build without cgo
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// TimeLayout is the only format timestamps are stored in.
const TimeLayout = "2006-01-02T15:04:05Z"

// FormatTime renders t as ISO-8601 UTC, the storage format.
func FormatTime(t time.Time) string { return t.UTC().Format(TimeLayout) }

// DB is the project's handle to SQLite.
type DB struct {
	sql *sql.DB
}

// Open opens (or creates) the database at path and applies pending migrations.
func Open(ctx context.Context, path string) (*DB, error) {
	// A single process owns the file, so one connection avoids SQLITE_BUSY
	// between our own goroutines without any extra locking.
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir banco %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	d := &DB{sql: db}
	if err := d.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return d, nil
}

// Close releases the database.
func (d *DB) Close() error { return d.sql.Close() }

// SchemaVersion returns the highest applied migration number.
func (d *DB) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := d.sql.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migration`).Scan(&v)
	return v, err
}

// Ping checks that the database answers, for /health.
func (d *DB) Ping(ctx context.Context) error { return d.sql.PingContext(ctx) }

type migration struct {
	version int
	name    string
	body    string
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		name := e.Name()
		num, _, ok := strings.Cut(name, "_")
		if !ok {
			return nil, fmt.Errorf("migração sem número: %s", name)
		}
		v, err := strconv.Atoi(num)
		if err != nil {
			return nil, fmt.Errorf("migração sem número: %s", name)
		}
		body, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: name, body: string(body)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	for i, m := range out {
		if m.version != i+1 {
			return nil, fmt.Errorf("migrações fora de sequência em %s", m.name)
		}
	}
	return out, nil
}

func (d *DB) migrate(ctx context.Context) error {
	if _, err := d.sql.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migration (
		version    INTEGER PRIMARY KEY,
		name       TEXT NOT NULL,
		applied_at TEXT NOT NULL
	) STRICT`); err != nil {
		return fmt.Errorf("criar tabela de migrações: %w", err)
	}
	migs, err := loadMigrations()
	if err != nil {
		return err
	}
	current, err := d.SchemaVersion(ctx)
	if err != nil {
		return fmt.Errorf("ler versão do banco: %w", err)
	}
	if current > len(migs) {
		return fmt.Errorf("banco na versão %d, mais nova que este binário (%d)", current, len(migs))
	}
	for _, m := range migs[current:] {
		if err := d.apply(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

func (d *DB) apply(ctx context.Context, m migration) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, m.body); err != nil {
		return fmt.Errorf("aplicar migração %s: %w", m.name, err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migration (version, name, applied_at) VALUES (?, ?, ?)`,
		m.version, m.name, FormatTime(time.Now())); err != nil {
		return fmt.Errorf("registrar migração %s: %w", m.name, err)
	}
	return tx.Commit()
}
