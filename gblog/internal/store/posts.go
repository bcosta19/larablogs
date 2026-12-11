package store

import (
	"context"
	"database/sql"
	"time"

	lc "github.com/bcosta19/gblog/internal/laravelcompat"
)

type Post struct {
	ID                int64
	BlogID            int64
	GUID              string
	Title             string
	URL               string
	PublishedAt       lc.Time
	NotifiedAt        lc.Time
	NotificationError sql.NullString
	CreatedAt         lc.Time
	UpdatedAt         lc.Time
}

const postColumns = `id, blog_id, guid, title, url, published_at, notified_at, notification_error, created_at, updated_at`

func scanPost(row interface{ Scan(...any) error }, extra ...any) (Post, error) {
	var p Post
	dest := append([]any{&p.ID, &p.BlogID, &p.GUID, &p.Title, &p.URL, &p.PublishedAt, &p.NotifiedAt, &p.NotificationError, &p.CreatedAt, &p.UpdatedAt}, extra...)
	return p, notFound(row.Scan(dest...))
}

func PostByID(ctx context.Context, q Q, id int64) (Post, error) {
	return scanPost(q.QueryRowContext(ctx, `SELECT `+postColumns+` FROM blog_posts WHERE id = ?`, id))
}

func PostExists(ctx context.Context, q Q, blogID int64, guid string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM blog_posts WHERE blog_id = ? AND guid = ?`, blogID, guid).Scan(&n)
	return n > 0, err
}

// AdoptLegacyGUID renames an archived post's guid. When url is non-empty only the row with that
// link is renamed (several items may share one truncated legacy ID).
func AdoptLegacyGUID(ctx context.Context, q Q, blogID int64, legacy, guid, url string) error {
	query := `UPDATE blog_posts SET guid = ?, updated_at = ? WHERE blog_id = ? AND guid = ?`
	args := []any{guid, lc.Now(), blogID, legacy}
	if url != "" {
		query += ` AND url = ?`
		args = append(args, url)
	}
	_, err := q.ExecContext(ctx, query, args...)
	return err
}

// InsertPostIfMissing mirrors Eloquent's firstOrCreate on (blog_id, guid). It returns the new
// post id, or 0 when a post with that guid already existed.
func InsertPostIfMissing(ctx context.Context, q Q, blogID int64, guid, title, url string, publishedAt time.Time) (int64, error) {
	now := lc.Now()
	res, err := q.ExecContext(ctx, `INSERT INTO blog_posts (blog_id, guid, title, url, published_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (blog_id, guid) DO NOTHING`,
		blogID, guid, title, url, lc.At(publishedAt), now, now)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, nil
	}
	return res.LastInsertId()
}

func MarkPostNotified(ctx context.Context, q Q, id int64) error {
	now := lc.Now()
	_, err := q.ExecContext(ctx, `UPDATE blog_posts SET notified_at = ?, notification_error = NULL, updated_at = ? WHERE id = ?`, now, now, id)
	return err
}

func MarkPostNotificationFailed(ctx context.Context, q Q, id int64, message string) error {
	_, err := q.ExecContext(ctx, `UPDATE blog_posts SET notification_error = ?, updated_at = ? WHERE id = ? AND notified_at IS NULL`, message, lc.Now(), id)
	return err
}

// RecentPost is a post with its blog's title and site URL, for the dashboard feed.
type RecentPost struct {
	Post
	BlogTitle string
	BlogURL   string
}

func RecentPosts(ctx context.Context, q Q, limit int) ([]RecentPost, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+prefixed("p", postColumns)+`, b.title, b.url
		FROM blog_posts p JOIN blogs b ON b.id = p.blog_id
		ORDER BY p.published_at DESC, p.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RecentPost
	for rows.Next() {
		var r RecentPost
		r.Post, err = scanPost(rows, &r.BlogTitle, &r.BlogURL)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// BlogPostsPage returns one page of a blog's archive, newest first, and the total count.
func BlogPostsPage(ctx context.Context, q Q, blogID int64, page, perPage int) ([]Post, int, error) {
	var total int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM blog_posts WHERE blog_id = ?`, blogID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.QueryContext(ctx, `SELECT `+postColumns+` FROM blog_posts WHERE blog_id = ?
		ORDER BY published_at DESC, id DESC LIMIT ? OFFSET ?`, blogID, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}
