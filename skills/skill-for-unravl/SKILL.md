---
name: skill-for-unravl
description: Unravl, an experiment that writes Laravel's decisions as a skill instead of using a framework, for apps in PHP, Go, Rust, Ruby or another language. Use only when the user asks for Unravl or skill-for-unravl by name, asks to build an app with Laravel's conventions but without the Laravel framework, or works on an app whose DECISIONS.md names skill-for-unravl (adding a capability, upgrading it through the CHANGELOG). Do not use when the user wants a real Laravel app: for that, use Laravel itself.
license: MIT
metadata:
  status: proof of concept, for discussion, not production
  version: 0.6.0
---

# Unravl: Laravel's decisions, as a skill

Unravl is an independent experiment, not made or endorsed by Laravel. "Laravel" below means
the decisions the Laravel framework makes. Apps built with this skill contain no Laravel code;
they reproduce Laravel's public behaviour (messages, formats, status codes), which this skill
spells out.

A framework is a set of decisions plus the code that carries them out. Laravel's decisions
(where things go, how routes and controllers read, how config, migrations, validation, auth and
errors behave) do not depend on PHP. This skill keeps the decisions and leaves out the code. The
agent writes the code in whatever language the app uses: Laravel's layout and names, written
with that language's own tools, and only for the capabilities the app needs.

Nothing here is PHP-specific unless it says so. `references/languages/` shows how the Laravel
shape maps onto several languages. For any other language, `references/porting.md` says how to
work the mapping out, the way Laravel's own Go and Rust frameworks did.

## Tiers

Build every capability at the lowest tier that works, and write the reason in `DECISIONS.md`.

1. **Bespoke** (default). The language and its standard library, plus code the app owns. Follow
   the capability's reference: it describes the behaviour, not an implementation.
2. **Component.** One focused, well-known library where the problem is hard to get right by
   hand, or where the language's standard library lacks a foundation (an HTTP server in Rust,
   a Postgres driver in Go). Typical cases: HTTP/1.1 parsing, database drivers, SMTP and MIME,
   crypto beyond the platform's hashing and secure random, timezones, rich ORMs.
3. **Framework.** A full framework in that language (`laravel/laravel` for PHP, or the
   language's nearest equivalent) when the app genuinely needs most of the checklist at full
   depth. Say so and stop using this skill.

What counts as bespoke depends on the language. Go's standard library has an HTTP server with
routing; Rust's has neither an HTTP server nor a database driver; PHP has a built-in dev server
and PDO. The decision stays the same; where the tier line falls moves.

## Step 0: Version

Record the skill version you followed (`metadata.version` above) at the top of `DECISIONS.md`
(written in Step 2): `Skill: skill-for-unravl 0.6.0`. To bring an existing app up to date, read
`CHANGELOG.md` from the app's recorded version to this one and apply each entry's "Upgrade" steps,
then update the line.

## Step 1: Language

Use the language the user names or the repo already uses. If neither, ask. Then read
`references/languages.md` (what every language shares) and `references/porting.md` (how Laravel
re-decides things for a language). If `references/languages/` has a file for the language, read
it too. If not, write a "Language map" in `DECISIONS.md` as `porting.md` describes, before any
code.

## Step 2: Intake (before any code)

Work out what the app needs. Ask the user only about what the brief leaves unclear. Mark each
line **yes / no / later**:

| Capability | Reference |
|---|---|
| HTTP server (stdlib or one library; see `languages.md`) | `references/http.md` |
| HTTP routing and controllers | `references/routing.md`, `references/http.md` |
| Responses: JSON API, HTML pages, or both | `references/http.md`, `references/views.md` |
| Database and models | `references/database.md` |
| Migrations (needs console commands) | `references/migrations.md` |
| Validation | `references/validation.md` |
| Login with sessions (browser users; brings password hashing) | `references/auth-session.md` |
| API tokens (machine clients) | `references/auth-tokens.md` |
| CSRF protection (needed with sessions + forms) | `references/csrf.md` |
| Mail | `references/mail.md` |
| Queues / background jobs | `references/queues.md` |
| Cache | `references/cache.md` |
| Console commands (`artisan`) | `references/console.md` |
| Config and `.env` | `references/config.md` |
| Errors and logging | `references/errors-logging.md` |
| Tests | `references/testing.md` (always yes) |
| Deployment target (Laravel Cloud: also use the `cloud-deploy-for-laravel-cloud` skill) | "Production shape" below |

Things not on the list (uploads, scheduling, websockets, search, i18n...) follow the same tiers:
bespoke if small, one component if hard, and a row in `DECISIONS.md` either way.

Write `DECISIONS.md` at the app root before writing code:

```markdown
# Decisions
Skill: skill-for-unravl 0.6.0
Brief: <one sentence on what the app is>
Language: Go 1.27, runtime image golang:1
Target: Laravel Cloud (not yet deployed)

| Capability | Needed | Tier | Library | Why |
|---|---|---|---|---|
| Routing | yes | bespoke | - | net/http ServeMux handles method + path patterns |
| Database | yes | component | github.com/jackc/pgx/v5 | stdlib has database/sql but no Postgres driver |
| Mail | no | - | - | nothing to send |
```

`DECISIONS.md` is the app's lock file for decisions. Every dependency in the language's manifest
(`composer.json`, `go.mod`, `Cargo.toml`, `package.json`, `pyproject.toml`) needs a row. Every
"no" is a decision too: it is what keeps the app small.

## Step 3: Compose

For each "yes", read its reference and build the behaviour it describes, in the language's
idioms. Read only the references for capabilities marked yes. Write what the app uses and
nothing more: no unused helpers, no extension points without a second user.

## The Laravel shape (every language)

A Laravel developer should open the app, in any language, and know where everything is. These
are roles; each file in `references/languages/` gives their file or module names for that
language, and `porting.md` says how to choose them for any other.

| Role | Laravel | What it holds |
|---|---|---|
| Entry point | `public/index.php` | Builds the app and serves requests. A few lines. In compiled languages, one executable that serves and runs console commands (see "Production shape"). |
| Bootstrap | `bootstrap/app.php` | The one place things are wired: config, DB, router, middleware. Returns an app that tests can call in-process. |
| Routes | `routes/web.php`, `routes/api.php` | Verb + path → controller action, in one readable list. |
| Controllers | `app/Http/Controllers` | One per resource. Actions named `index, show, create, store, edit, update, destroy`. |
| Middleware | `app/Http/Middleware` | Wraps handlers: auth, CSRF, sessions. |
| Models | `app/Models` | One per table: the queries the app runs. |
| Support | (in `vendor/` for Laravel) | The bespoke core: request/response helpers, validator, migrator... only what was chosen. |
| Config | `config/*.php` + `.env` | Typed config read from env once at startup. |
| Migrations | `database/migrations` | Timestamped files, run once each, in order. |
| Views | `resources/views` | Templates with escaping on by default. HTML apps only. |
| Console | `artisan` | `group:action` commands, e.g. `migrate`, `user:create`. PHP: `php artisan <cmd>`; Ruby: `bundle exec ./artisan <cmd>`; compiled languages: `./app <cmd>`. |
| Tests | `tests/Feature`, `tests/Unit` | HTTP-level tests against the in-process app. |

Behaviour that is the same in every language:
- URLs and routes read like Laravel: `GET /posts/{id}` → `PostController.show`.
- Tables plural snake_case (`posts`), models singular (`Post`), `id` integer primary key,
  `created_at`/`updated_at` columns (unless a reference says otherwise).
- Emails are stored trimmed and lowercased and looked up the same way (this skill's choice, so
  `Ann@example.com` and `ann@example.com` are one user in every language).
- JSON responses follow API Resources: one record → `{"data": {...}}`, a list →
  `{"data": [...]}`; fields snake_case; timestamps as ISO 8601 UTC strings in Laravel's format,
  `2026-12-09T01:23:01.000000Z`. Create → 201 with the record; delete → 204 with no body.
- Failed validation: 422 JSON `{"message": "...", "errors": {"field": ["..."]}}` for APIs;
  redirect back with errors and old input for HTML.
- Redirects are 302, as Laravel's `redirect()` and `back()` are: after a successful form POST,
  and from auth middleware.
- Records reachable by a public link without logging in use a random slug in the URL, not the
  sequential id.
- Route matching comes first, then middleware: an unknown path is 404 and a wrong verb is 405
  (with an `Allow` header) even without credentials. Every GET route answers HEAD.
- Where apps in different languages could reasonably differ (HEAD and OPTIONS, the `Allow`
  header, id parsing, the `Authorization` header, malformed input, URL rules, error order, JSON
  key order), the references say exactly what to do: follow them to the letter. "Exact
  behaviour at the edges" in `http.md` is the list. They follow Laravel PHP, except where
  Laravel Go and Laravel Rust both do otherwise; `references/laravel-differences.md` lists the
  places the skill differs from Laravel PHP, with what each Laravel does, and why.
- 401 not logged in; 403 or 404 for someone else's record (404 when its existence is private);
  404 unknown route or missing record; 405 wrong verb; 403 bad CSRF token; 500 with no details
  unless debug is on. JSON apps answer errors as `{"message": "..."}`.
- Config and secrets from the environment (`.env` locally, never committed); `.env.example`
  committed with every key and safe defaults; debug off by default.

## Production shape (every language, any host)

These follow Laravel Cloud's docs and Laravel's own Cloud starters (`laravel/cloud-starter-laravel`,
`cloud-starter-laravel-go`, `cloud-starter-laravel-rust`; where they differ, the Go and Rust
starters, which are the closest to an app that isn't Laravel PHP), stated as behaviour. They make
an app deployable to Laravel Cloud, and to most container hosts, without changes.

- **One executable, Laravel's console shape.** Compiled languages build one binary, named `app`
  by default. With no arguments (or `serve`) it serves; with a command name it runs that
  command: `./app migrate --force`, `./app user:create ann@example.com Ann`. PHP keeps
  `public/index.php` for serving and `php artisan <command>` for commands. Ruby serves
  `config.ru` with `bundle exec ./artisan serve` and runs `bundle exec ./artisan <command>`.
- **Where it listens.** Default `127.0.0.1:8000`. On a host, listen on all interfaces including
  IPv6 (`::`; Laravel Cloud's network and its probes use IPv6) and on the port in `PORT`. "On a
  host" means `PORT` is set, or `LARAVEL_CLOUD` is true: `1`, `true`, `on` or `yes`, in any case, as
  Laravel Go and Laravel Rust read it. (Laravel PHP's `laravel_cloud()` accepts only `1`.)
  Laravel Cloud's docs don't say whether apps it doesn't recognise as Laravel get the variable,
  so the deploy skill sets `LARAVEL_CLOUD=1` itself, and `PORT` alone is enough to listen (this
  skill's own rule: Laravel Go and Rust ignore `PORT` unless `LARAVEL_CLOUD` is set). A
  missing or invalid `PORT` keeps 8000 rather than crashing. `SERVER_HOST` and `SERVER_PORT`, when
  set, win over both (as in Laravel Go and Laravel Rust).
- **Health route `/up`.** `GET /up` answers 200 (a short HTML or JSON body). No auth, no
  session, no database, no CSRF: it says the process is up, so a database blip doesn't take
  instances out of service. On Laravel Cloud, point the startup and readiness checks at it.
- **Database from `DATABASE_URL`.** Postgres by default, as in the Go and Rust starters (Laravel
  Cloud gives every app except Laravel PHP a `DATABASE_URL`):
  `postgres://user:pass@host:5432/db`. When `LARAVEL_CLOUD` is true, a `+` in the URL's
  user or password means a space: turn it into `%20` before parsing, as Laravel Go and Rust do.
  Elsewhere a `+` is a plus.
  PHP apps also accept Laravel's `DB_CONNECTION`, `DB_HOST`, `DB_PORT`, `DB_DATABASE`,
  `DB_USERNAME`, `DB_PASSWORD` (and Laravel's `DB_SSLMODE`) when `DATABASE_URL` is unset,
  because Cloud gives Laravel PHP apps the first six. Honour `sslmode`: hosted Postgres needs TLS. Connect lazily, on
  first query, and never let a request hang on the database (`database.md`, timeouts). SQLite only
  for an app that will always run on one machine with a persistent disk (record it); never on
  Laravel Cloud.
- **Stateless processes.** Nothing that must survive a restart or be shared between instances
  is written to local disk: sessions, cache and queues go in the database; uploads go to object
  storage; logs go to stderr (`LOG_CHANNEL=stderr`; Cloud collects stdout and stderr). The app
  must run with its own folder read-only.
- **Migrations are a deploy step.** `migrate --force` runs once per deploy, never in the start
  command. With `APP_ENV=production`, `migrate`, `migrate:fresh` and `migrate:rollback` refuse to
  run without `--force` and exit 1. (Laravel asks for confirmation instead, and cancels when
  nobody can answer; a deploy never can.)
- **Behind a proxy.** If the app uses the client IP or the request scheme (rate limits, secure
  cookies, absolute URLs), trust `X-Forwarded-For` (its last entry) and `X-Forwarded-Proto` on
  Laravel Cloud. An app that uses neither records "no" for it.
- **Graceful shutdown.** On SIGTERM stop accepting connections, finish requests in progress, exit
  within 20 seconds (`SERVER_SHUTDOWN_TIMEOUT`).
- **No `.env` needed.** Production runs on real environment variables and safe defaults
  (`APP_ENV=production`, `APP_DEBUG=false`). Cloud writes a `.env` only for Laravel and Symfony
  apps; others get process variables. `.env` is a local-development convenience.

## The `run` contract

Every app has an executable `run` script at its root that uses Docker, so nobody installs a
toolchain and every app, in any language, is driven the same way:

```
./run install          fetch dependencies (and copy .env.example to .env if missing)
./run serve            serve on http://localhost:${PORT:-8000}
./run test [args]      run the test suite against a separate test database
./run artisan <cmd>    run a console command: ./run artisan migrate, ./run artisan user:create ...
```

`./run` starts a Postgres container for the app (`postgres:18`, its own Docker network and
volume, one database for the app and one for tests) and passes `DATABASE_URL`. `serve` sets
`SERVER_HOST=0.0.0.0` inside the container and publishes host `${PORT:-8000}`. Build artefacts and
dependency caches stay inside the app folder in gitignored directories (`.cache/`, `target/`,
`vendor/`, `bin/`), so repeated runs are fast and nothing is owned by root.
`references/languages.md` has a skeleton `run` script; each language file has its image.

`./run serve` is a development server. Production is described by "Production shape" above;
Laravel Cloud specifics live in the `cloud-deploy-for-laravel-cloud` skill.

## Non-negotiables

These hold at every tier and in every language, and are not traded for fewer lines:
- SQL only through parameterised queries. Never build SQL from input. Identifiers come from code.
- Passwords (when users have them) hashed with a slow, salted algorithm from the platform or one
  vetted library (bcrypt or argon2id). Never stored or logged in plain text.
- Escape all HTML output by default. Raw output only for HTML the app built itself.
- CSRF token on every state-changing form when sessions are used.
- Session id regenerated on login; cookies `HttpOnly`, `SameSite=Lax`, `Secure` outside local.
- Tokens from a cryptographically secure random source, stored hashed (sha256), compared in
  constant time with the platform's or a vetted library's comparison, never a hand-written loop.
- Never write credentials to a log: drivers put the connection URL, password included, in their
  error messages; remove it before logging (`errors-logging.md`).
- Check ownership on every record a user can reach by id.
- Public routes (no login, no token) that write or send something: a request may create a
  record, but never change or delete one it hasn't proved it owns. A value the visitor typed (an
  email, a name) is not proof; a secret the app issued is (`cache.md`, "Public forms"). Throttle
  each such route per client IP, and send mail they trigger only to addresses the app already
  holds, never to one typed into the form.
- Tests for every route and every rule above that applies. Tests run on every change.

## Rules for libraries

- No dependency without a `DECISIONS.md` row saying why the bespoke tier is not enough.
  The language runtime and its built-in extensions need no row. Transitive dependencies are
  covered by the row of the direct dependency that brings them; say roughly how many.
- Prefer one focused library over a framework or meta-package.
- Check the library exists in the language's registry, is the one you mean, and is maintained
  before adding it. Agents invent plausible package names; never install a name you have not
  verified.
- Turn off features you don't use (Cargo features, optional extras) and note it.
- Dev-only tools go in the dev section and still get a row.
- Commit the lock file.

## Step 4: Verify

- `./run test` passes.
- Exercise each route once over real HTTP (`./run serve` + curl or a browser) and check the
  status codes above, and the edge cases in `http.md`.
- Every dependency in the manifest has a `DECISIONS.md` row, and no "no" capability has code.

## Growing the app

When a new need arrives, do intake for that one capability: add or update its row in
`DECISIONS.md`, read its reference, build it at the lowest tier that works, add tests. If the app
reaches for the framework tier for most of the checklist, say so: at that point a framework is
the better choice, and this skill has done its job by making that a decision rather than a default.
"Most of the checklist" is a judgment, not a count; an app that needs sessions, CSRF, mail and
throttling as well as the basics should record in `DECISIONS.md` why it stayed bespoke.
