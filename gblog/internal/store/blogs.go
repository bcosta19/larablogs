package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	lc "github.com/bcosta19/gblog/internal/laravelcompat"
)

type Blog struct {
	ID            int64
	Title         string
	URL           string
	FeedURL       string
	NotifyEmail   string
	IsActive      bool
	LastCheckedAt lc.Time
	LastError     sql.NullString
	BaselinedAt   lc.Time
	Locale        string
	CreatedAt     lc.Time
	UpdatedAt     lc.Time
}

const blogColumns = `id, title, url, feed_url, notify_email, is_active, last_checked_at, last_error, baselined_at, locale, created_at, updated_at`

func scanBlog(row interface{ Scan(...any) error }, extra ...any) (Blog, error) {
	var b Blog
	dest := append([]any{&b.ID, &b.Title, &b.URL, &b.FeedURL, &b.NotifyEmail, &b.IsActive, &b.LastCheckedAt, &b.LastError, &b.BaselinedAt, &b.Locale, &b.CreatedAt, &b.UpdatedAt}, extra...)
	return b, notFound(row.Scan(dest...))
}

func BlogByID(ctx context.Context, q Q, id int64) (Blog, error) {
	return scanBlog(q.QueryRowContext(ctx, `SELECT `+blogColumns+` FROM blogs WHERE id = ?`, id))
}

// Blogs returns the blogs to check: all active ones, or only the given id (even when paused).
func Blogs(ctx context.Context, q Q, onlyID int64) ([]Blog, error) {
	query := `SELECT ` + blogColumns + ` FROM blogs WHERE is_active = 1 ORDER BY id`
	args := []any{}
	if onlyID != 0 {
		query = `SELECT ` + blogColumns + ` FROM blogs WHERE id = ?`
		args = append(args, onlyID)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Blog
	for rows.Next() {
		b, err := scanBlog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ErrDuplicateSubscription is returned when the feed/recipient pair already exists.
var ErrDuplicateSubscription = errors.New("duplicate subscription")

// CreateBlog inserts a subscription, relying on the (feed_url, notify_email) unique index.
func CreateBlog(ctx context.Context, q Q, b Blog) (Blog, error) {
	now := lc.Now()
	res, err := q.ExecContext(ctx, `INSERT INTO blogs (title, url, feed_url, notify_email, is_active, locale, created_at, updated_at)
		VALUES (?, ?, ?, ?, 1, ?, ?, ?) ON CONFLICT (feed_url, notify_email) DO NOTHING`,
		b.Title, b.URL, b.FeedURL, b.NotifyEmail, b.Locale, now, now)
	if err != nil {
		return b, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return b, ErrDuplicateSubscription
	}
	id, err := res.LastInsertId()
	if err != nil {
		return b, err
	}
	return BlogByID(ctx, q, id)
}

func SetBlogActive(ctx context.Context, q Q, id int64, active bool) error {
	_, err := q.ExecContext(ctx, `UPDATE blogs SET is_active = ?, updated_at = ? WHERE id = ?`, active, lc.Now(), id)
	return err
}

// DeleteBlog removes the blog; its posts go with it through the cascading foreign key.
func DeleteBlog(ctx context.Context, q Q, id int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM blogs WHERE id = ?`, id)
	return err
}

func RecordCheckFailure(ctx context.Context, q Q, id int64, message string) error {
	now := lc.Now()
	_, err := q.ExecContext(ctx, `UPDATE blogs SET last_checked_at = ?, last_error = ?, updated_at = ? WHERE id = ?`, now, message, now, id)
	return err
}

// RecordCheckSuccess keeps an existing title and baseline, as the Laravel checkBlog does.
func RecordCheckSuccess(ctx context.Context, q Q, id int64, feedTitle string) error {
	now := lc.Now()
	_, err := q.ExecContext(ctx, `UPDATE blogs SET
			title = CASE WHEN title = '' THEN ? ELSE title END,
			baselined_at = COALESCE(baselined_at, ?),
			last_checked_at = ?, last_error = NULL, updated_at = ?
		WHERE id = ?`, feedTitle, now, now, now, id)
	return err
}

// DashboardBlog is a blog row with the aggregates the dashboard shows.
type DashboardBlog struct {
	Blog
	PostsCount               int
	FailedNotificationsCount int
	LatestPost               *Post
}

func DashboardBlogs(ctx context.Context, q Q) ([]DashboardBlog, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+prefixed("b", blogColumns)+`,
			(SELECT COUNT(*) FROM blog_posts p WHERE p.blog_id = b.id),
			(SELECT COUNT(*) FROM blog_posts p WHERE p.blog_id = b.id AND p.notification_error IS NOT NULL),
			(SELECT p.id FROM blog_posts p WHERE p.blog_id = b.id ORDER BY p.published_at DESC, p.id DESC LIMIT 1)
		FROM blogs b ORDER BY b.id DESC`)
	if err != nil {
		return nil, err
	}
	var out []DashboardBlog
	var latestIDs []sql.NullInt64
	for rows.Next() {
		var d DashboardBlog
		var latest sql.NullInt64
		d.Blog, err = scanBlog(rows, &d.PostsCount, &d.FailedNotificationsCount, &latest)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, d)
		latestIDs = append(latestIDs, latest)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, id := range latestIDs {
		if !id.Valid {
			continue
		}
		p, err := PostByID(ctx, q, id.Int64)
		if err != nil {
			return nil, err
		}
		out[i].LatestPost = &p
	}
	return out, nil
}

type Stats struct {
	TotalBlogs  int
	ActiveBlogs int
	TotalPosts  int
}

func DashboardStats(ctx context.Context, q Q) (Stats, error) {
	var s Stats
	err := q.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM blogs), (SELECT COUNT(*) FROM blogs WHERE is_active = 1), (SELECT COUNT(*) FROM blog_posts)`).
		Scan(&s.TotalBlogs, &s.ActiveBlogs, &s.TotalPosts)
	return s, err
}

func prefixed(alias, columns string) string {
	parts := strings.Split(columns, ", ")
	for i, p := range parts {
		parts[i] = alias + "." + p
	}
	return strings.Join(parts, ", ")
}
