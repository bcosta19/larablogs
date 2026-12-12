package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"

	"github.com/bcosta19/gblog/internal/db"
	"github.com/bcosta19/gblog/internal/store"
	"github.com/bcosta19/gblog/internal/validate"
)

// accountBootstrap mirrors `php artisan account:bootstrap`.
func accountBootstrap(ctx context.Context, database *db.DB, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("account bootstrap", flag.ContinueOnError)
	fs.SetOutput(stderr)
	emailFile := fs.String("email-file", "", "private file containing the account email")
	passwordFile := fs.String("password-file", "", "private file containing the temporary password")
	reset := fs.Bool("reset", false, "reset an existing owner account")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	in := bufio.NewReader(stdin)
	email, err := readValue(*emailFile, "Account email: ", false, in, stdout)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	password, err := readValue(*passwordFile, "Temporary password (at least 12 characters): ", true, in, stdout)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	email = strings.ToLower(strings.TrimSpace(email))
	password = strings.TrimSpace(password)
	if !validate.Email(email) || len(password) < 12 {
		fmt.Fprintln(stderr, "A valid email and a password of at least 12 characters are required.")
		return 1
	}
	if other, err := store.OtherOwnerExists(ctx, database.R, email); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	} else if other {
		fmt.Fprintln(stderr, "A private account already exists.")
		return 1
	}
	existing, err := store.UserByEmail(ctx, database.R, email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err == nil && existing.IsOwner && !*reset {
		fmt.Fprintln(stderr, "Use --reset explicitly to replace the existing account password.")
		return 1
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := store.UpsertOwner(ctx, database.W, email, string(hash)); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, "Private account ready. Password change is required at first login.")
	return 0
}

func readValue(file, prompt string, secret bool, in *bufio.Reader, out io.Writer) (string, error) {
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", file, err)
		}
		return string(b), nil
	}
	fmt.Fprint(out, prompt)
	if secret {
		if f, ok := stdinFile(); ok && term.IsTerminal(int(f.Fd())) {
			b, err := term.ReadPassword(int(f.Fd()))
			fmt.Fprintln(out)
			return string(b), err
		}
	}
	line, err := in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return line, nil
}

// stdinFile is a seam for tests, which pass a non-terminal reader.
var stdinFile = func() (*os.File, bool) { return os.Stdin, true }
