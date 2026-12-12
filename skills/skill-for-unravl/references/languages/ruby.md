# Ruby

Read with `../languages.md` (the shared `run` contract and caches) and `../porting.md`.

## Role map

| Role | Where |
|---|---|
| Entry point | `config.ru` (Rack) |
| Bootstrap | `bootstrap/app.rb` |
| Routes | `routes/api.rb`, `routes/web.rb` |
| Controllers | `app/http/controllers/` |
| Middleware | `app/http/middleware/` |
| Models | `app/models/` |
| Mail | `app/mail/` |
| Support | `app/support/` |
| Config | `config/app.rb` |
| Migrations | `database/migrations/*.sql` |
| Views | `resources/views/*.erb` |
| Console | `artisan` (Ruby script) → `bundle exec ./artisan <cmd>`; `app/console/` |
| Tests | `test/feature/*_test.rb` (minitest + `rack-test`) |

## Tier split

| Capability | Tier |
|---|---|
| HTTP server | component (Rack + Puma; the standard library has no HTTP server since 3.0) |
| Routing | bespoke (a small Rack app) |
| Postgres driver | component (`pg`) |
| JSON | bespoke (`json`, a default gem) |
| Password hashing | component (`bcrypt`) |
| Secure random, sha256 | bespoke (`SecureRandom`, `Digest::SHA256`) |
| Constant-time compare | `OpenSSL.fixed_length_secure_compare` or `Rack::Utils.secure_compare` |
| HTML templates (escaping) | bespoke (`erb` with every value through `ERB::Util.h`; ERB doesn't escape by default) |
| Mail | component (`mail`) |
| Tests | `minitest` + `rack-test` (dev) |

## Runtime image and version

`run` passes `BUNDLE_PATH=/app/vendor/bundle` so gems install inside the app folder.

| Local image | Version pin | Caches inside the app folder (gitignored) |
|---|---|---|
| `ruby:4.0` | `.ruby-version` (Cloud reads it, then `Gemfile.lock`, then `Gemfile`: 3.3, 3.4, 4.0; default 4.0) | `BUNDLE_PATH=/app/vendor/bundle`, `.bundle/` |

## Notes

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
