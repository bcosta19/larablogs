package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func tables(t *testing.T, d *DB) map[string]bool {
	t.Helper()
	rows, err := d.R.Query(`SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]bool{}
	for rows.Next() {
		var n string
		rows.Scan(&n)
		got[n] = true
	}
	return got
}

func TestMigrateFreshDatabase(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "fresh.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ran, err := d.Migrate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ran) != 4 {
		t.Fatalf("ran %v", ran)
	}
	got := tables(t, d)
	for _, want := range []string{"users", "blogs", "blog_posts", "mail_settings", "mail_test_results", "go_jobs", "go_sessions"} {
		if !got[want] {
			t.Errorf("missing table %s", want)
		}
	}
	if got["migrations"] || got["jobs"] {
		t.Error("fresh install should not create Laravel-only tables")
	}
	if ran, err := d.Migrate(context.Background()); err != nil || len(ran) != 0 {
		t.Fatalf("second run: %v %v", ran, err)
	}
}

func TestMigrateAdoptsLaravelDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "laravel.sqlite")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	schema, err := os.ReadFile("testdata/laravel-schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.Exec(`INSERT INTO blogs (title, url, feed_url, notify_email) VALUES ('A', 'https://a.test', 'https://a.test/feed', 'a@example.com')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	var n int
	d.R.QueryRow(`SELECT COUNT(*) FROM blogs`).Scan(&n)
	if n != 1 {
		t.Fatalf("existing rows lost: %d", n)
	}
	got := tables(t, d)
	for _, want := range []string{"users", "blogs", "blog_posts", "mail_settings", "mail_test_results", "go_jobs", "go_sessions"} {
		if !got[want] {
			t.Errorf("missing table %s", want)
		}
	}
	for _, gone := range []string{"migrations", "jobs", "job_batches", "failed_jobs", "cache", "cache_locks", "sessions", "password_reset_tokens"} {
		if got[gone] {
			t.Errorf("Laravel table %s left behind", gone)
		}
	}
}

func TestMigrateRefusesOutdatedLaravelSchema(t *testing.T) {
	d, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.W.Exec(`CREATE TABLE migrations (id integer primary key, migration varchar, batch integer)`)
	d.W.Exec(`CREATE TABLE blogs (id integer primary key)`)
	if _, err := d.Migrate(context.Background()); err == nil {
		t.Fatal("expected an error for a Laravel schema without the latest migration")
	}
}
