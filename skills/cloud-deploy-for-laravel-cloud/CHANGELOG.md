# Changelog: cloud-deploy-for-laravel-cloud

## 0.4.0

- Laravel Cloud's other runtimes: `node`, `bun`, `deno` and `python` in `laravel-cloud.json`,
  the contract table and the preflight. The preflight checks the lock file that picks the
  JavaScript runtime (and warns about a second one), `engines.node`, the Python version
  (`.python-version`, then `requires-python`), and installs as Cloud does (`npm ci`, `uv export`
  then pip, or pip).
- The `LARAVEL_CLOUD` instance now gets `DATABASE_URL` with the `postgresql://` scheme, as Cloud's
  docs write it; the `PORT`-only instance keeps `postgres://`, so apps must accept both.
- A runtime Cloud doesn't run (Java, Kotlin, C#, Elixir, ...) is refused with that message.

Upgrade: make sure the app reads both `postgres://` and `postgresql://` URLs; re-run the
preflight.

## 0.3.0

- Requires skill-for-unravl 0.5.0.
- `laravel-cloud.json` sets `LARAVEL_CLOUD=1` in `env`: Cloud may not set it for apps it doesn't
  recognise as Laravel.
- The preflight's database password contains a space, sent as `+` to the `LARAVEL_CLOUD`
  instance and the deploy command and as `%20` to the `PORT`-only instance, so the `+` rule is
  tested. PHP runs `php -S` with 4 workers. Ruby versions written `ruby-3.4.1` are read.
  A Ruby app's `bin/` is copied; only Go's `bin/app` build output is skipped.
- `DECISIONS.md` says "Target: Laravel Cloud" until a real deploy has happened.
- Corrected: Laravel Go and Rust accept `LARAVEL_CLOUD` of `1`, `true`, `on` or `yes`; only
  Laravel PHP needs `1`. Cloud's default checks open a TCP connection to `PORT`.

Upgrade an app: add `"LARAVEL_CLOUD": "1"` to `env` in `laravel-cloud.json`, change
"Deploys to" to "Target" in `DECISIONS.md`, and run the preflight.

## 0.2.0

- Renamed from `laravel-cloud-deploy`. Ruby support. `required_env` placeholders.

## 0.1.0

- First version: the contract table, `laravel-cloud.json`, the preflight.
