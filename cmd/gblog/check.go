package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/bcosta19/gblog/internal/app"
	"github.com/bcosta19/gblog/internal/config"
	"github.com/bcosta19/gblog/internal/db"
)

// check mirrors `php artisan blogs:check [--blog=ID]`.
func check(ctx context.Context, cfg config.Config, database *db.DB, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	blogID := fs.Int64("blog", 0, "ID of a single blog to check (even when paused)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	// The Go tables (go_jobs) may be missing on a database the Laravel app migrated.
	if _, err := database.Migrate(ctx); err != nil {
		fmt.Fprintln(stderr, "migrate:", err)
		return 1
	}
	a, err := app.New(cfg, database)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	failed, err := a.CheckBlogs(ctx, *blogID, stdout)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if failed > 0 {
		return 1
	}
	return 0
}
