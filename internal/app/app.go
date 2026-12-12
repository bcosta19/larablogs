// Package app wires the services together and runs the background work (hourly feed checks
// and the email worker) that the Laravel app split into separate containers.
package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/bcosta19/gblog/internal/config"
	"github.com/bcosta19/gblog/internal/db"
	"github.com/bcosta19/gblog/internal/feed"
	"github.com/bcosta19/gblog/internal/i18n"
	"github.com/bcosta19/gblog/internal/laravelcompat"
	"github.com/bcosta19/gblog/internal/mailer"
	"github.com/bcosta19/gblog/internal/queue"
	"github.com/bcosta19/gblog/internal/safehttp"
	"github.com/bcosta19/gblog/internal/store"
)

type App struct {
	Cfg       config.Config
	DB        *db.DB
	Encrypter *laravelcompat.Encrypter
	HTTP      *safehttp.Client
	Queue     *queue.Queue
	Feeds     *feed.Service
	Mailer    *mailer.Mailer

	checking sync.Mutex
}

func New(cfg config.Config, database *db.DB) (*App, error) {
	enc, err := laravelcompat.NewEncrypter(cfg.Key, cfg.PreviousKeys...)
	if err != nil {
		return nil, err
	}
	return Assemble(cfg, database, enc, safehttp.New()), nil
}

// Assemble builds the app from parts (tests pass a fake HTTP client).
func Assemble(cfg config.Config, database *db.DB, enc *laravelcompat.Encrypter, client *safehttp.Client) *App {
	q := queue.New(database, enc)
	m := &mailer.Mailer{DB: database, Encrypter: enc, Production: cfg.Production()}
	m.RegisterJobs(q)
	return &App{
		Cfg: cfg, DB: database, Encrypter: enc, HTTP: client, Queue: q, Mailer: m,
		Feeds: &feed.Service{HTTP: client, DB: database, Queue: q},
	}
}

// Locale is the language of messages produced outside a request.
func (a *App) Locale() i18n.Locale {
	if i18n.Valid(a.Cfg.Locale) {
		return i18n.Locale(a.Cfg.Locale)
	}
	return "en"
}

// CheckBlogs checks every active blog (or one blog, even when paused) and writes the same
// report as `php artisan blogs:check`. It returns the number of failed blogs.
func (a *App) CheckBlogs(ctx context.Context, onlyID int64, out io.Writer) (int, error) {
	blogs, err := store.Blogs(ctx, a.DB.R, onlyID)
	if err != nil {
		return 0, err
	}
	if len(blogs) == 0 {
		fmt.Fprintln(out, "Nenhum blog ativo encontrado para verificar.")
		return 0, nil
	}
	fmt.Fprintf(out, "Iniciando verificação de %d blog(s)...\n", len(blogs))
	total, failed := 0, 0
	for _, b := range blogs {
		fmt.Fprintf(out, "→ Verificando blog #%d...\n", b.ID)
		n, err := a.Feeds.Check(ctx, b, a.Locale())
		if err != nil {
			failed++
			fmt.Fprintf(out, "  ✗ Falha no blog #%d: %s\n", b.ID, feed.Message(a.Locale(), err))
			continue
		}
		total += n
		if n > 0 {
			fmt.Fprintf(out, "  ✓ %d novo(s) artigo(s).\n", n)
		} else {
			fmt.Fprintln(out, "  • Nenhum artigo novo. Feed em dia.")
		}
	}
	fmt.Fprintf(out, "\nVerificação concluída! Novos artigos: %d; falhas: %d.\n", total, failed)
	return failed, nil
}

// ScheduledCheck runs CheckBlogs unless a previous run is still going (withoutOverlapping).
func (a *App) ScheduledCheck(ctx context.Context) {
	if !a.checking.TryLock() {
		slog.Warn("blogs:check skipped: the previous run is still going")
		return
	}
	defer a.checking.Unlock()
	var out strings.Builder
	failed, err := a.CheckBlogs(ctx, 0, &out)
	switch {
	case err != nil:
		slog.Error("blogs:check falhou.", "error", err, "output", strings.TrimSpace(out.String()))
	case failed > 0:
		slog.Error("blogs:check falhou.", "output", strings.TrimSpace(out.String()))
	default:
		slog.Info("blogs:check concluído.", "output", strings.TrimSpace(out.String()))
	}
}

// RunScheduler runs ScheduledCheck at the start of every hour until ctx ends.
func (a *App) RunScheduler(ctx context.Context) {
	for {
		now := time.Now()
		next := now.Truncate(time.Hour).Add(time.Hour)
		select {
		case <-ctx.Done():
			return
		case <-time.After(next.Sub(now)):
			a.ScheduledCheck(ctx)
		}
	}
}
