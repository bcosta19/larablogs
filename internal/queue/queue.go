// Package queue is a small job queue on the go_jobs table. Jobs are enqueued with the same
// transaction that records the data they act on, so a rolled-back check never leaves an alert
// behind and a committed one always has its job.
//
// Semantics follow the Laravel jobs the app used: 3 tries, 60 s between tries, a 60 s run
// timeout, and a Failed hook once the last try fails. A job whose worker died is retried after
// its reservation expires.
package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/bcosta19/gblog/internal/db"
	"github.com/bcosta19/gblog/internal/laravelcompat"
	"github.com/bcosta19/gblog/internal/store"
)

const encryptedPrefix = "enc:"

// Handler runs one kind of job.
type Handler struct {
	Tries   int
	Backoff time.Duration
	Timeout time.Duration
	// Encrypt stores the payload encrypted with APP_KEY (Laravel's ShouldBeEncrypted).
	Encrypt bool
	Run     func(ctx context.Context, payload json.RawMessage) error
	// Failed runs once after the last try failed.
	Failed func(ctx context.Context, payload json.RawMessage, err error)
}

type Queue struct {
	db        *db.DB
	encrypter *laravelcompat.Encrypter
	handlers  map[string]Handler
	wake      chan struct{}
	Now       func() time.Time
	Poll      time.Duration

	mu      sync.Mutex
	running bool
}

func New(database *db.DB, encrypter *laravelcompat.Encrypter) *Queue {
	return &Queue{
		db: database, encrypter: encrypter, handlers: map[string]Handler{},
		wake: make(chan struct{}, 1), Now: time.Now, Poll: 2 * time.Second,
	}
}

// Register adds a handler. Call before Enqueue/Work.
func (q *Queue) Register(kind string, h Handler) {
	if h.Tries == 0 {
		h.Tries = 3
	}
	if h.Timeout == 0 {
		h.Timeout = 60 * time.Second
	}
	q.handlers[kind] = h
}

// Enqueue stores a job through tx (or any Q) so it commits or rolls back with the caller.
func (q *Queue) Enqueue(ctx context.Context, tx store.Q, kind string, payload any) error {
	h, ok := q.handlers[kind]
	if !ok {
		return fmt.Errorf("queue: no handler for %q", kind)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	stored := string(raw)
	if h.Encrypt {
		enc, err := q.encrypter.EncryptString(stored)
		if err != nil {
			return err
		}
		stored = encryptedPrefix + enc
	}
	now := q.Now().Unix()
	if _, err := tx.ExecContext(ctx, `INSERT INTO go_jobs (kind, payload, attempts, available_at, created_at) VALUES (?, ?, 0, ?, ?)`,
		kind, stored, now, now); err != nil {
		return err
	}
	q.Notify()
	return nil
}

// Notify wakes the worker early (after a commit). It never blocks.
func (q *Queue) Notify() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

type job struct {
	id       int64
	kind     string
	payload  json.RawMessage
	attempts int
}

// claim reserves the next available job, or returns nil.
func (q *Queue) claim(ctx context.Context) (*job, error) {
	now := q.Now().Unix()
	var j job
	var payload string
	const reservation = 90 // seconds: longer than any handler timeout
	err := q.db.W.QueryRowContext(ctx, `UPDATE go_jobs SET attempts = attempts + 1, reserved_until = ? + ?
		WHERE id = (SELECT id FROM go_jobs WHERE available_at <= ? AND (reserved_until IS NULL OR reserved_until < ?) ORDER BY id LIMIT 1)
		RETURNING id, kind, payload, attempts`, now, reservation, now, now).Scan(&j.id, &j.kind, &payload, &j.attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if enc, ok := strings.CutPrefix(payload, encryptedPrefix); ok {
		if payload, err = q.encrypter.DecryptString(enc); err != nil {
			return &j, fmt.Errorf("decrypt job %d: %w", j.id, err)
		}
	}
	j.payload = json.RawMessage(payload)
	return &j, nil
}

// RunOnce processes at most one job. It reports whether a job was found.
func (q *Queue) RunOnce(ctx context.Context) (bool, error) {
	j, err := q.claim(ctx)
	if j == nil {
		return false, err
	}
	h, ok := q.handlers[j.kind]
	if !ok || err != nil {
		if err == nil {
			err = fmt.Errorf("no handler for %q", j.kind)
		}
		slog.Error("queue: dropping job", "id", j.id, "kind", j.kind, "error", err)
		_, derr := q.db.W.ExecContext(ctx, `DELETE FROM go_jobs WHERE id = ?`, j.id)
		return true, derr
	}

	runCtx, cancel := context.WithTimeout(ctx, h.Timeout)
	runErr := safeRun(runCtx, h, j.payload)
	cancel()

	if runErr == nil {
		_, err := q.db.W.ExecContext(ctx, `DELETE FROM go_jobs WHERE id = ?`, j.id)
		return true, err
	}
	if j.attempts >= h.Tries {
		slog.Error("queue: job failed", "id", j.id, "kind", j.kind, "attempts", j.attempts, "error", runErr)
		if h.Failed != nil {
			h.Failed(ctx, j.payload, runErr)
		}
		_, err := q.db.W.ExecContext(ctx, `DELETE FROM go_jobs WHERE id = ?`, j.id)
		return true, err
	}
	slog.Warn("queue: job will retry", "id", j.id, "kind", j.kind, "attempts", j.attempts, "error", runErr)
	_, err = q.db.W.ExecContext(ctx, `UPDATE go_jobs SET reserved_until = NULL, available_at = ? WHERE id = ?`,
		q.Now().Add(h.Backoff).Unix(), j.id)
	return true, err
}

func safeRun(ctx context.Context, h Handler, payload json.RawMessage) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return h.Run(ctx, payload)
}

// Work processes jobs until ctx is cancelled. A job in progress finishes first.
func (q *Queue) Work(ctx context.Context) {
	q.mu.Lock()
	if q.running {
		q.mu.Unlock()
		return
	}
	q.running = true
	q.mu.Unlock()

	for {
		found, err := q.RunOnce(context.WithoutCancel(ctx))
		if err != nil {
			slog.Error("queue: worker error", "error", err)
		}
		if found && err == nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-q.wake:
		case <-time.After(q.Poll):
		}
	}
}

// Pending counts jobs not yet finished (for the CLI and tests).
func (q *Queue) Pending(ctx context.Context) (int, error) {
	var n int
	err := q.db.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM go_jobs`).Scan(&n)
	return n, err
}
