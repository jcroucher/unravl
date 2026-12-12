#!/usr/bin/env bash
# Laravel Cloud preflight: runs an app the way Laravel Cloud would, locally, in Docker.
#   preflight.sh <app-dir> [--keep]
# Reads <app-dir>/laravel-cloud.json. Builds from a clean copy (no .env), runs the deploy command
# twice against a fresh TLS-only Postgres 19 (sslmode=require), starts two IPv6 instances on
# different PORTs with the app folder read-only (one with LARAVEL_CLOUD=1, one with only PORT),
# probes /up from another container over IPv6, checks /up survives the database pausing, and
# checks SIGTERM shutdown. --keep leaves one instance running (only if everything passed) and
# prints BASE, ARTISAN and a clean-up command, for further black-box tests.
# Needs Docker and jq. Installs nothing locally. Bash 3.2 compatible.
set -o pipefail

usage() { echo "usage: preflight.sh <app-dir> [--keep]"; exit 2; }
DIR=""; KEEP=""
for a in "$@"; do case "$a" in --keep) KEEP=1;; -h|--help) usage;; *) DIR="$a";; esac; done
[ -n "$DIR" ] && [ -d "$DIR" ] || usage
APP="$(cd "$DIR" && pwd)"
CFG="$APP/laravel-cloud.json"
pass=0; fail=0; warn=0
ok()   { pass=$((pass+1)); printf '  \033[32mPASS\033[0m %s\n' "$1"; }
bad()  { fail=$((fail+1)); printf '  \033[31mFAIL\033[0m %s\n' "$1"; }
note() { warn=$((warn+1)); printf '  \033[33mWARN\033[0m %s\n' "$1"; }
die()  { bad "$1"; summary; exit 1; }
summary() { echo "== preflight: $pass passed, $fail failed, $warn warnings"; }

command -v jq >/dev/null || { echo "jq is required"; exit 1; }
[ -f "$CFG" ] || { echo "missing $CFG (see the cloud-deploy-for-laravel-cloud skill)"; exit 1; }
j() { jq -r "$1 // empty" "$CFG"; }
RUNTIME=$(j .runtime); BUILD=$(j .build); START=$(j .start); DEPLOY=$(j .deploy)
COMMANDS=$(j .commands); HEALTH=$(j .health); HEALTH=${HEALTH:-/up}

ID="lcp-$(basename "$APP" | tr -c 'a-zA-Z0-9_.\n-' '-')-$$"; NET="$ID-net"; DB="$ID-db"; HOSTPORT=$((20000 + $$ % 20000))
WORK="$(mktemp -d)"
cleanup() {   # always, unless --keep succeeded (that path removes the trap)
  docker rm -f "$ID-a" "$ID-b" "$DB" >/dev/null 2>&1
  docker network rm "$NET" >/dev/null 2>&1
  chmod -R u+w "$WORK" 2>/dev/null; rm -rf "$WORK"
}
trap cleanup EXIT

echo "== $(basename "$APP"): configuration ($RUNTIME)"
[ -n "$RUNTIME" ] && [ -n "$DEPLOY" ] && [ -n "$COMMANDS" ] || die "laravel-cloud.json needs runtime, deploy and commands"
case "$RUNTIME" in
  go)
    IMAGE=golang:1
    v=$(sed -n 's/^go \([0-9.]*\).*/\1/p' "$APP/go.mod" 2>/dev/null)
    case "$v" in 1.26*|1.27*) ok "go.mod go directive $v is a Cloud runtime";; *) bad "go.mod go directive '$v' isn't 1.26 or 1.27";; esac
    grep -q '^package main' "$APP/main.go" 2>/dev/null && ok "main package at the module root (Cloud's default build works)" \
      || note "no main.go at the module root: Cloud's default build won't find it; set a custom build command"
    BUILD=${BUILD:-'CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o app .'}; START=${START:-./app}
    ENVS=(-e GOPATH=/app/.cache/go -e GOCACHE=/app/.cache/go-build)   # go.sum must be complete, as on Cloud
    ;;
  rust)
    IMAGE=rust:1
    [ -f "$APP/Cargo.toml" ] || die "no Cargo.toml"
    if [ -f "$APP/rust-toolchain.toml" ]; then ok "rust-toolchain.toml pins the toolchain (Cloud builds with it)"; else note "no rust-toolchain.toml: Cloud builds with a recent stable (rust-version only declares the minimum)"; fi
    BUILD=${BUILD:-cargo build --release}
    bin=$(sed -n 's/^default-run *= *"\(.*\)"/\1/p' "$APP/Cargo.toml"); [ -n "$bin" ] || bin=$(sed -n '/^\[package\]/,/^\[/s/^name *= *"\(.*\)"/\1/p' "$APP/Cargo.toml" | head -1)
    START=${START:-$bin}
    ENVS=(-e CARGO_HOME=/app/.cache/cargo -e PATH=/app/target/release:/app/.cache/cargo/bin:/usr/local/cargo/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin)
    ;;
  php)
    IMAGE="unravl-cloud-php:8.4"
    docker image inspect "$IMAGE" >/dev/null 2>&1 || printf '%s\n' 'FROM php:8.4-cli' \
      'RUN apt-get update && apt-get install -y --no-install-recommends libpq-dev && docker-php-ext-install pdo_pgsql && rm -rf /var/lib/apt/lists/*' \
      | docker build -q -t "$IMAGE" - >/dev/null || die "couldn't build the local PHP image"
    c=$(jq -r '.require.php // empty' "$APP/composer.json" 2>/dev/null)
    [ -n "$c" ] && ok "composer.json requires php $c (choose a matching 8.2-8.6 in Cloud's settings)" || bad "composer.json has no php constraint"
    [ -f "$APP/public/index.php" ] && ok "public/index.php front controller" || bad "no public/index.php"
    BUILD=${BUILD:-composer install --no-dev --no-interaction --optimize-autoloader}
    START=${START:-'php -S [::]:$PORT -t public public/index.php'}
    # Several php -S workers, so one slow request (a paused database) can't block /up.
    ENVS=(-e COMPOSER_CACHE_DIR=/app/.cache/composer -e COMPOSER_IGNORE_PLATFORM_REQ=ext-pdo_pgsql -e PHP_CLI_SERVER_WORKERS=4)
    INIT=(--init)   # php -S ignores SIGTERM as PID 1; Cloud's PHP web server handles signals itself
    ;;
  ruby)
    [ -f "$APP/Gemfile" ] && [ -f "$APP/Gemfile.lock" ] || die "no Gemfile and Gemfile.lock (Cloud detects Ruby by the Gemfile)"
    v=$(sed 's/^ruby-//' "$APP/.ruby-version" 2>/dev/null)
    [ -n "$v" ] || v=$(sed -n '/^RUBY VERSION/{n;s/^ *ruby \([0-9.]*\).*/\1/p;}' "$APP/Gemfile.lock")
    case "$v" in 3.3*|3.4*|4.0*) ok "Ruby $v is a Cloud runtime";; "") note "no Ruby version declared: Cloud uses its default (4.0)"; v=4.0;; *) bad "Ruby '$v' isn't 3.3, 3.4 or 4.0";; esac
    IMAGE="ruby:$(echo "$v" | cut -d. -f1,2)"
    grep -q -E '^  (aarch64-linux|ruby)$|^  aarch64-linux-gnu$' "$APP/Gemfile.lock" \
      && ok "Gemfile.lock lists an ARM64 or generic platform (Cloud runs on ARM64)" \
      || bad "Gemfile.lock has no aarch64-linux or ruby platform: bundle lock --add-platform aarch64-linux"
    [ -f "$APP/config.ru" ] && ok "config.ru (Rack entry point)" || note "no config.ru: set a start command"
    # Cloud installs gems itself, in deployment (frozen) mode, without development and test.
    BUILD=${BUILD:-bundle install}
    if [ -x "$APP/artisan" ]; then START=${START:-'bundle exec ./artisan serve'}
    else START=${START:-'bundle exec puma -b "tcp://[::]:$PORT" config.ru'}; fi   # Cloud's Rack launcher
    ENVS=(-e BUNDLE_PATH=/app/vendor/bundle -e BUNDLE_DEPLOYMENT=1 -e BUNDLE_FROZEN=1 -e BUNDLE_WITHOUT=development:test)
    ;;
  node|bun|deno)
    [ -f "$APP/package.json" ] || [ -f "$APP/deno.json" ] || die "no package.json or deno.json"
    case "$RUNTIME" in
      node) lock=package-lock.json; IMAGE=node:26; BUILD=${BUILD:-npm ci --audit false}
            ENVS=(-e npm_config_cache=/app/.cache/npm -e NODE_ENV=production)
            e=$(jq -r '.engines.node // empty' "$APP/package.json")
            [ -n "$e" ] && ok "package.json engines.node '$e' (choose 22, 24 or 26 in Cloud's settings to match)" || note "no engines.node in package.json: Cloud's default Node is 26";;
      bun)  lock=bun.lock; IMAGE=oven/bun:1; BUILD=${BUILD:-bun install --frozen-lockfile}
            ENVS=(-e BUN_INSTALL_CACHE_DIR=/app/.cache/bun -e NODE_ENV=production);;
      deno) lock=deno.lock; IMAGE=denoland/deno:latest; BUILD=${BUILD:-deno install --frozen}
            ENVS=(-e DENO_DIR=/app/.cache/deno -e NODE_ENV=production);;
    esac
    { [ -f "$APP/$lock" ] || { [ "$RUNTIME" = bun ] && [ -f "$APP/bun.lockb" ]; } || { [ "$RUNTIME" = deno ] && [ -f "$APP/deno.json" ]; }; } \
      && ok "$lock present (Cloud picks the $RUNTIME runtime from it)" || bad "no $lock: Cloud picks the JavaScript runtime from the lock file"
    for other in package-lock.json bun.lock bun.lockb deno.lock; do
      [ "$other" != "$lock" ] && [ -f "$APP/$other" ] && note "$other is present too: Cloud may pick a different runtime"
    done
    if [ -f "$APP/Procfile" ] && grep -q '^web:' "$APP/Procfile"; then START=${START:-$(sed -n 's/^web: *//p' "$APP/Procfile")}
    else case "$RUNTIME" in node) START=${START:-npm start};; bun) START=${START:-bun run start};; deno) START=${START:-deno task start};; esac; fi
    ;;
  python)
    [ -f "$APP/pyproject.toml" ] || [ -f "$APP/requirements.txt" ] || die "no pyproject.toml or requirements.txt (Cloud detects Python by them)"
    v=$(tr -d ' \n' < "$APP/.python-version" 2>/dev/null | cut -d. -f1,2)
    if [ -z "$v" ]; then
      v=$(sed -n 's/^requires-python *= *"[>=~^ ]*\([0-9]*\.[0-9]*\).*/\1/p' "$APP/pyproject.toml" 2>/dev/null | head -1)
      [ -n "$v" ] && note "no .python-version: Cloud uses the lowest supported version satisfying requires-python ($v here)"
    fi
    case "$v" in 3.11|3.12|3.13|3.14|3.15) ok "Python $v is a Cloud runtime";; "") note "no Python version declared: Cloud uses its default (3.14)"; v=3.14;; *) bad "Python '$v' isn't 3.11-3.15";; esac
    IMAGE="python:$v-slim"
    # Cloud installs from the first of these it finds, into a user directory, without dev groups.
    if   [ -f "$APP/uv.lock" ];          then ok "uv.lock (Cloud exports it with uv, then installs with pip)"
         BUILD=${BUILD:-'pip install -q --user uv && python -m uv export --frozen --no-dev --no-emit-project --no-hashes -o /tmp/req.txt && pip install --user -r /tmp/req.txt'}
    elif [ -f "$APP/requirements.txt" ]; then ok "requirements.txt (Cloud installs it with pip)"; BUILD=${BUILD:-pip install --user -r requirements.txt}
    else note "no lock file: Cloud installs pyproject.toml with pip, unpinned"; BUILD=${BUILD:-pip install --user .}; fi
    START=${START:-python main.py}
    ENVS=(-e PYTHONUSERBASE=/app/.cache/pyuser -e PIP_CACHE_DIR=/app/.cache/pip -e PYTHONDONTWRITEBYTECODE=1 -e PATH=/app/.cache/pyuser/bin:/usr/local/bin:/usr/bin:/bin)
    ;;
  *) die "unknown runtime '$RUNTIME': Laravel Cloud runs go, rust, php, ruby, node, bun, deno and python. Other languages (JVM, .NET, Elixir...) aren't Cloud runtimes; deploy them elsewhere";;
esac
cat "$APP/composer.json" "$APP/go.mod" "$APP/Cargo.toml" "$APP/Gemfile" "$APP/package.json" "$APP/pyproject.toml" "$APP/requirements.txt" 2>/dev/null | grep -q -i -E 'sqlite' && note "a SQLite dependency is in the manifest: Laravel Cloud doesn't support SQLite in production"

echo "== $(basename "$APP"): build (clean copy, no .env, as a non-root user)"
# Copy only top-level entries that a fresh clone would have (tar's --exclude matches at any depth
# on macOS, so filter the top level by name instead), then drop runtime leftovers.
# A top-level "app" is skipped only when it is a file (a Go binary), never PHP's app/ folder, and
# "bin" only when it holds that build output (bin/app), never a Ruby app's binstubs.
( cd "$APP" && ls -A | grep -v -x -E 'vendor|target|node_modules|\.cache|\.env|\.git|\.venv|__pycache__' \
    | while IFS= read -r f; do
        [ "$f" = app ] && [ -f app ] && continue
        [ "$f" = bin ] && [ -f bin/app ] && continue
        printf '%s\0' "$f"; done \
    | tar --null -cf - -T - ) | (cd "$WORK" && tar -xf -)
find "$WORK" -name '*.sqlite' -delete; rm -rf "$WORK/storage/mail"
U=(-u "$(id -u):$(id -g)" -e HOME=/tmp)
if [ "$RUNTIME" = php ]; then
  docker run --rm "${U[@]}" "${ENVS[@]}" -v "$WORK":/app -w /app composer:2 sh -c "$BUILD" >"$WORK/.build.log" 2>&1
else
  docker run --rm "${U[@]}" "${ENVS[@]}" -v "$WORK":/app -w /app $IMAGE sh -c "$BUILD" >"$WORK/.build.log" 2>&1
fi
[ $? -eq 0 ] && ok "build: $BUILD" || { tail -20 "$WORK/.build.log"; die "build failed"; }

echo "== $(basename "$APP"): database and deploy command"
docker network create --ipv6 --subnet "fd$(printf '%02x' $(( $$ % 256 ))):$(printf '%x' $(( RANDOM ))):1::/64" "$NET" >/dev/null || die "couldn't create an IPv6 Docker network"
# Postgres with TLS on and plain-text connections refused (hosted Postgres such as Neon requires
# TLS); the app must honour sslmode=require in DATABASE_URL. The password has a space in it: on
# Cloud (LARAVEL_CLOUD set) the URL carries it as "+", which the app must read as a space;
# elsewhere it is "%20".
printf '%s\n' '#!/bin/sh' 'sed -i "s/^host all all all/hostssl all all all/" "$PGDATA/pg_hba.conf"' > "$WORK/.pg-ssl.sh"
chmod 755 "$WORK/.pg-ssl.sh"
docker run -d --name "$DB" --network "$NET" -e POSTGRES_USER=cloud -e POSTGRES_PASSWORD="pre flight" -e POSTGRES_DB=main \
  -v "$WORK/.pg-ssl.sh":/docker-entrypoint-initdb.d/ssl.sh:ro postgres:19 \
  -c ssl=on -c ssl_cert_file=/etc/ssl/certs/ssl-cert-snakeoil.pem -c ssl_key_file=/etc/ssl/private/ssl-cert-snakeoil.key >/dev/null \
  || die "couldn't start Postgres"
ready=""; for _ in $(seq 1 60); do docker exec "$DB" pg_isready -h 127.0.0.1 -U cloud -q 2>/dev/null && { ready=1; break; }; sleep 1; done
[ -n "$ready" ] || die "Postgres didn't become ready in 60s"
URL="postgres://cloud:pre%20flight@$DB:5432/main?sslmode=require"
# Cloud's docs give its DATABASE_URL the postgresql:// scheme; instance B gets postgres://.
CLOUD_URL="postgresql://cloud:pre+flight@$DB:5432/main?sslmode=require"
# Instance B and the commands get the same env minus LARAVEL_CLOUD, so a set PORT alone must work.
PROD_ENV=(-e APP_ENV=production -e APP_DEBUG=false -e LOG_CHANNEL=stderr)
for k in $(jq -r '.env // {} | keys[]' "$CFG"); do PROD_ENV+=(-e "$k=$(jq -r --arg k "$k" '.env[$k]' "$CFG")"); done
for k in $(jq -r '.required_env // [] | .[]' "$CFG"); do
  case "$k" in
    MAIL_DSN) PROD_ENV+=(-e "$k=log");;
    *URL*)    PROD_ENV+=(-e "$k=https://preflight.invalid");;
    *)        PROD_ENV+=(-e "$k=preflight-placeholder");;
  esac
done
if [ "$RUNTIME" = php ] && [ "$(j .database_env)" = "DB_*" ]; then
  DBV=(-e DB_CONNECTION=pgsql -e DB_HOST="$DB" -e DB_PORT=5432 -e DB_DATABASE=main -e DB_USERNAME=cloud -e "DB_PASSWORD=pre flight" -e DB_SSLMODE=require)
  CLOUD_ENV=(-e LARAVEL_CLOUD=1 "${PROD_ENV[@]}" "${DBV[@]}"); PROD_ENV+=("${DBV[@]}")
else
  CLOUD_ENV=(-e LARAVEL_CLOUD=1 "${PROD_ENV[@]}" -e DATABASE_URL="$CLOUD_URL"); PROD_ENV+=(-e DATABASE_URL="$URL")
fi
run_cmd() { docker run --rm "${U[@]}" "${ENVS[@]}" "${CLOUD_ENV[@]}" --network "$NET" -v "$WORK":/app:ro --tmpfs /tmp -w /app $IMAGE sh -c "$1"; }

out=$(run_cmd "${COMMANDS} migrate" 2>&1); rc=$?
if [ $rc -ne 0 ] && grep -q -- '--force' <<<"$out"; then ok "migrate without --force refuses in production"
elif [ $rc -eq 0 ]; then bad "migrate without --force ran in production (it must refuse)"
else bad "migrate without --force failed for another reason: $(tail -1 <<<"$out")"; fi
run_cmd "$DEPLOY" >"$WORK/.deploy.log" 2>&1 && ok "deploy: $DEPLOY (over TLS: sslmode=require; '+' in the password read as a space)" || { cat "$WORK/.deploy.log"; die "deploy command failed (the database only accepts TLS, and its password is 'pre flight', sent as 'pre+flight' with LARAVEL_CLOUD=1: does the app honour sslmode=require and turn '+' into a space on Cloud?)"; }
run_cmd "$DEPLOY" >"$WORK/.deploy2.log" 2>&1 && ok "deploy again is a no-op ($(tail -1 "$WORK/.deploy2.log"))" || bad "second deploy failed"
n=$(docker exec "$DB" psql -U cloud -d main -tAc "SELECT count(*) FROM migrations" 2>/dev/null)
[ "${n:-0}" -gt 0 ] && ok "migrations table has $n rows" || bad "no migrations recorded"

echo "== $(basename "$APP"): instances (PORT set by Cloud, IPv6, app folder read-only)"
start_instance() { # name port env-array-name extra-docker-args...
  local name="$1" port="$2" envs="$3[@]"; shift 3
  docker run -d --name "$name" ${INIT[@]+"${INIT[@]}"} "${U[@]}" "${ENVS[@]}" "${!envs}" -e PORT="$port" \
    --network "$NET" -v "$WORK":/app:ro --tmpfs /tmp -w /app "$@" $IMAGE sh -c "exec $START" >/dev/null \
    || die "couldn't start $name (is host port $HOSTPORT free?)"
}
probe() { # container port path -> HTTP status via the container's IPv6 address, from another container
  local ip; ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.GlobalIPv6Address}}{{end}}' "$1")
  docker run --rm --network "$NET" curlimages/curl -s -o /dev/null -m 3 -w '%{http_code}' "http://[$ip]:$2$3" 2>/dev/null
}
wait_up() { for _ in $(seq 1 60); do [ "$(probe "$1" "$2" "$HEALTH")" = 200 ] && return 0; sleep 1; done; return 1; }

start_instance "$ID-a" 3000 CLOUD_ENV -p "$HOSTPORT:3000"
start_instance "$ID-b" 4321 PROD_ENV
if wait_up "$ID-a" 3000; then ok "instance A (LARAVEL_CLOUD=1): GET $HEALTH 200 on [::]:3000"; else docker logs "$ID-a" 2>&1 | tail -15; bad "instance A never answered $HEALTH on IPv6 port 3000"; fi
if wait_up "$ID-b" 4321; then ok "instance B (PORT only): GET $HEALTH 200 on [::]:4321"; else docker logs "$ID-b" 2>&1 | tail -15; bad "instance B (no LARAVEL_CLOUD, PORT=4321) never answered $HEALTH on IPv6"; fi
[ "$(probe "$ID-a" 8000 "$HEALTH")" = 200 ] && note "also answering on 8000: PORT should replace the default port on Cloud"
docker logs "$ID-a" 2>&1 | grep -q -i -E 'read-only file system|permission denied' && note "instance tried to write to its own folder (ephemeral on Cloud, not shared between instances)"

docker pause "$DB" >/dev/null
s=$(probe "$ID-a" 3000 "$HEALTH")
[ "$s" = 200 ] && ok "$HEALTH stays 200 while the database is unavailable" || bad "$HEALTH gave '$s' with the database paused (liveness must not depend on the database)"
docker unpause "$DB" >/dev/null

echo "== $(basename "$APP"): shutdown"
t0=$(date +%s); docker stop -t 25 "$ID-b" >/dev/null; t=$(( $(date +%s) - t0 ))
code=$(docker inspect -f '{{.State.ExitCode}}' "$ID-b")
[ "$t" -lt 21 ] && ok "SIGTERM: stopped in ${t}s (exit $code)" || bad "SIGTERM: took ${t}s (must exit within 20s)"
{ docker logs "$ID-a" 2>&1; docker logs "$ID-b" 2>&1; cat "$WORK/.deploy.log" "$WORK/.deploy2.log"; echo "$out"; } \
  | grep -q -E 'pre( |\+|%20)flight' && bad "the database password appears in a log" || ok "the database password appears in no instance or deploy log"

summary
if [ -n "$KEEP" ] && [ "$fail" -eq 0 ]; then
  docker rm -f "$ID-b" >/dev/null 2>&1
  echo "Kept instance A. For black-box tests against it:"
  echo "  export BASE=http://localhost:$HOSTPORT"
  echo "  export ARTISAN=\"docker exec $ID-a $COMMANDS\""
  echo "Clean up: docker rm -f $ID-a $DB && docker network rm $NET && rm -rf $WORK"
  trap - EXIT; chmod -R u+w "$WORK" 2>/dev/null
fi
[ "$fail" -eq 0 ]
