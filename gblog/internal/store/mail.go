package store

import (
	"context"

	lc "github.com/bcosta19/gblog/internal/laravelcompat"
)

// MailSetting is the single Resend configuration row. APIKey holds the encrypted payload, in
// the format of Laravel's "encrypted" cast.
type MailSetting struct {
	ID          int64
	Provider    string
	APIKey      string
	FromAddress string
}

func GetMailSetting(ctx context.Context, q Q) (MailSetting, error) {
	var m MailSetting
	err := q.QueryRowContext(ctx, `SELECT id, provider, api_key, from_address FROM mail_settings ORDER BY id LIMIT 1`).
		Scan(&m.ID, &m.Provider, &m.APIKey, &m.FromAddress)
	return m, notFound(err)
}

// SaveMailSetting is Eloquent's updateOrCreate(['id' => 1], ...).
func SaveMailSetting(ctx context.Context, q Q, provider, encryptedKey, from string) error {
	now := lc.Now()
	_, err := q.ExecContext(ctx, `INSERT INTO mail_settings (id, provider, api_key, from_address, created_at, updated_at)
		VALUES (1, ?, ?, ?, ?, ?) ON CONFLICT (id) DO UPDATE SET provider = excluded.provider,
		api_key = excluded.api_key, from_address = excluded.from_address, updated_at = excluded.updated_at`,
		provider, encryptedKey, from, now, now)
	return err
}

func CreateMailTestResult(ctx context.Context, q Q, id string) error {
	now := lc.Now()
	_, err := q.ExecContext(ctx, `INSERT INTO mail_test_results (id, status, created_at, updated_at) VALUES (?, 'pending', ?, ?)`, id, now, now)
	return err
}

func MailTestStatus(ctx context.Context, q Q, id string) (string, error) {
	var s string
	err := q.QueryRowContext(ctx, `SELECT status FROM mail_test_results WHERE id = ?`, id).Scan(&s)
	return s, notFound(err)
}

func SetMailTestStatus(ctx context.Context, q Q, id, status string) error {
	_, err := q.ExecContext(ctx, `UPDATE mail_test_results SET status = ?, updated_at = ? WHERE id = ?`, status, lc.Now(), id)
	return err
}

// MailTestResult returns a test's status and when it was queued.
func MailTestResult(ctx context.Context, q Q, id string) (string, lc.Time, error) {
	var s string
	var created lc.Time
	err := q.QueryRowContext(ctx, `SELECT status, created_at FROM mail_test_results WHERE id = ?`, id).Scan(&s, &created)
	return s, created, notFound(err)
}
