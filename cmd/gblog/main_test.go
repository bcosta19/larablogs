package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/bcosta19/gblog/internal/db"
	"github.com/bcosta19/gblog/internal/store"
)

func testEnv(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.sqlite")
	t.Setenv("APP_KEY", "base64:"+strings.Repeat("A", 43)+"=")
	t.Setenv("DB_DATABASE", path)
	t.Setenv("APP_ENV", "testing")
	return path
}

func runCLI(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAccountBootstrap(t *testing.T) {
	path := testEnv(t)
	if code, _, stderr := runCLI(t, "", "migrate"); code != 0 {
		t.Fatalf("migrate: %s", stderr)
	}
	emailFile := writeFile(t, " Owner@Example.com \n")
	passFile := writeFile(t, "temporary-password-1\n")

	code, out, stderr := runCLI(t, "", "account", "bootstrap", "--email-file", emailFile, "--password-file", passFile)
	if code != 0 || !strings.Contains(out, "Private account ready") {
		t.Fatalf("bootstrap: %d %s %s", code, out, stderr)
	}

	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	u, err := store.UserByEmail(context.Background(), d.R, "owner@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !u.IsOwner || !u.MustChangePassword {
		t.Fatalf("flags: %+v", u)
	}
	if bcrypt.CompareHashAndPassword([]byte(u.Password), []byte("temporary-password-1")) != nil {
		t.Fatal("password not stored trimmed")
	}

	// An existing owner needs --reset; another email is refused.
	if code, _, stderr := runCLI(t, "", "account", "bootstrap", "--email-file", emailFile, "--password-file", passFile); code != 1 || !strings.Contains(stderr, "--reset") {
		t.Fatalf("missing --reset: %d %s", code, stderr)
	}
	other := writeFile(t, "other@example.com")
	if code, _, stderr := runCLI(t, "", "account", "bootstrap", "--email-file", other, "--password-file", passFile); code != 1 || !strings.Contains(stderr, "already exists") {
		t.Fatalf("second owner: %d %s", code, stderr)
	}
	if code, _, _ := runCLI(t, "", "account", "bootstrap", "--reset", "--email-file", emailFile, "--password-file", passFile); code != 0 {
		t.Fatal("reset failed")
	}
}

func TestAccountBootstrapValidates(t *testing.T) {
	testEnv(t)
	runCLI(t, "", "migrate")
	code, _, stderr := runCLI(t, "not-an-email\nshort\n", "account", "bootstrap")
	if code != 1 || !strings.Contains(stderr, "valid email") {
		t.Fatalf("got %d %s", code, stderr)
	}
}

// A database migrated only by Laravel lacks go_jobs; check must add it before queueing alerts.
func TestCheckMigratesALaravelDatabase(t *testing.T) {
	path := testEnv(t)
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile("../../internal/db/testdata/laravel-schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	d.Close()

	code, out, errOut := runCLI(t, "", "check")
	if code != 0 || !strings.Contains(out, "Nenhum blog ativo encontrado para verificar.") {
		t.Fatalf("check: %d %q %q", code, out, errOut)
	}
	d, _ = db.Open(path)
	defer d.Close()
	var n int
	if err := d.R.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'go_jobs'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("go_jobs missing: %v", err)
	}
}
