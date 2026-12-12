# Elixir

Read with `../languages.md` (the shared `run` contract and caches) and `../porting.md`.

Written from the documentation, Hex and probes run in `elixir:1.20`, checked on 12 December 2026.
No app in this repo has been built in Elixir. **Not a Laravel Cloud runtime:** deploy as a
container anywhere ("Production shape" in SKILL.md).

## Role map

| Role | Where |
|---|---|
| Entry point | `lib/app/application.ex` (the OTP application starts the server and the pool) |
| Bootstrap | `lib/app/bootstrap.ex` |
| Routes | `lib/app/routes/api.ex`, `lib/app/routes/web.ex` (`Plug.Router`) |
| Controllers | `lib/app/http/controllers/` |
| Middleware | `lib/app/http/middleware/` (plugs) |
| Models | `lib/app/models/` (structs) |
| Mail | `lib/app/mail/` |
| Support | `lib/app/support/` |
| Config | `config/runtime.exs` (reads the environment at boot) and `lib/app/config.ex` |
| Migrations | `priv/database/migrations/*.sql` |
| Views | `priv/views/*.eex` |
| Console | `lib/app/console/`: in a release, `bin/app eval 'App.Console.main(["migrate"])'`; locally `mix app migrate` |
| Tests | `test/feature/*_test.exs` (ExUnit) |

## Tier split

| Capability | Tier |
|---|---|
| HTTP server | component: Bandit (the BEAM's own `:httpd` isn't meant for this) |
| Routing | component: Plug (`Plug.Router`), the interface Bandit serves |
| Postgres driver | component: Postgrex (pool through DBConnection) |
| JSON | bespoke: the built-in `JSON` module (Elixir 1.18+) |
| Password hashing | component: `bcrypt_elixir` (a C NIF: the build image needs a C compiler) |
| Secure random, sha256 | bespoke (`:crypto.strong_rand_bytes/1`, `:crypto.hash(:sha256, x)`) |
| Constant-time compare | `Plug.Crypto.secure_compare/2` (comes with Plug) |
| HTML templates (escaping) | component: EEx compiled with `Phoenix.HTML.Engine` from `phoenix_html` (no Phoenix needed). Plain EEx doesn't escape |
| Mail | component: Swoosh with its SMTP adapter (`gen_smtp`, last release May 2025; record the date) |
| Tests | bespoke (ExUnit + `Plug.Test`) |

## Runtime image and version

| Local image | Version pin | Caches inside the app folder (gitignored) |
|---|---|---|
| `elixir:1.20` (OTP 29) | `elixir: "~> 1.20"` in `mix.exs`, and `.tool-versions` | `MIX_HOME=/app/.cache/mix`, `HEX_HOME=/app/.cache/hex`, `deps/`, `_build/` |

Lock file: `mix.lock`. Package with `mix release`.

## Notes

- **Plug.Router traps:**
  - Empty segments are dropped, so `/hello/` **and** `//hello` both match `get "/hello"`. A
    trailing slash is fine (`http.md`), but `//` must be a 404: check `conn.request_path` in a
    plug before the router.
  - `..` isn't resolved; `%FF` stays raw in `path_info`. Check both in that plug.
  - `HEAD` on a `get` route is a 404 unless `plug Plug.Head` comes first.
  - Bandit has no body limit of its own; `Plug.Conn.read_body` and `Plug.Parsers` default to
    8,000,000 bytes: pass `length:` with the skill's 2 MiB.
  - Bandit sends no `Server` header. Listen on `ip: {0, 0, 0, 0, 0, 0, 0, 0}` (dual-stack on
    Linux). On SIGTERM the release stops the application; ThousandIsland drains connections for
    up to 15 s by default.
- **Postgrex** has no URL option: parse `DATABASE_URL` with `URI.parse` (both schemes,
  credentials percent-decoded). `pool_size` defaults to **1**: set it from `DB_MAX_CONNECTIONS`.
  `ssl: true` verifies the certificate and host, unlike libpq's `require`: map
  `sslmode=require` to TLS without verification and `verify-full` to `ssl: true`. Statement
  timeout: `parameters: [statement_timeout: "10000"]`; `:timeout` defaults to 15 s.
- **`JSON` (and Jason) keep the first of two duplicate keys**, where Laravel PHP keeps the last:
  keep the last (a custom decoder through `JSON.decode/3`), or reject duplicates as a 400, and
  write which in `DECISIONS.md`. Both reject comments and lone surrogates.
- **bcrypt_elixir** silently truncates at 72 bytes: validate the byte length first.
- **Tests:** `Plug.Test.conn/3` calls the router in-process; ExUnit with `async: false` for tests
  that share the database.

## Production

`mix release` on the `elixir:1.20` image, run as `bin/app start`, listening on `::` and `PORT`;
the deploy step runs the migrate command through `bin/app eval`.
