package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bcosta19/gblog/internal/db"
	"github.com/bcosta19/gblog/internal/laravelcompat"
)

func newQueue(t *testing.T) (*Queue, *db.DB, *time.Time) {
	t.Helper()
	d, err := db.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if _, err := d.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	enc, _ := laravelcompat.NewEncrypter([]byte(strings.Repeat("k", 32)))
	q := New(d, enc)
	now := time.Unix(1_800_000_000, 0)
	q.Now = func() time.Time { return now }
	return q, d, &now
}

type payload struct {
	ID int64 `json:"id"`
}

func TestRollbackDropsJob(t *testing.T) {
	q, d, _ := newQueue(t)
	q.Register("x", Handler{Run: func(context.Context, json.RawMessage) error { return nil }})
	err := d.Tx(context.Background(), func(tx *sql.Tx) error {
		if err := q.Enqueue(context.Background(), tx, "x", payload{1}); err != nil {
			return err
		}
		return errors.New("abort")
	})
	if err == nil {
		t.Fatal("expected abort")
	}
	if n, _ := q.Pending(context.Background()); n != 0 {
		t.Fatalf("pending %d after rollback", n)
	}
}

func TestSuccessRemovesJob(t *testing.T) {
	q, d, _ := newQueue(t)
	var got int64
	q.Register("x", Handler{Run: func(_ context.Context, p json.RawMessage) error {
		var v payload
		json.Unmarshal(p, &v)
		got = v.ID
		return nil
	}})
	ctx := context.Background()
	if err := q.Enqueue(ctx, d.W, "x", payload{42}); err != nil {
		t.Fatal(err)
	}
	if found, err := q.RunOnce(ctx); !found || err != nil {
		t.Fatalf("run: %v %v", found, err)
	}
	if got != 42 {
		t.Fatalf("payload %d", got)
	}
	if n, _ := q.Pending(ctx); n != 0 {
		t.Fatalf("pending %d", n)
	}
	if found, _ := q.RunOnce(ctx); found {
		t.Fatal("queue should be empty")
	}
}

func TestRetriesWithBackoffThenFails(t *testing.T) {
	q, d, now := newQueue(t)
	runs, failed := 0, 0
	q.Register("x", Handler{Backoff: time.Minute,
		Run:    func(context.Context, json.RawMessage) error { runs++; return errors.New("smtp down") },
		Failed: func(context.Context, json.RawMessage, error) { failed++ },
	})
	ctx := context.Background()
	q.Enqueue(ctx, d.W, "x", payload{1})
	for attempt := 1; attempt <= 3; attempt++ {
		if found, err := q.RunOnce(ctx); !found || err != nil {
			t.Fatalf("attempt %d: %v %v", attempt, found, err)
		}
		if attempt < 3 {
			if found, _ := q.RunOnce(ctx); found {
				t.Fatal("job should wait for its backoff")
			}
			*now = now.Add(61 * time.Second)
		}
	}
	if runs != 3 || failed != 1 {
		t.Fatalf("runs=%d failed=%d", runs, failed)
	}
	if n, _ := q.Pending(ctx); n != 0 {
		t.Fatalf("pending %d", n)
	}
}

func TestEncryptedPayload(t *testing.T) {
	q, d, _ := newQueue(t)
	var got string
	q.Register("secret", Handler{Encrypt: true, Run: func(_ context.Context, p json.RawMessage) error {
		got = string(p)
		return nil
	}})
	ctx := context.Background()
	q.Enqueue(ctx, d.W, "secret", map[string]string{"recipient": "owner@example.com"})
	var stored string
	d.R.QueryRow(`SELECT payload FROM go_jobs`).Scan(&stored)
	if strings.Contains(stored, "owner@example.com") || !strings.HasPrefix(stored, encryptedPrefix) {
		t.Fatalf("payload stored in clear: %s", stored)
	}
	q.RunOnce(ctx)
	if !strings.Contains(got, "owner@example.com") {
		t.Fatalf("handler got %s", got)
	}
}

func TestExpiredReservationIsRetried(t *testing.T) {
	q, d, now := newQueue(t)
	q.Register("x", Handler{Run: func(context.Context, json.RawMessage) error { return nil }})
	ctx := context.Background()
	q.Enqueue(ctx, d.W, "x", payload{1})
	if _, err := q.claim(ctx); err != nil { // a worker that died after claiming
		t.Fatal(err)
	}
	if found, _ := q.RunOnce(ctx); found {
		t.Fatal("reserved job must not run twice at once")
	}
	*now = now.Add(2 * time.Minute)
	if found, err := q.RunOnce(ctx); !found || err != nil {
		t.Fatalf("expired reservation: %v %v", found, err)
	}
}
