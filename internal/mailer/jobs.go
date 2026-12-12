package mailer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/bcosta19/gblog/internal/feed"
	"github.com/bcosta19/gblog/internal/i18n"
	"github.com/bcosta19/gblog/internal/queue"
	"github.com/bcosta19/gblog/internal/store"
)

// KindMailTest is the connection test job. Its payload (with the recipient) is encrypted.
const KindMailTest = "send_mail_test"

// DeliveryFailed is stored on the post and logged; SMTP errors are never stored or logged
// because they may contain addresses or provider responses.
const DeliveryFailed = "Article notification could not be delivered."

//lint:ignore ST1005 the text is shown to the owner and must match what the Laravel app stored
var errDelivery = errors.New(DeliveryFailed)

type MailTestPayload struct {
	Recipient string      `json:"recipient"`
	ResultID  string      `json:"result_id"`
	Locale    i18n.Locale `json:"locale"`
}

// RegisterJobs adds the email jobs to q (3 tries, 60 s apart, like the Laravel jobs).
func (m *Mailer) RegisterJobs(q *queue.Queue) {
	q.Register(feed.KindNotifyPost, queue.Handler{
		Tries: 3, Backoff: 60 * time.Second,
		Run: func(ctx context.Context, raw json.RawMessage) error {
			var p feed.NotifyPayload
			if err := json.Unmarshal(raw, &p); err != nil {
				return err
			}
			return m.notifyPost(ctx, p.PostID)
		},
		Failed: func(ctx context.Context, raw json.RawMessage, _ error) {
			var p feed.NotifyPayload
			if json.Unmarshal(raw, &p) == nil {
				if err := store.MarkPostNotificationFailed(ctx, m.DB.W, p.PostID, DeliveryFailed); err != nil {
					slog.Error("record notification failure", "post_id", p.PostID, "error", err)
				}
				slog.Error(DeliveryFailed, "post_id", p.PostID)
			}
		},
	})
	q.Register(KindMailTest, queue.Handler{
		Tries: 3, Backoff: 60 * time.Second, Encrypt: true,
		Run: func(ctx context.Context, raw json.RawMessage) error {
			var p MailTestPayload
			if err := json.Unmarshal(raw, &p); err != nil {
				return err
			}
			// A retry after the result was recorded must not send the message again.
			if status, err := store.MailTestStatus(ctx, m.DB.R, p.ResultID); err == nil && status == "sent" {
				return nil
			}
			if err := m.SendTest(ctx, p.Recipient, p.Locale); err != nil {
				return errors.New("mail test could not be sent")
			}
			return store.SetMailTestStatus(ctx, m.DB.W, p.ResultID, "sent")
		},
		Failed: func(ctx context.Context, raw json.RawMessage, _ error) {
			var p MailTestPayload
			if json.Unmarshal(raw, &p) == nil {
				store.SetMailTestStatus(ctx, m.DB.W, p.ResultID, "failed")
			}
		},
	})
}

func (m *Mailer) notifyPost(ctx context.Context, postID int64) error {
	post, err := store.PostByID(ctx, m.DB.R, postID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	blog, err := store.BlogByID(ctx, m.DB.R, post.BlogID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if post.NotifiedAt.Valid() || !blog.IsActive {
		return nil
	}
	if err := m.SendNewPost(ctx, blog, post); err != nil {
		return errDelivery
	}
	return store.MarkPostNotified(ctx, m.DB.W, post.ID)
}
