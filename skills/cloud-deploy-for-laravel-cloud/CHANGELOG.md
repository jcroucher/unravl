# Changelog: cloud-deploy-for-laravel-cloud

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
