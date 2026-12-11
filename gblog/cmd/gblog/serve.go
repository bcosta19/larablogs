package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/bcosta19/gblog/internal/app"
	"github.com/bcosta19/gblog/internal/config"
	"github.com/bcosta19/gblog/internal/db"
	"github.com/bcosta19/gblog/internal/web"
)

// shutdownGrace lets a running email job (60 s timeout) finish before the process exits.
const shutdownGrace = 75 * time.Second

// serve migrates the database, then runs the web server, the email worker and the hourly check until ctx ends.
func serve(ctx context.Context, cfg config.Config, database *db.DB, stderr io.Writer) int {
	// Apply pending migrations first; an outdated Laravel schema stops the start.
	ran, err := database.Migrate(ctx)
	if err != nil {
		fmt.Fprintln(stderr, "migrate:", err)
		return 1
	}
	for _, v := range ran {
		slog.Info("applied migration", "version", v)
	}
	a, err := app.New(cfg, database)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	srv, err := web.New(a)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	httpServer := &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      90 * time.Second, // adding a blog discovers and checks it (up to ~35 s)
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}

	// Background work stops on its own context so the shutdown can wait for a job in flight.
	workCtx, stopWork := context.WithCancel(context.WithoutCancel(ctx))
	defer stopWork()
	var wg sync.WaitGroup
	wg.Go(func() { a.Queue.Work(workCtx) })
	wg.Go(func() { a.RunScheduler(workCtx) })
	wg.Go(func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-workCtx.Done():
				return
			case <-t.C:
				if err := srv.PurgeSessions(workCtx); err != nil {
					slog.Warn("could not purge expired sessions", "error", err)
				}
			}
		}
	})

	errc := make(chan error, 1)
	go func() { errc <- httpServer.Serve(ln) }()
	slog.Info("gblog listening", "addr", ln.Addr().String())

	code := 0
	select {
	case <-ctx.Done():
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(stderr, err)
			code = 1
		}
	}
	slog.Info("gblog shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		slog.Warn("http shutdown", "error", err)
	}
	stopWork()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-shutdownCtx.Done():
		slog.Warn("background work did not stop in time")
	}
	return code
}

// healthcheck asks the local server for /up; the container image has no curl.
func healthcheck(stderr io.Writer) int {
	addr := os.Getenv("GBLOG_LISTEN")
	if addr == "" {
		addr = ":8080"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/up")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(stderr, "unhealthy:", resp.Status)
		return 1
	}
	return 0
}
