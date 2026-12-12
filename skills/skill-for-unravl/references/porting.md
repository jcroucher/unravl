# Porting: working out the Laravel way in any language

Laravel has made this move twice itself. Laravel Go and Laravel Rust are Laravel's own frameworks
for those languages, and what they kept, changed and dropped from Laravel PHP shows how Laravel
re-decides things for a new language (`laravel-differences.md` has the details). This file turns
that into rules, so an agent can work out the Laravel way in a language this skill has no file
for. It also applies inside a listed language, wherever its file is silent.

The rules below say where each comes from: **(all three)** when Laravel PHP, Go and Rust agree;
**(ports)** when the Go and Rust ports agree against PHP; **(this skill)** when it is this skill's
own reading.

## 1. What never changes

Keep these exactly, in any language. They are the decisions; the language is only how they are
carried out.

- **Behaviour on the wire** (all three): status codes, the JSON error shapes
  (`{"message": ...}`, `{"message": ..., "errors": {...}}`), the 422 `message` format, validation
  messages and rule order, `{"message": "Unauthenticated."}`, the 413 message, the `Allow` header.
  `http.md` and `validation.md` spell them out.
- **Names** (all three): route names and paths from the brief, `artisan` command names
  (`migrate`, `migrate:fresh`, `migrate:rollback`, `user:create`), environment keys (`APP_ENV`,
  `APP_DEBUG`, `APP_URL`, `DATABASE_URL`, `PORT`, `DB_MAX_CONNECTIONS`, `LARAVEL_CLOUD`, `MAIL_*`),
  table and column names (`users`, `created_at`, `updated_at`).
- **Roles** (all three): every app has an entry point, a bootstrap, routes, controllers,
  middleware, models, config, migrations, views (if HTML), console commands and feature tests,
  each in one known place (`languages.md`, "Roles"). The ports keep the roles and adapt the
  folder names to the language (Go's `handlers/`, Rust's `src/http/`).

## 2. What gets re-decided, and how

Some of Laravel PHP's behaviour exists only because of how PHP runs: a fresh process per
request, `php.ini`, a web server in front. A language that runs a long-lived server has none of
that, and the ports re-decide each such rule as an explicit app rule (ports):

| PHP gets it from | The ports, and this skill, decide |
|---|---|
| `post_max_size` in `php.ini` | a 2 MiB body limit, checked by the app after routing |
| one connection per PHP worker | a pool of 10 (`DB_MAX_CONNECTIONS`) |
| the web server's timeouts | the app's own request and database timeouts (`database.md`) |
| a process that ends after each request | stateless processes, graceful shutdown on SIGTERM |
| PHP's `json_encode` flags | `/` and non-ASCII written as themselves |
| headers the web server might add | `nosniff` and `X-Frame-Options` from the app, on every response |
| an invalid JSON body read as empty input | 400 "The request body is not valid JSON." |
| CSRF's 419, a Laravel-only status | 403 with `X-CSRF-Error: token-mismatch` |

The pattern, for anything not in this table: **if a Laravel PHP behaviour exists because of PHP's
runtime, replace it with an explicit rule in the app, set the way the ports set it; if they
haven't set it, choose the safer answer and label it (this skill).**

Where the ports simply *dropped* something PHP has (API resources' `data` wrapper, Sanctum-style
tokens, six-digit timestamps), this skill keeps PHP's: dropping a feature isn't a decision to
follow (`laravel-differences.md`).

## 3. Deciding anything else

For any question this skill doesn't answer, decide in this order and stop at the first that
answers it:
1. **The brief.**
2. **Laravel PHP's behaviour**, as the user of a Laravel app would see it.
3. **The ports' answer**, where PHP's behaviour comes from its runtime (section 2).
4. **The language's idiom**, but only for *how* the app does something (file names, error
   handling style, test layout), never for *what* the app answers.
5. **Your own choice**: the safer, smaller one. Write it in `DECISIONS.md` as your own, with
   the reason.

## 4. Packaging (ports)

The Go and Rust starters show what a Laravel app looks like in a compiled or packaged language:
- one entry point at the root of the module or package, named as the language expects;
- one artefact to deploy (a binary, a jar, a release, a script and its lock file);
- views and migrations shipped with it (embedded, or beside it in the artefact);
- the same executable serves and runs commands: no arguments, or `serve`, serves; `migrate`,
  `user:create` and the rest are subcommands of it (`./app migrate`, as `php artisan migrate`);
- the lock file committed, and the language version pinned in the file the language's own
  tooling reads (`go.mod`, `rust-toolchain.toml`, `.ruby-version`), never only in a README.

## 5. Tiers in a new language

Standard library first. Add one focused component only where the standard library lacks a
foundation, as Go adds a Postgres driver and Rust adds an HTTP server (SKILL.md, "Tiers"). The
usual gaps, in any language: an HTTP server or router, a Postgres driver, bcrypt or argon2, SMTP
and MIME, a template engine that escapes by default. Check each component in the language's own
registry before naming it: that it exists, is the one you mean, and is maintained (a release or
commits in the last year). Record the version and its date in `DECISIONS.md`.

## 6. The Language map

For a language with no file in `languages/`, write a `## Language map` section in
`DECISIONS.md` before any code, one line each:
- entry point, bootstrap, routes, controllers, middleware, models, config, migrations, views,
  console, tests: where each lives;
- HTTP server, Postgres driver, password hashing, secure random and sha256, constant-time
  compare, HTML escaping, mail, test runner: the tier and the library;
- local Docker image, version pin file, lock file, caches kept in the app folder;
- how the app listens on `::` and `PORT`, and how it stops on SIGTERM;
- the answer to every question in section 7, each backed by a test.

## 7. Questions to answer in every language

Each of these caught a real build out, in at least one language here. Find the answer for your
language's server, parser or driver, and write a test that shows the app behaves as `http.md`
says whatever the library does.

**Routing and HTTP**
- Does the router or server redirect `//x`, `/x/` or `/a/../b`? (Go's `ServeMux` answers 301;
  the skill says no redirects.)
- Does it decode `%FF` or `%ZZ` in a path silently, replace it, or drop it? (Laravel Go drops a
  bad pair; Laravel Rust replaces it.) The app answers 400.
- Is `HEAD` answered for `GET` routes, and `OPTIONS` with `Allow`?
- Does the server cap the request body, and at what size? Is a huge body refused before it is
  read? (Puma and PHP's built-in server each needed setting.)
- Does the server print errors or warnings into the response? (PHP's built-in server does unless
  `display_errors` is off.)
- Does a 404 or 405 from the router come out as plain text instead of the app's JSON or HTML?
  (Go's `ServeMux` and axum both needed a fallback.)
- Can the server listen on `::` and accept IPv4 too?

**Input**
- Does the JSON parser accept comments, trailing commas, `NaN`, duplicate keys, or a lone
  surrogate (`"\ud800"`), or replace invalid UTF-8? (Ruby's parser accepts comments; Go's decoder
  replaces lone surrogates.) Anything that isn't strict JSON is a 400.
- Does a URL or form decoder replace invalid UTF-8 instead of failing?
- How does the language tell a number from a string, and an integer from `1.0`?

**Database**
- Does the Postgres driver read `sslmode` from `DATABASE_URL`, and does `require` mean what it
  means in libpq (encrypt, don't verify)? (Rust's driver needed mapping.)
- Does it accept `statement_timeout` or a connect timeout in the URL, or silently replace it?
  (PHP's driver replaced the connect timeout with its own 30 seconds.)
- Does waiting for a free pool connection count against the request's time limit?
- Is an advisory lock held on one connection, or lost because the pool handed out another?

**Security**
- Does the template engine escape by default? (ERB doesn't; Go's `html/template` does.)
- Is the comparison function constant-time, and what does it do with inputs of different
  lengths?
- Does the bcrypt library truncate at 72 bytes or raise an error?
- Do cookies marked `Secure` get sent over plain HTTP in tests? (They don't; tests need their
  own cookie handling, or `APP_ENV=testing` over http.)
- Does any library put the database password in an error message? (Drivers do; `errors-logging.md`.)

**Running**
- Does `PORT` from the environment reach the server, and does the server stop within a few
  seconds on SIGTERM?
- Does the build work from a clean copy, with no `.env`, as a non-root user?

## 8. When the language isn't a Laravel Cloud runtime

Everything above still applies; only deployment changes. The app follows "Production shape" in
SKILL.md (any host that runs a container or a process with `PORT` and `DATABASE_URL`), and
`DECISIONS.md` says the target isn't Laravel Cloud. The `cloud-deploy-for-laravel-cloud` skill
names the runtimes Cloud supports.
