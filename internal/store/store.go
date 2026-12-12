// Package store maps the shared SQLite tables. Column names and value formats follow the
// Laravel app (0/1 booleans, "Y-m-d H:i:s" UTC timestamps) so both apps can use the same file.
package store

import (
	"context"
	"database/sql"
	"errors"

	lc "github.com/bcosta19/gblog/internal/laravelcompat"
)

// Q is satisfied by *sql.DB and *sql.Tx.
type Q interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

var ErrNotFound = errors.New("not found")

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

type User struct {
	ID                 int64
	Name               string
	Email              string
	Password           string
	IsOwner            bool
	MustChangePassword bool
	CreatedAt          lc.Time
	UpdatedAt          lc.Time
}

const userColumns = `id, name, email, password, is_owner, must_change_password, created_at, updated_at`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.Password, &u.IsOwner, &u.MustChangePassword, &u.CreatedAt, &u.UpdatedAt)
	return u, notFound(err)
}

func UserByID(ctx context.Context, q Q, id int64) (User, error) {
	return scanUser(q.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
}

func UserByEmail(ctx context.Context, q Q, email string) (User, error) {
	return scanUser(q.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE email = ?`, email))
}

// OtherOwnerExists reports whether an owner account with a different email exists.
func OtherOwnerExists(ctx context.Context, q Q, email string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE is_owner = 1 AND email != ?`, email).Scan(&n)
	return n > 0, err
}

// UpsertOwner creates or resets the owner account with a temporary password hash.
func UpsertOwner(ctx context.Context, q Q, email, hash string) error {
	now := lc.Now()
	_, err := q.ExecContext(ctx, `
		INSERT INTO users (name, email, password, is_owner, must_change_password, remember_token, created_at, updated_at)
		VALUES ('gblog', ?, ?, 1, 1, NULL, ?, ?)
		ON CONFLICT (email) DO UPDATE SET password = excluded.password, is_owner = 1,
			must_change_password = 1, remember_token = NULL, updated_at = excluded.updated_at`,
		email, hash, now, now)
	return err
}

func UpdatePassword(ctx context.Context, q Q, userID int64, hash string) error {
	_, err := q.ExecContext(ctx, `UPDATE users SET password = ?, must_change_password = 0, remember_token = NULL, updated_at = ? WHERE id = ?`,
		hash, lc.Now(), userID)
	return err
}
