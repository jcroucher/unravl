# Languages: mapping the Laravel shape

The skill describes roles and behaviour, not a language. This file holds what every language
shares; one file per language under `languages/` shows how the roles usually land there.
**These are examples, not a list of supported languages.**

| Language | File | Laravel Cloud runtime |
|---|---|---|
| PHP | `languages/php.md` | yes |
| Go | `languages/go.md` | yes |
| Rust | `languages/rust.md` | yes |
| Ruby | `languages/ruby.md` | yes |
| TypeScript on Node, Bun or Deno | `languages/typescript.md` | yes |
| Python | `languages/python.md` | yes |
| Java or Kotlin (JVM) | `languages/jvm.md` | no |
| C# (.NET) | `languages/dotnet.md` | no |
| Elixir | `languages/elixir.md` | no |

**A language with no file here:** read `porting.md` and work the mapping out from it, then write
it into `DECISIONS.md` (its "Language map" section). Do the same when a file here doesn't cover
something the app needs.

The PHP, Go, Rust and Ruby files were written while building the example apps in this repo, and
their rules were tested there. The other files come from each language's documentation and
registries, checked on 12 December 2026; apps in TypeScript and Python were then built from them.
Always check that a library named here still exists and is maintained before using it.

## Roles

Every language file maps these roles (Laravel's own place in brackets):

| Role | Laravel |
|---|---|
| Entry point | `public/index.php` |
| Bootstrap | `bootstrap/app.php` |
| Routes | `routes/api.php`, `routes/web.php` |
| Controllers | `app/Http/Controllers/` |
| Middleware | `app/Http/Middleware/` |
| Models | `app/Models/` |
| Mail | `app/Mail/` |
| Support | `app/Support/` |
| Config | `config/` |
| Migrations | `database/migrations/` |
| Views | `resources/views/` |
| Console | `artisan` |
| Tests | `tests/Feature/` |

Keep Laravel's names where the language allows them; where it doesn't (a package path, a
lower-case folder), keep the role and the nearest name.

## Caches

Keep caches in the app folder, not named Docker volumes: a new named volume is owned by root,
and the container runs as the host user so the files it writes aren't root-owned. Each language
file lists its caches; all of them are gitignored.

## Skeleton `run` (Go shown; bash 3.2 safe)

```bash
#!/usr/bin/env bash
set -eo pipefail
cd "$(dirname "$0")"
NAME="$(basename "$(dirname "$PWD")")-$(basename "$PWD")"   # e.g. shop-go for shop/go
VOL="$NAME-$(printf %s "$PWD" | cksum | cut -d' ' -f1)-pgdata"   # one database per folder
IMAGE=golang:1; NET="$NAME-net"; DB="$NAME-db"
TTY=""; [ -t 0 ] && [ -t 1 ] && TTY="-t"

postgres() {   # start the app's Postgres once; databases "app" and "app_test"
  docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
  if [ -z "$(docker ps -q -f name="^$DB$")" ]; then
    docker rm -f "$DB" >/dev/null 2>&1 || true
    docker run -d --name "$DB" --network "$NET" -e POSTGRES_PASSWORD=secret -e POSTGRES_DB=app \
      -v "$VOL:/var/lib/postgresql" postgres:18 >/dev/null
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
The Postgres volume is named after the app folder's full path, so two builds of the same app in
different folders never share a database. Name the `serve` container (`--name "$NAME-serve"`) so
it can be stopped. Each language file says what its `run` changes (image, caches, build step).

