# Go

Read with `../languages.md` (the shared `run` contract and caches) and `../porting.md`.

The layout is modelled on Laravel's own Cloud starter (`laravel/cloud-starter-laravel-go`, built
on Laravel Go), so a developer moving between a framework app and a skill-built app finds most
things in the same places. Some rows are this skill's own: the starter writes migrations as Go
code, not `.sql` files; it has no `config/` or `middleware/` folder. Apps built before 0.3.0 may keep Go's `internal/...` layout; moving is optional.

## Role map

| Role | Where |
|---|---|
| Entry point | `main.go` at the module root (`module app`); builds the binary `app` |
| Bootstrap | `bootstrap/app.go` |
| Routes | `routes/api.go`, `routes/web.go` |
| Controllers | `handlers/<resource>/` |
| Middleware | `middleware/` |
| Models | `models/` |
| Mail | `mail/` |
| Support | `support/` |
| Config | `config/config.go` |
| Migrations | `database/migrations/*.sql` + `migrations.go` (embed) |
| Views | `resources/views/*.html` + `resources.go` (embed) |
| Console | `commands/`; same binary: `./app <cmd>` |
| Tests | `tests/feature/*_test.go` + `tests/tests.go` helper |

## Tier split

| Capability | Tier |
|---|---|
| HTTP server | bespoke (`net/http`) |
| Routing | bespoke (`ServeMux`) |
| Postgres driver | component (`github.com/jackc/pgx/v5`) |
| JSON | bespoke (`encoding/json`) |
| Password hashing | component (`golang.org/x/crypto/bcrypt`) |
| Secure random, sha256 | bespoke (`crypto/rand`, `crypto/sha256`) |
| Constant-time compare | `crypto/subtle` |
| HTML templates (escaping) | bespoke (`html/template`) |
| Mail | bespoke (`net/smtp` + `mime`; `net/smtp` is frozen and `PlainAuth` refuses plain-text auth except to localhost) or component |
| Tests | bespoke (`testing`, `httptest`) |

## Runtime image and version

| Local image | Version pin | Caches inside the app folder (gitignored) |
|---|---|---|
| `golang:1` | `go 1.27` in `go.mod` (Cloud reads it: 1.26, 1.27) | `GOPATH=/app/.cache/go`, `GOCACHE=/app/.cache/go-build`; build to `bin/app` |

## Notes

- `ServeMux` answers 404 and 405 as plain text, and a catch-all `"/"` route turns every 405 into
  a 404. Wrap the mux: call `mux.Handler(r)` only to find out whether a route matched (its
  pattern is empty for the mux's own not-found and method-not-allowed); answer those in JSON or
  HTML (keep the `Allow` header), and send everything else through `mux.ServeHTTP`. Don't call
  the handler `mux.Handler` returns: it sees no path values, so every `{id}` route would 404.
- `ServeMux` treats `/x` and `/x/` as different paths: strip trailing slashes first. It also
  answers unclean paths (`//x`, `/a/../b`) with a 301 redirect, which `http.md` forbids: answer
  those 404 before the mux sees them.
- `main.go` at the module root (`module app`), so Laravel Cloud's default build
  (`go build ... -o app .`) and start (`./app`) work unchanged.
- Bootstrap returns an `*App` that implements `http.Handler` and also exposes what commands and
  tests need (DB, migrator, mailer).
- `//go:embed` can't reach parent folders: a one-line package beside `database/migrations` and
  `resources/views` exports the embedded files.
- Use `pgx` through its `stdlib` adapter (`database/sql`) or its own pool; `$1` placeholders.
  pgx reads `sslmode` from the URL itself.
- `go.sum` is checksums, not a lock file; commit both `go.mod` and `go.sum`.
