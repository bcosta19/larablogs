<p align="center">
  <img src="internal/web/static/favicon.svg" width="96" height="96" alt="gblog icon">
</p>
<h1 align="center">gblog</h1>
<p align="center"><strong>A personal blog and RSS radar that emails you every new article.</strong></p>
<p align="center">
  <a href="#what-it-does">Features</a> ·
  <a href="#screenshots">Screenshots</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#configuration">Configuration</a> ·
  <a href="#deployment">Deployment</a> ·
  <a href="#development">Development</a> ·
  <a href="README.pt-BR.md">Português</a>
</p>

gblog watches the blogs you care about, checks their feeds every hour and sends an email when a new
article appears. It is a single Go binary: it serves server-rendered HTML (templ + Tailwind CSS, with
htmx for a few enhancements), runs the email worker and the hourly check, and keeps everything in one
SQLite file. Every page works without JavaScript.

It started as Larablogs, a Laravel + Vue app, and was ported to Go to run lighter on a home server
(see [the footprint](#footprint) and [the port plan](docs/go-port-plan.md)).

---

## Screenshots

<p align="center">
  <img src="docs/screenshots/gblog-dark.png" alt="gblog dashboard in the default dark editorial theme, with the subscription form and the registered publications" width="100%">
</p>

*The default dark editorial theme: subscription form, stats and the registered publications.*

<p align="center">
  <img src="docs/screenshots/gblog-posts.png" alt="gblog Recent Articles tab, listing each article with its blog and publication date" width="100%">
</p>

*Recent Articles: each article with the blog it came from, its date and a link to the built-in reader.*

<p align="center">
  <img src="docs/screenshots/gblog-light.png" alt="gblog dashboard in the light ivory theme" width="100%">
</p>

*The same dashboard in light mode.*

---

## What it does

| Feature | Details |
|---|---|
| **Feed discovery** | Paste a blog's address; gblog finds its RSS/Atom feed in the page's `<link>` tags or at the usual paths (`/feed`, `/rss`, `/atom.xml`, ...). |
| **No email flood on subscribe** | The first check of a blog archives what is already published. Only articles that appear afterwards send email. |
| **Hourly checks** | Every active blog is checked on the hour; any blog can also be checked on demand, paused, resumed or removed. |
| **Email alerts** | Alerts go through [Resend](https://resend.com) and are queued in SQLite in the same transaction that records the article, with three attempts. The dashboard flags alerts that could not be delivered. |
| **Built-in reader** | Opens an article as clean text inside the app. Fetching is guarded against SSRF: only public addresses on ports 80/443, revalidated on every redirect. |
| **Themes and languages** | Five themes (Editorial, with dark and light modes; Linear / Raycast; Hacker TUI; Neo-Brutalism; Apple Bento) and five languages (English, Português, Español, Français, Deutsch). Preferences live in cookies, so the server renders the right page from the first byte. |
| **Single owner** | One private account, no sign-up. The first login asks for a new password. |

---

## Quick start

Requirements: Go 1.27.5 (pinned in `mise.toml`, so `mise install` sets it up).

```sh
git clone git@github.com:bcosta19/gblog.git
cd gblog

export APP_ENV=local
export APP_KEY="base64:$(head -c 32 /dev/urandom | base64)"   # keep it: see Configuration
export DB_DATABASE=/tmp/gblog.sqlite

go run ./cmd/gblog account bootstrap   # asks for the owner's email and a temporary password
go run ./cmd/gblog serve               # http://localhost:8080
```

Outside production, and before mail settings are saved, emails are written to the log instead of
being sent.

### Commands

```sh
gblog serve                  # migrate, then web server + email worker + hourly check
gblog check [--blog=ID]      # check feeds now (one blog with --blog, even when paused)
gblog account bootstrap      # create the owner, or replace its password with --reset
                             # (--email-file / --password-file for unattended setups)
gblog migrate                # apply pending migrations
gblog healthcheck            # exit 0 when the local server answers /up (used by Docker)
```

---

## Configuration

| Variable | Default | Notes |
|---|---|---|
| `APP_KEY` | required | `base64:` + 32 random bytes. It encrypts the stored Resend key, so changing it makes that key unreadable. |
| `APP_PREVIOUS_KEYS` | | Comma-separated older keys that can still decrypt. |
| `APP_ENV` | `production` | Outside production, email without saved settings goes to the log. |
| `DB_DATABASE` | `database/database.sqlite` | `/data/database.sqlite` in the Docker image. |
| `GBLOG_LISTEN` | `:8080` | Listen address. |
| `GBLOG_SECURE_COOKIES` | `false` | Set `true` when served over HTTPS. |
| `APP_LOCALE` | `en` | Language of messages written outside a request (CLI, scheduler). |

**Email.** Sign in, open *Email* in the menu, and enter a Resend API key (a sending-only key is enough)
and the sender address. Use a sender on a verified domain: `onboarding@resend.dev` only delivers to the
address that owns the Resend account. The same page sends a test email and follows its delivery.

---

## Deployment

`compose.yaml` runs one hardened container: read-only root filesystem, no capabilities, UID/GID 1000,
and a distroless image of about 32 MB. It publishes HTTP only on the private VPN addresses you give it.

```sh
docker compose --env-file /private/compose.env build
docker compose --env-file /private/compose.env run --rm gblog account bootstrap \
  --email-file /data/owner-email --password-file /data/owner-password
docker compose --env-file /private/compose.env up -d
```

The Compose environment file sets `GBLOG_VERSION`, `GBLOG_ENV_FILE` (the application environment
above), `GBLOG_DATA_DIR` (host directory owned by UID 1000, mounted at `/data`),
`GBLOG_NETBIRD_IPV4`, `GBLOG_NETBIRD_IPV6`, `GBLOG_TAILSCALE_IPV4` and optionally `GBLOG_PORT`
(default 80). `gblog serve` migrates the database on start.

VPN addresses may not exist yet when Docker starts after a reboot, and the port then fails to bind.
Let the host bind addresses it does not hold yet:

```sh
printf 'net.ipv4.ip_nonlocal_bind = 1\nnet.ipv6.ip_nonlocal_bind = 1\n' | sudo tee /etc/sysctl.d/90-gblog-vpn-bind.conf
sudo sysctl --system
```

Back up the database with SQLite's backup (`VACUUM INTO` or `.backup`), not by copying the live file,
and keep `APP_KEY` with it. `/up` is public; everything else requires the owner's login.

### Footprint

Measured on the home server when gblog replaced the Laravel stack (6 blogs, 2,387 articles):

| | Laravel (app + worker + scheduler) | gblog |
|---|---|---|
| Image | 794 MB | 31.6 MB |
| Idle memory | ~84 MB | ~8 MB |

---

## Development

You need Go and the Tailwind CSS standalone binary pinned in `mise.toml`. There is no Node.

```sh
go tool templ generate -path internal/web/views                                   # after editing *.templ
$(mise which tailwindcss) -i web/app.css -o internal/web/static/app.css --minify # after changing classes
bin/ci                                                                            # full gate
```

The generated `*_templ.go` files and `internal/web/static/app.css` are committed, and `bin/ci` fails
when they are stale. `bin/ci` runs gofmt, vet, staticcheck, govulncheck, `go test -race` and, when
Chromium or Chrome is installed, the browser tests (`go test -tags browser ./internal/web/`).

- **Feed identity is load-bearing.** Article GUIDs must stay exactly as they are: if they change,
  every stored article looks new and gets emailed again. The fixtures in
  `internal/feed/testdata/golden` were recorded from the original PHP parser and pin that behaviour.
  Real feeds can go in `internal/feed/testdata/corpus/`, which git ignores.
- **Laravel compatibility.** The database schema, timestamps and the encrypted Resend key keep the
  format the Laravel app used (`internal/laravelcompat`), so a database created by Larablogs works
  as is. gblog adopts it on the first start and drops the tables only Laravel needed.
- **Public repository.** Tests use documentation addresses only (`192.0.2.0/24`,
  `198.51.100.0/24`, `203.0.113.0/24`, and `100.64.0.1` for CGNAT).
