// Command gblog runs the blog/RSS radar: web server, hourly feed checks and email delivery in a
// single process, plus maintenance subcommands.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // the distroless image has no zoneinfo; TZ must still resolve

	"github.com/bcosta19/gblog/internal/config"
	"github.com/bcosta19/gblog/internal/db"
)

const usage = `usage: gblog <command> [flags]

commands:
  serve                 run the web server, the hourly feed check and the email worker
  check [--blog=ID]     check all active blogs now, or one blog (even when paused)
  account bootstrap     create the private account with a temporary password
  migrate               apply database migrations
  healthcheck           exit 0 when the local server answers /up
`

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	cmd, rest := args[0], args[1:]
	if cmd == "healthcheck" {
		return healthcheck(stderr)
	}
	if cmd == "account" {
		if len(rest) == 0 || rest[0] != "bootstrap" {
			fmt.Fprint(stderr, usage)
			return 2
		}
		cmd, rest = "account bootstrap", rest[1:]
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(stderr, "config:", err)
		return 1
	}
	database, err := db.Open(cfg.DBPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer database.Close()

	switch cmd {
	case "migrate":
		ran, err := database.Migrate(ctx)
		if err != nil {
			fmt.Fprintln(stderr, "migrate:", err)
			return 1
		}
		for _, v := range ran {
			fmt.Fprintln(stdout, "applied", v)
		}
		if len(ran) == 0 {
			fmt.Fprintln(stdout, "nothing to migrate")
		}
		return 0
	case "account bootstrap":
		return accountBootstrap(ctx, database, rest, stdin, stdout, stderr)
	case "check":
		return check(ctx, cfg, database, rest, stdout, stderr)
	case "serve":
		return serve(ctx, cfg, database, stderr)
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
}
