---
name: cloud-deploy-for-laravel-cloud
description: Make an app built with skill-for-unravl (PHP, Go, Rust or Ruby; the preflight covers only these four) ready for Laravel Cloud, check it locally with a preflight that runs it the way Cloud does, and deploy it. Use when the user wants to deploy or host an Unravl app on Laravel Cloud, asks whether it will work on Cloud, or when a Cloud deploy of one fails its build, deploy command or health checks. Triggers on "deploy this to laravel cloud", "cloud preflight", "will this run on laravel cloud", "cloud health check failing". Deploying costs money: always confirm with the user before creating anything on Cloud.
license: MIT
metadata:
  status: proof of concept, for discussion, not production
  version: 0.3.0
  requires: skill-for-unravl 0.5.0 or later
---

# Deploying Unravl apps to Laravel Cloud

An independent experiment, not made or endorsed by Laravel. `skill-for-unravl` already makes
the decisions Laravel Cloud depends on ("Production shape" in its SKILL.md). This skill checks an
app against Cloud's contract, records the Cloud settings in `laravel-cloud.json`, proves them
locally with `scripts/preflight.sh`, and then deploys.

It works the same for every language: Cloud's contract is about processes, ports, URLs and
commands, not about a framework.

## Sources

Checked on 2026-12-09. Re-read them before relying on a detail that matters; Cloud changes.
- Docs: `https://laravel.com/cloud/docs/llms.txt`, in particular `runtimes.md`,
  `deploy-guides/go.md`, `deploy-guides/rust.md`, `deploy-guides/laravel-go.md`,
  `deploy-guides/laravel-rust.md`, `deploy-guides/ruby.md`, `base-images.md`, `environments.md`, `health-checks.md`,
  `resources/databases/postgres.md`, `knowledge-base/sqlite.md`.
- Laravel's own Cloud starters: `github.com/laravel/cloud-starter-laravel` (Laravel PHP),
  `cloud-starter-laravel-go` (Laravel Go), `cloud-starter-laravel-rust` (Laravel Rust). The Go
  and Rust frameworks treat `LARAVEL_CLOUD` as true when it is `1`, `true`, `on` or `yes`
  (Laravel PHP's `laravel_cloud()` accepts only `1`), then listen on `::` and `PORT`, serve `/up`
  and connect with `DATABASE_URL`. The PHP starter uses SQLite for local development and
  Laravel's `DB_*` variables on Cloud, where a database is attached; SQLite itself isn't
  supported on Cloud, because its disks are ephemeral.
- For the `cloud` CLI itself, use Laravel's official skill (`laravel/agent-skills`,
  `laravel-cloud/skills/deploying-to-cloud`) and `cloud <command> -h`. Never guess CLI flags.

## Cloud's contract

| Area | What Cloud does | What the app must do (skill-for-unravl 0.5.0) |
|---|---|---|
| Runtime detection | From the manifest at the repo root: `composer.json`, `go.mod`, `Cargo.toml`, `Gemfile`, ... | One app per repository (or per Cloud application root). |
| Versions | PHP 8.2–8.6, chosen in the environment's settings (default 8.6). Go 1.26/1.27 from `go` in `go.mod`. Rust: `rust-toolchain.toml`, else a recent stable. Ruby 3.3/3.4/4.0 from `.ruby-version`, then `Gemfile.lock`, `Gemfile`, `.tool-versions` or `mise.toml` (default 4.0). | Go: `go 1.27`. Rust: `rust-toolchain.toml`. PHP: pick the version in Cloud to match `composer.json`. Ruby: `.ruby-version`. |
| Build | Go: `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o app .`. Rust: `cargo build --release`, binaries copied to `/var/www/bin` (on `PATH`). PHP: build commands you set (Composer). Ruby: Cloud runs `bundle install` itself (deployment and frozen modes, without `development` and `test`). Build runs as non-root, 15-minute limit. Runs on ARM64. | Go: `main` package at the module root. Rust: one binary, `default-run = "app"`. PHP: `composer install --no-dev --optimize-autoloader`. Ruby: `Gemfile.lock` lists `aarch64-linux` (or `ruby`). |
| Start | Go `./app`; Rust the `default-run` binary; PHP: Cloud's web server serves the app (Cloud's docs don't name the entry point; Laravel's is `public/index.php`); Ruby: a Procfile `web` line, else Cloud's Rack launcher runs `config.ru` with Puma on `::` and `PORT` | No arguments = serve. Ruby: set the start command to `bundle exec ./artisan serve`. |
| Network | Sets `PORT` (default 3000). Laravel's frameworks look for `LARAVEL_CLOUD`; the docs don't say whether other apps get it, so set `LARAVEL_CLOUD=1` yourself (`env` below). Cloud's network and probes use IPv6. | Listen on `::` and `PORT` when `PORT` is set or `LARAVEL_CLOUD` is `1`/`true`. Never loopback-only. |
| Health | By default, the startup check opens a TCP connection to `PORT`; the readiness and liveness checks test Cloud's own web server (port 8080). None requests an app route. Startup and readiness checks can be pointed at a path; a liveness check adds about 50 seconds to each deploy. | `GET /up` → 200 with no auth and no database; point startup and readiness at it. |
| Database | Serverless Postgres 17/18/19 (on Neon; new ones default to 19) or MySQL. Serverless Postgres requires TLS (`sslmode=require`); for MySQL, TLS is optional. Laravel PHP gets `DB_*` (six variables, no `DB_SSLMODE`); every other app gets `DATABASE_URL`. SQLite isn't supported. | Postgres via `DATABASE_URL` (PHP also `DB_*`), honouring `sslmode`. A `+` in the URL's credentials means a space (Laravel Go and Rust convert it). Connect lazily. |
| Filesystem | Ephemeral: reset on every deploy, separate per replica. | Stateless: sessions/cache/queues in the database, uploads in object storage, logs on stderr. |
| Deploy commands | Run before the new release goes live; their file changes are discarded. | `<commands> migrate --force` (Go `./app migrate --force`, Rust `app migrate --force`, PHP `php artisan migrate --force`, Ruby `bundle exec ./artisan migrate --force`). Never migrate in the start command. |
| Env vars | Set per environment; injected resource vars can be overridden. Cloud writes a `.env` only for Laravel and Symfony apps. | Run with no `.env`. Set `APP_ENV=production`, `APP_URL`, mail settings, secrets. |
| Workers, schedule | Laravel PHP, Go and Rust and Symfony apps get Cloud's scheduler toggle; those and Rails (through a gem) get managed queues. Other apps use background processes (on every instance) and scheduled tasks (UTC). | Long-running commands (`./app queue:work`) and one-shot commands, same binary. |
| Shutdown | SIGTERM, then a grace period (30 seconds by default). | Finish in-flight requests, exit within 20 seconds (`SERVER_SHUTDOWN_TIMEOUT`, as in Laravel Go and Rust). |

## `laravel-cloud.json`

Cloud is configured through its dashboard and CLI, not a repo file. This file records what to
enter there, so the preflight can test exactly that, and the next person can see it:

```json
{
  "runtime": "go",
  "build": "CGO_ENABLED=0 go build -trimpath -ldflags=\"-s -w\" -o app .",
  "start": "./app",
  "commands": "./app",
  "deploy": "./app migrate --force",
  "health": "/up",
  "database": "postgres",
  "database_env": "DATABASE_URL",
  "env": {"LARAVEL_CLOUD": "1"},
  "required_env": ["APP_URL"],
  "workers": [],
  "schedule": []
}
```

- `runtime`: `go`, `rust`, `php` or `ruby`. `build`/`start` may be omitted to use Cloud's defaults.
  For PHP, `start` is only used by the preflight (Cloud serves PHP itself).
- `commands`: how to run a console command in the deployed app (`./app`, `app`, `php artisan`, `bundle exec ./artisan`).
- `env`: non-secret values to set on Cloud. Always `"LARAVEL_CLOUD": "1"`: Cloud may not set it
  for an app it doesn't recognise as Laravel, and the app's Cloud-only rules (a `+` in the
  database password is a space, proxy trust) depend on it. The preflight also sets
  `APP_ENV=production`, `APP_DEBUG=false`, `LOG_CHANNEL=stderr`, `PORT` and the database
  variables. Secrets are set in Cloud, never here.
- `required_env`: variables only the deployer can know and the app actually reads (`APP_URL`
  when it builds absolute links, `MAIL_DSN` when it sends mail). The
  preflight fills them with placeholders; the deploy step asks the user for them.
- `database_env`: `DATABASE_URL`, or `DB_*` for a PHP app that reads Laravel's variables.
- `workers` / `schedule`: commands, e.g. `"./app queue:work"`, `{"command": "./app prune", "cron": "0 * * * *"}`.
- Ruby: leave `build` out (Cloud runs `bundle install` itself) and set
  `"start": "bundle exec ./artisan serve"`, `"commands": "bundle exec ./artisan"`; the start
  command set in Cloud replaces its Rack launcher, so no Procfile is needed.

## Steps

1. **Check the app's skill version.** `DECISIONS.md` must say `Skill: skill-for-unravl 0.5.0`
   or later. If not, upgrade it first by following that skill's `CHANGELOG.md`.
2. **Review against the contract table** above. Fix gaps in the app (with tests), not in the
   preflight.
3. **Write `laravel-cloud.json`** and add a "Target: Laravel Cloud" line plus any new rows to
   `DECISIONS.md`. After the first real deploy succeeds, add its date to that line.
4. **Run the preflight:** `scripts/preflight.sh <app-dir> [--keep]` (path relative to this
   skill). Needs Docker and `jq`. It:
   - checks the runtime's version files and manifest against Cloud's (and warns about a SQLite
     dependency);
   - builds from a clean copy with no `.env`, as a non-root user, in the runtime image (PHP:
     `composer:2`);
   - starts a fresh Postgres 19 that only accepts TLS and whose password contains a space,
     passes `DATABASE_URL=...?sslmode=require` (with `+` for the space when `LARAVEL_CLOUD=1`,
     `%20` otherwise; `DB_*` instead for a PHP app whose `database_env` is `DB_*`), and checks
     `migrate` refuses without `--force` in production;
   - runs the deploy command twice (the second must do nothing);
   - starts two instances on `PORT` 3000 and 4321 with the app folder read-only: one with
     `LARAVEL_CLOUD=1`, one with only `PORT`. It probes `/up` on each from another container
     over IPv6;
   - pauses the database and checks `/up` still answers;
   - sends SIGTERM and times the shutdown, and checks the database password reached no log.

   It must pass with no failures. With `--keep` it leaves one instance running and prints
   `BASE`, `ARTISAN` and the command that removes it, so black-box tests (a conformance suite)
   can run against the Cloud-shaped instance. A failed run always cleans up.
5. **Deploy** only after the preflight passes and **the user confirms**: creating applications,
   databases and environments on Cloud costs money. Ask for each `required_env` value. Use the
   `cloud` CLI via Laravel's `deploying-to-cloud` skill:
   - create the application from the repository, with the region the user picks;
   - set build, deploy (`migrate --force`) and start commands from `laravel-cloud.json`;
   - attach a Postgres database (it injects `DATABASE_URL`, or `DB_*` for Laravel PHP);
   - set the `env` and `required_env` values and any secrets;
   - point the startup and readiness checks at `/up`;
   - deploy.
6. **Verify on Cloud:** `GET https://<app>/up` is 200; run the app's smoke checks over HTTPS; read
   the deployment and application logs for errors.

## What the preflight can't prove

- Cloud's actual images, proxies and probes. It imitates them from the docs; the first real
  deploy is the final check.
- Whether Cloud sets `LARAVEL_CLOUD` for an app it doesn't recognise as Laravel. The docs don't
  say; that is why `laravel-cloud.json` sets it and a set `PORT` alone is enough to listen.
- Whether Cloud really sends a space in a database password as `+`. Laravel Go and Rust convert
  it on Cloud, so the apps do too; no Cloud doc says so.
- Plain PHP (no Laravel) on Cloud's PHP web server is the least documented path: the docs say
  "other PHP applications use the PHP runtime" but give no guide. The preflight serves PHP with
  `php -S` (with `PHP_CLI_SERVER_WORKERS=4`), not Cloud's server. Check the first deploy closely.
- TLS: the preflight's Postgres uses a self-signed certificate with `sslmode=require`, which
  doesn't verify certificates. If the app uses `verify-full`, check the first real deploy.
- PHP instances run with `--init` because `php -S` ignores SIGTERM as PID 1; Cloud's PHP web
  server handles signals itself, so the shutdown check says little for PHP.
- Its read-only check is stricter than Cloud, which allows writes that are then lost. A failure
  there means state that would vanish on Cloud.
