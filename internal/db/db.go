// Package db opens the shared SQLite database and applies the Go app's migrations.
package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// LastLaravelMigration is the newest migration of the PHP app. The Go app only runs on a
// database where it was applied (or on one it created itself).
const LastLaravelMigration = "2026_12_08_230001_track_feed_baseline_and_delivery"

//go:embed migrations/*.sql
var migrationFiles embed.FS

// DB holds two pools: writes go through a single connection (SQLite allows one writer, and a
// single connection avoids SQLITE_BUSY between our own goroutines); reads use a small pool.
type DB struct {
	W *sql.DB
	R *sql.DB
}

// Open opens path with the pragmas the app relies on. Use ":memory:" only through OpenMemory.
func Open(path string) (*DB, error) {
	w, err := sql.Open("sqlite", dsn(path, "immediate"))
	if err != nil {
		return nil, err
	}
	w.SetMaxOpenConns(1)
	w.SetConnMaxIdleTime(0)
	r, err := sql.Open("sqlite", dsn(path, "deferred")+"&_pragma=query_only(1)")
	if err != nil {
		w.Close()
		return nil, err
	}
	r.SetMaxOpenConns(4)
	d := &DB{W: w, R: r}
	if err := w.Ping(); err != nil {
		d.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return d, nil
}

// OpenMemory returns a private in-memory database (tests). Both pools share one connection.
func OpenMemory() (*DB, error) {
	name := fmt.Sprintf("file:mem%d?mode=memory&cache=shared", time.Now().UnixNano())
	w, err := sql.Open("sqlite", name+"&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	w.SetMaxOpenConns(1)
	w.SetConnMaxIdleTime(0)
	w.SetConnMaxLifetime(0)
	return &DB{W: w, R: w}, w.Ping()
}

func dsn(path, txlock string) string {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Set("_txlock", txlock)
	return "file:" + path + "?" + q.Encode()
}

func (d *DB) Close() error {
	err := d.W.Close()
	if d.R != d.W {
		err = errors.Join(err, d.R.Close())
	}
	return err
}

// Tx runs fn in a write transaction, committing when fn returns nil.
func (d *DB) Tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}

// Migrate applies pending migrations. On a database created by the Laravel app, the core
// migration is recorded as applied without running, after checking the PHP schema is current.
func (d *DB) Migrate(ctx context.Context) ([]string, error) {
	if _, err := d.W.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS gblog_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return nil, err
	}
	applied := map[string]bool{}
	rows, err := d.W.QueryContext(ctx, `SELECT version FROM gblog_migrations`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return nil, err
		}
		applied[v] = true
	}
	rows.Close()

	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)

	var ran []string
	for _, name := range names {
		version := strings.TrimSuffix(name, ".sql")
		if applied[version] {
			continue
		}
		body, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return ran, err
		}
		err = d.Tx(ctx, func(tx *sql.Tx) error {
			skip := false
			if version == "0001_core" {
				var err error
				if skip, err = laravelSchemaPresent(ctx, tx); err != nil {
					return err
				}
			}
			if !skip {
				if _, err := tx.ExecContext(ctx, string(body)); err != nil {
					return fmt.Errorf("migration %s: %w", version, err)
				}
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO gblog_migrations (version, applied_at) VALUES (?, ?)`, version, time.Now().UTC().Format(time.RFC3339))
			return err
		})
		if err != nil {
			return ran, err
		}
		ran = append(ran, version)
	}
	return ran, nil
}

func laravelSchemaPresent(ctx context.Context, tx *sql.Tx) (bool, error) {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'blogs'`).Scan(&n); err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM migrations WHERE migration = ?`, LastLaravelMigration).Scan(&n)
	if err != nil || n == 0 {
		return false, fmt.Errorf("the database has the Laravel tables but not migration %s; run the PHP migrations first", LastLaravelMigration)
	}
	return true, nil
}
