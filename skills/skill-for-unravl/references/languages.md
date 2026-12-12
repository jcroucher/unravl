# Languages: mapping the Laravel shape

The skill describes roles and behaviour. This file shows how those roles usually land in a few
languages, with the usual bespoke/component split. **These are examples, not a list of
supported languages.** For anything else, map the same roles onto the language's idioms.

The Go and Rust layouts are modelled on Laravel's own Cloud starters
(`laravel/cloud-starter-laravel-go`, `laravel/cloud-starter-laravel-rust`, built on Laravel Go and
Laravel Rust), so a developer moving between a framework app and a skill-built app finds most
things in the same places. Some rows are this skill's own: the starters write migrations as Go or
Rust code, not `.sql` files; the Rust starter's `main.rs` calls `app::configure().run()`, not
`app::run()`, and keeps test helpers in `src/testing.rs`; the Go starter has no `config/` or
`middleware/` folder. Apps built
before 0.3.0 may keep Go's `internal/...` layout; moving is optional.

Always check that a library named here still exists and is maintained before using it.

## Role map

| Role | PHP | Go | Rust | TypeScript (Node) | Python | Ruby |
|---|---|---|---|---|---|---|
| Entry point | `public/index.php` | `main.go` at the module root (`module app`); builds the binary `app` | `src/main.rs` (thin) → `app::run()`; package `app` | `src/main.ts` | `app/__main__.py` | `config.ru` (Rack) |
| Bootstrap | `bootstrap/app.php` | `bootstrap/app.go` | `src/app.rs`, re-exported from `src/lib.rs` | `src/app.ts` | `app/bootstrap.py` | `bootstrap/app.rb` |
| Routes | `routes/api.php`, `routes/web.php` | `routes/api.go`, `routes/web.go` | `src/routes/api.rs`, `src/routes/web.rs` | `src/routes/` | `app/routes/` | `routes/api.rb`, `routes/web.rb` |
| Controllers | `app/Http/Controllers/` | `handlers/<resource>/` | `src/http/handlers/` | `src/http/handlers/` | `app/http/handlers/` | `app/http/controllers/` |
| Middleware | `app/Http/Middleware/` | `middleware/` | `src/http/middleware/` | `src/http/middleware/` | `app/http/middleware.py` | `app/http/middleware/` |
| Models | `app/Models/` | `models/` | `src/models/` | `src/models/` | `app/models/` | `app/models/` |
| Mail | `app/Mail/` | `mail/` | `src/mail.rs` | `src/mail/` | `app/mail/` | `app/mail/` |
| Support | `app/Support/` | `support/` | `src/support/` | `src/support/` | `app/support/` | `app/support/` |
| Config | `config/app.php` | `config/config.go` | `src/config/` | `src/config.ts` | `app/config.py` | `config/app.rb` |
| Migrations | `database/migrations/*.php` | `database/migrations/*.sql` + `migrations.go` (embed) | `database/migrations/*.sql` via `include_str!` | `database/migrations/*.sql` | `database/migrations/*.sql` | `database/migrations/*.sql` |
| Views | `resources/views/*.php` | `resources/views/*.html` + `resources.go` (embed) | `resources/views/*.html` | `resources/views/` | `resources/views/` | `resources/views/*.erb` |
| Console | `artisan` → `php artisan <cmd>` | `commands/`; same binary: `./app <cmd>` | `src/console/`; same binary: `app <cmd>` | `src/console/` | `app/console/` | `artisan` (Ruby script) → `bundle exec ./artisan <cmd>`; `app/console/` |
| Tests | `tests/Feature/` (PHPUnit) | `tests/feature/*_test.go` + `tests/tests.go` helper | `tests/*.rs` + shared helpers (`tests/common/mod.rs`) | `tests/feature/` | `tests/feature/` | `test/feature/*_test.rb` (minitest + `rack-test`) |

## Usual tier split

| Capability | PHP | Go | Rust | TypeScript (Node) | Python | Ruby |
|---|---|---|---|---|---|---|
| HTTP server | bespoke (built-in server locally; the host's web server in production) | bespoke (`net/http`) | component (`axum` + `tokio`) | bespoke (`node:http`) | component (ASGI server) | component (Rack + Puma; the standard library has no HTTP server since 3.0) |
| Routing | bespoke | bespoke (`ServeMux`) | from axum | bespoke | bespoke or the server's | bespoke (a small Rack app) |
| Postgres driver | bespoke (PDO `pdo_pgsql`, a PHP extension) | component (`github.com/jackc/pgx/v5`) | component (`postgres`, or `tokio-postgres` + a small pool) | component (`pg`) | component (`psycopg`) | component (`pg`) |
| JSON | bespoke | bespoke (`encoding/json`) | component (`serde_json`) | bespoke | bespoke | bespoke (`json`, a default gem) |
| Password hashing | bespoke (`password_hash`) | component (`golang.org/x/crypto/bcrypt`) | component (`bcrypt` or `argon2`) | component or `node:crypto` scrypt | component or `hashlib.scrypt` | component (`bcrypt`) |
| Secure random, sha256 | bespoke | bespoke (`crypto/rand`, `crypto/sha256`) | component (`getrandom`, `sha2`) | bespoke (`node:crypto`) | bespoke (`secrets`, `hashlib`) | bespoke (`SecureRandom`, `Digest::SHA256`) |
| Constant-time compare | `hash_equals` | `crypto/subtle` | `subtle` crate or compare fixed-length digests | `crypto.timingSafeEqual` | `hmac.compare_digest` | `OpenSSL.fixed_length_secure_compare` or `Rack::Utils.secure_compare` |
| HTML templates (escaping) | bespoke (`e()` helper) | bespoke (`html/template`) | component (`askama` or `minijinja`) | component or bespoke escaper | `jinja2` or `html.escape` | bespoke (`erb` with every value through `ERB::Util.h`; ERB doesn't escape by default) |
| Mail | component (`symfony/mailer`) | bespoke (`net/smtp` + `mime`; `net/smtp` is frozen and `PlainAuth` refuses plain-text auth except to localhost) or component | component (`lettre`) | component (`nodemailer`) | bespoke (`smtplib` + `email`) | component (`mail`) |
| Tests | PHPUnit (dev) | bespoke (`testing`, `httptest`) | bespoke (`cargo test`) + `tower` (dev) | bespoke (`node:test`) | `unittest`/`pytest` | `minitest` + `rack-test` (dev) |

## Runtime images and versions

| Language | Local image | Version pin | Caches inside the app folder (gitignored) |
|---|---|---|---|
| PHP | `php:8.4-cli` + `pdo_pgsql` (build a small local image, below); Composer via `composer:2` | `"php": "^8.4"` in `composer.json`; pin `config.platform.php` to the local image's version. Cloud doesn't read it: choose the PHP version (8.2–8.6, default 8.6) in the environment's settings | `vendor/`, `COMPOSER_CACHE_DIR=/app/.cache/composer` |
| Go | `golang:1` | `go 1.27` in `go.mod` (Cloud reads it: 1.26, 1.27) | `GOPATH=/app/.cache/go`, `GOCACHE=/app/.cache/go-build`; build to `bin/app` |
| Rust | `rust:1` | `rust-toolchain.toml` (Cloud builds with it, else a recent stable); `rust-version` in `Cargo.toml` only declares the minimum | `CARGO_HOME=/app/.cache/cargo`, `target/` |
| Node | `node:24` | `engines` in `package.json` | `node_modules/`, `.cache/npm` |
| Python | `python:3` | `requires-python` | `.venv/`, `.cache/pip` |
| Ruby | `ruby:4.0` | `.ruby-version` (Cloud reads it, then `Gemfile.lock`, then `Gemfile`: 3.3, 3.4, 4.0; default 4.0) | `BUNDLE_PATH=/app/vendor/bundle`, `.bundle/` |
| Postgres (all) | `postgres:18` | Cloud: 17, 18, 19 (new databases default to 19) | a named volume per app (Postgres runs as its own user) |

PHP's official image has no `pdo_pgsql`. The `run` script builds a local image once:

```dockerfile
FROM php:8.4-cli
RUN apt-get update && apt-get install -y --no-install-recommends libpq-dev \
 && docker-php-ext-install pdo_pgsql && rm -rf /var/lib/apt/lists/*
```
(`docker build -t <app>-php -` with that text on stdin.)

Keep caches in the app folder, not named Docker volumes: a new named volume is owned by root,
and the container runs as the host user so the files it writes aren't root-owned.

## Skeleton `run` (Go shown; bash 3.2 safe)

```bash
#!/usr/bin/env bash
set -eo pipefail
cd "$(dirname "$0")"
NAME="$(basename "$(dirname "$PWD")")-$(basename "$PWD")"   # e.g. shop-go for shop/go
IMAGE=golang:1; NET="$NAME-net"; DB="$NAME-db"
TTY=""; [ -t 0 ] && [ -t 1 ] && TTY="-t"

postgres() {   # start the app's Postgres once; databases "app" and "app_test"
  docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
  if [ -z "$(docker ps -q -f name="^$DB$")" ]; then
    docker rm -f "$DB" >/dev/null 2>&1 || true
    docker run -d --name "$DB" --network "$NET" -e POSTGRES_PASSWORD=secret -e POSTGRES_DB=app \
      -v "$NAME-pgdata:/var/lib/postgresql" postgres:18 >/dev/null
    until docker exec "$DB" pg_isready -h 127.0.0.1 -U postgres -q 2>/dev/null; do sleep 1; done
  fi
  docker exec "$DB" psql -h 127.0.0.1 -U postgres -tc "SELECT 1 FROM pg_database WHERE datname='app_test'" | grep -q 1 \
    || docker exec "$DB" createdb -h 127.0.0.1 -U postgres app_test
}
dock() {
  docker run --rm -i $TTY -u "$(id -u):$(id -g)" -e HOME=/tmp --network "$NET" \
    -e GOPATH=/app/.cache/go -e GOCACHE=/app/.cache/go-build \
    -e DATABASE_URL="${DATABASE_URL:-postgres://postgres:secret@$DB:5432/app}" \
    -e APP_ENV="${APP_ENV:-local}" -e APP_DEBUG="${APP_DEBUG:-true}" \
    -v "$PWD":/app -w /app "$@"
}
cmd="${1:-help}"; [ $# -gt 0 ] && shift
case "$cmd" in
  install) [ -f .env ] || cp .env.example .env; postgres; dock $IMAGE go mod download ;;
  build)   postgres; dock $IMAGE go build -o bin/app . ;;
  serve)   "$0" build; dock -p "${PORT:-8000}:8000" -e SERVER_HOST=0.0.0.0 $IMAGE bin/app ;;
  test)    postgres; DATABASE_URL="postgres://postgres:secret@$DB:5432/app_test" dock $IMAGE go test -p 1 "${@:-./...}" ;;
  artisan) "$0" build >/dev/null; dock $IMAGE bin/app "$@" ;;
  *)       echo "usage: ./run install|serve|test|artisan <command>" ;;
esac
```

The app reads `.env` itself (local only). The `run` script passes `DATABASE_URL` so the
container reaches the Postgres container by name, and `APP_ENV=local` so a missing `.env` doesn't
make local runs behave like production (Secure cookies over http, `migrate` refusing). Real
environment variables win over `.env`, so under `./run` those three keys come from the host's
environment (`APP_ENV=production ./run artisan migrate`), not from `.env`.
Ruby's `run` passes `BUNDLE_PATH=/app/vendor/bundle` so gems install inside the app folder.
PHP's `run install` uses `composer:2` with `--ignore-platform-req=ext-pdo_pgsql` (the Composer
image has no `pdo_pgsql`; the local runtime image does).

## Language notes

**Ruby.**
- Plain Rack, no Rails: the app is a Rack app in `config.ru`. Ruby's standard library has had no
  HTTP server since 3.0, so the server is one component: Puma (what Laravel Cloud's Rack launcher
  uses). Rack itself is the interface, a second component; record both.
- `artisan` is an executable Ruby script at the root (`#!/usr/bin/env ruby`), run as
  `bundle exec ./artisan <cmd>`. `bundle exec ./artisan serve` applies the listening rules and
  starts Puma (through its Ruby API, or by `exec`); that is the start command on Cloud.
- Laravel Cloud installs gems itself (Bundler's deployment and frozen modes, without the
  `development` and `test` groups) and runs on ARM64: the lock file must list `aarch64-linux`,
  `aarch64-linux-gnu` or the generic `ruby` platform. Bundler 4 adds many platforms when locking;
  keep only the ones you run on (`bundle lock --add-platform aarch64-linux x86_64-linux`, then
  `--remove-platform` for the rest).
- `pg` with `PG::Connection.new(DATABASE_URL)` (libpq reads `sslmode` from the URL itself; `pg`
  1.6.3+ ships precompiled Linux gems for Ruby 4.0 with libpq and TLS included);
  `exec_params` with `$1` placeholders, never string interpolation. A small connection pool, or
  one connection per Puma thread: make the pool size match Puma's thread count.
- Puma: set `http_content_length_limit` to twice the body cap (see `http.md`, "Order"), so a huge
  upload is refused before it is read, and `workers 0` (Puma reads `WEB_CONCURRENCY` otherwise).
  Wrap the app in `Rack::Head`, and run one test through `Rack::Lint`.
- Frozen string literals, `Data.define` or plain classes for models; no metaprogramming the app
  doesn't need. ERB doesn't escape: build views so every interpolation goes through `h`.
- Logging: from Ruby 4.0 `logger` is no longer a default gem. Write to `$stderr`, or add `logger`
  to the Gemfile with a row.
- Tests: `minitest` (a bundled gem: list it in the `test` group) and `rack-test` against the
  Rack app, in-process. Without rake, `./run test` loads the files itself:
  `ruby -Itest -e 'ARGV.each { |f| require File.expand_path(f) }' test/**/*_test.rb`.
- `run`: `serve`, `test` and `artisan` start with `bundle check || bundle install`, so a fresh
  clone works without `./run install`; name the `serve` container so it can be stopped.

**PHP.** Build the PDO DSN from the URL's parts and pass `sslmode` through
(`pgsql:host=...;port=...;dbname=...;sslmode=require`). Composer's image runs a newer PHP than
`php:8.4-cli`: pin `config.platform.php` to the local image's exact version before requiring
anything. PHPUnit is the one dev dependency; take the newest major that supports the pinned PHP.
Locally `php -S` serves `public/`; on Laravel Cloud the platform's web server serves
`public/index.php` (the PHP startup check is that web server, not `PORT`).

**Go.**
- `ServeMux` answers 404 and 405 as plain text, and a catch-all `"/"` route turns every 405 into
  a 404. Wrap the mux: look up the handler with `mux.Handler(r)`; if it's the mux's own
  not-found or method-not-allowed, answer in JSON or HTML (keep the `Allow` header).
- `ServeMux` treats `/x` and `/x/` as different paths: strip trailing slashes first.
- `main.go` at the module root (`module app`), so Laravel Cloud's default build
  (`go build ... -o app .`) and start (`./app`) work unchanged.
- Bootstrap returns an `*App` that implements `http.Handler` and also exposes what commands and
  tests need (DB, migrator, mailer).
- `//go:embed` can't reach parent folders: a one-line package beside `database/migrations` and
  `resources/views` exports the embedded files.
- Use `pgx` through its `stdlib` adapter (`database/sql`) or its own pool; `$1` placeholders.
  pgx reads `sslmode` from the URL itself.
- `go.sum` is checksums, not a lock file; commit both `go.mod` and `go.sum`.

**Rust.**
- Package `app`, app code in `src/lib.rs`, a thin `src/main.rs`; integration tests in `tests/`
  can only reach the library. Shared test helpers in `tests/common/mod.rs` (the Laravel Rust
  starter keeps its helpers in `src/testing.rs`). One binary, so Laravel Cloud's start-command
  detection is unambiguous (set `default-run = "app"` anyway).
- Pin the toolchain in `rust-toolchain.toml`: Cloud's rustup installs the pinned version during
  the build. Pin the version in the local `rust:1` image, because `./run` runs as your user and
  that image's rustup folders belong to root, so it can't install another one locally.
  `rust-version` in `Cargo.toml`, as the Laravel Rust starter has, only declares the minimum.
- With `axum`: default features off, enable only what's used. `.fallback(...)` and
  `.method_not_allowed_fallback(...)` for proper 404/405 bodies. Auth with `route_layer`, not
  `layer`, so unmatched routes are 404/405 rather than 401. Strip trailing slashes before routing.
- Panics → 500: `tower-http`'s `CatchPanicLayer` or spawn each handler and map a `JoinError`.
- Postgres: the sync `postgres` crate behind `spawn_blocking`, or `tokio-postgres` with a small
  pool (`deadpool-postgres`); record which. `NoTls` is not enough for hosted Postgres: add
  `tokio-postgres-rustls` (with `rustls` + `webpki-roots`) or `postgres-native-tls`. Follow
  libpq's meaning: `require` encrypts **without** checking the certificate (a rustls verifier
  that accepts any certificate but still checks handshake signatures), `verify-ca`/`verify-full`
  check against the root store. tokio-postgres 0.7 rejects `verify-ca`/`verify-full` in the URL:
  map them before parsing. rustls' crypto providers (`aws-lc-rs`, the default, and `ring`) both
  need a C compiler; `ring` is smaller, in security-only maintenance, and its rustls provider is
  marked deprecated in recent 0.23 releases (no post-quantum key exchange). Record the choice.
  The accept-any-certificate verifier for `require` is the one place the app touches TLS
  itself: keep it to rustls' documented `danger` API, and test that `verify-full` rejects a
  self-signed certificate.
- Compare secrets with the `subtle` crate (`ConstantTimeEq`), not a hand-written loop.
- Bind `::` with `tokio::net::TcpListener` (dual-stack on Linux).
- The package is named `app`; keep bootstrap in `src/app.rs` and re-export what `main.rs` and
  tests need from `src/lib.rs`, as the Laravel Rust starter does (`pub use app::{configure,
  create}`).
- Tests share one database: set `RUST_TEST_THREADS = "1"` under `[env]` in `.cargo/config.toml`,
  so plain `cargo test` is serial too.
- Integration tests use `tower::ServiceExt::oneshot` (`tower` as a dev dependency).
