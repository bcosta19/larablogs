# gblog

The Go port of Larablogs: a single-owner blog/RSS radar that discovers feeds, checks them every hour
and emails new articles. One static binary serves server-rendered HTML (templ + Tailwind, htmx for
small enhancements, everything works without JavaScript), runs the email worker and the hourly check,
and stores everything in the same SQLite database the Laravel app uses.

It lives in `gblog/` while the Laravel app is still the production reference. The plan, the parity
notes and the remaining phases are in [`../docs/go-port-plan.md`](../docs/go-port-plan.md).

## Commands

```sh
gblog serve                  # migrate, then web server + email worker + hourly check
gblog check [--blog=ID]      # check feeds now (same report and exit code as blogs:check)
gblog account bootstrap      # create or --reset the owner (--email-file, --password-file)
gblog migrate                # apply pending migrations
gblog healthcheck            # exit 0 when the local server answers /up (used by Docker)
```

## Environment

| Variable | Default | Notes |
|---|---|---|
| `APP_KEY` | required | The Laravel key. Sessions and the stored Resend key depend on it; keep it when switching. |
| `APP_PREVIOUS_KEYS` | | Comma-separated older keys, as in Laravel. |
| `APP_ENV` | `production` | Outside production, email without saved settings goes to the log. |
| `DB_DATABASE` | `database/database.sqlite` | `/data/database.sqlite` in the image. |
| `GBLOG_LISTEN` | `:8080` | |
| `GBLOG_SECURE_COOKIES` | `false` | Set `true` behind HTTPS. |
| `APP_LOCALE` | `en` | Language of messages written outside a request (CLI, scheduler). |

The database must be new or fully migrated by Laravel (through
`2026_12_08_230001_track_feed_baseline_and_delivery`); gblog only adds `go_jobs`, `go_sessions` and
`gblog_migrations`, so the Laravel app keeps working on the same file.

## Development

Requires Go (see `go.mod`) and the Tailwind standalone binary pinned in the repository's `mise.toml`.
No Node.

```sh
go tool templ generate -path internal/web/views                                   # after editing *.templ
$(mise which tailwindcss) -i web/app.css -o internal/web/static/app.css --minify # after changing classes
APP_ENV=local APP_KEY=base64:... DB_DATABASE=/tmp/gblog.sqlite go run ./cmd/gblog serve
bin/ci                                                                            # full gate
```

The generated `*_templ.go` files and `internal/web/static/app.css` are committed; `bin/ci` fails when
they are stale. `bin/ci` runs gofmt, vet, staticcheck, govulncheck, `go test -race` and, when Chromium
or Chrome is installed, the browser tests (`go test -tags browser ./internal/web/`).

Feed parsing is checked against the PHP parser: `php ../parity/feed-golden.php <dir>` writes the
expected JSON next to each XML fixture (`internal/feed/testdata/golden`). Real feeds can be dropped
into `internal/feed/testdata/corpus/` (ignored by git) and compared the same way.

Tests use documentation addresses only (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`,
`100.64.0.1` for CGNAT): the repository is public.

## Deployment

`compose.yaml` runs one hardened container (read-only root, no capabilities, UID/GID 1000) with the
same NetBird/Tailscale port binds as the Laravel stack. Its Compose environment file supplies
`GBLOG_VERSION`, `GBLOG_ENV_FILE`, `GBLOG_DATA_DIR`, `GBLOG_NETBIRD_IPV4`, `GBLOG_NETBIRD_IPV6`,
`GBLOG_TAILSCALE_IPV4` and optionally `GBLOG_PORT`. The application environment file can be the
Laravel one: gblog reads `APP_KEY`, `APP_ENV`, `DB_DATABASE` and ignores the rest.

The switch from the PHP stack and the rollback are described in section 7 of the plan.

## Footprint

Measured on the homelab at the switch (2026-12-12, 6 blogs, 2,387 posts):

| | PHP stack (app + worker + scheduler) | gblog |
|---|---|---|
| Image | 794 MB | 31.6 MB |
| Idle memory | ~84 MB | ~8 MB |

The switch itself, and the rollback, are recorded in section 7.1 of the plan.
