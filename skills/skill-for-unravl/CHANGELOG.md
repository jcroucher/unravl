# Changelog: skill-for-unravl

Apps record the version they were built with in `DECISIONS.md` (`Skill: skill-for-unravl
X.Y.Z`). The skill was named `laravel` before 0.4.0 and `skill-for-laraskill` in 0.4.x; no line
means 0.2.0. To upgrade an app,
apply every entry newer than its version, oldest first, run its tests, then update the line.
Each entry says what changed and what to do to an existing app.

## 0.6.0: the Laravel way in any language

- New `references/porting.md`: how Laravel's own Go and Rust frameworks re-decide Laravel for a
  new language, written as rules an agent can apply to any language. It covers what never
  changes, what gets re-decided and how, the order for deciding anything else, packaging, tiers,
  the "Language map" a build writes in `DECISIONS.md` for a language with no file here, and a list
  of questions every build must answer with tests. Each question comes from a real finding in
  the example apps.
- `references/languages.md` is split: it keeps what every language shares (roles, caches, the
  `run` skeleton), and each language has its own file in `references/languages/`. PHP, Go, Rust
  and Ruby move there unchanged, apart from two Go clarifications (call `mux.Handler` only to
  check for a match; `ServeMux` redirects unclean paths). New files: TypeScript (Node, Bun, Deno),
  Python, the JVM (Java, Kotlin), .NET (C#) and Elixir.
- The `run` skeleton names the Postgres volume after the app folder's full path, so two builds of
  the same app in different folders don't share a database.

Upgrade: no behaviour change. Optionally rename the `run` script's Postgres volume as the skeleton
does. Update the `Skill:` line.

## 0.5.3: public forms are throttled and can't overwrite

- New non-negotiable and `cache.md` section "Public forms": a route that needs no login or token
  and writes a record or sends mail is throttled per client IP (429 with `Retry-After`; default 10
  per minute, a choice of this skill), never changes a record on the strength of a typed value
  such as an email, and sends mail only to addresses the app already holds. Found when the RSVP
  example, rebuilt from 0.5.2, again let anyone overwrite a guest's answer and send the organiser
  unlimited mail.

Upgrade (apps with such routes; others only update the `Skill:` line):
1. Add the throttle to each public route that writes or sends, with a test for the 429.
2. Where a public submission updates an earlier one by a typed key, either make it a new record or
   a validation error, or issue a secret on creation and require it to update. Add a test.
3. Check that mail triggered by those routes goes only to addresses already in the database.

## 0.5.2: `LARAVEL_CLOUD` read as Laravel Go and Rust read it

- `LARAVEL_CLOUD` counts as true for `1`, `true`, `on` or `yes`, in any case, as in Laravel Go
  and Laravel Rust. 0.5.1 accepted only `1` and `true`.
- Wording only, no behaviour change: the examples in the references use a neutral `posts`
  domain; `csrf.md` now states the check's place in the order as `http.md` does (after route
  matching, so an unknown path is a 404); claims about the three Laravels that weren't checked
  are removed or marked as unchecked; `laravel-differences.md` gains the `LARAVEL_CLOUD` and
  pool-size rows.

Upgrade:
1. Read `LARAVEL_CLOUD` case-insensitively as true for `1`, `true`, `on` or `yes`, wherever it
   is read (listening, proxy trust, `DATABASE_URL` parsing). Add those values to the config test.

## 0.5.1: follow Laravel's own Go and Rust frameworks where they agree

0.5.0 settled each edge case, but some of its answers were this skill's own choices where
Laravel has one. This release checks every rule against Laravel 13.45, Laravel Go and Laravel
Rust (as of 9 December 2026) and applies one rule: follow Laravel PHP, except where Laravel Go
and Laravel Rust both do something else; then follow them. The new
`references/laravel-differences.md` lists what each Laravel does, wherever this skill differs
from any of them.
- The 422 `message` is the first error, plus " (and N more errors)" when there are others, as
  in all three Laravels. ("The given data was invalid." was the message before Laravel 9.)
- A body that isn't valid JSON is a 400 (Go, Rust; the message is Go's), no longer empty input
  and a 422. The input is read after auth (as both ports do), so the order is now route → 413 →
  401 → 400 → 422.
- The body cap is 2 MiB (Go, Rust), and its 413 says "The POST data is too large." (all three).
- A failed CSRF check is a 403 with `X-CSRF-Error: token-mismatch` (Go, Rust), not 419.
- Any number of trailing slashes is ignored, not just one (all three).
- JSON or HTML is decided by the client's *most preferred* `Accept` type, or an XHR request that
  accepts anything, as `expectsJson()` does; `Accept: text/html, application/json` gets HTML.
- Every response carries `X-Content-Type-Options: nosniff` and `X-Frame-Options: SAMEORIGIN`
  (Go on every response, Rust on every response except `/up`).

Upgrade:
1. Change the 422 `message` to the first error plus " (and 1 more error)" / " (and N more
   errors)", N counting every other message. Update tests that expected "The given data was
   invalid."
2. Answer a body that isn't valid JSON (syntax, invalid UTF-8, raw control characters, lone
   surrogates) with 400 `{"message": "The request body is not valid JSON."}`; an empty or
   whitespace-only body is still empty input. Read and check all input after auth, so an unauthenticated request with a
   bad body or a malformed query string (`?tag=%ZZ`) is a 401. Body size still comes before
   auth.
3. Raise the body cap to 2 MiB (2,097,152 bytes) and change the 413 message to "The POST data is
   too large." Ruby: raise Puma's `http_content_length_limit` to twice the new cap.
4. Apps with CSRF: answer a failed check with 403, the `X-CSRF-Error: token-mismatch` header, and
   `{"message": "CSRF token mismatch."}` (or the HTML page). Check it after the body size and
   before auth, keeping every form field that parsed. Update the tests that expected 419.
5. Strip all trailing slashes before routing, not just one.
6. Decide JSON or HTML by the most preferred `Accept` type (highest `q`, first on a tie), or
   `X-Requested-With: XMLHttpRequest` with `*/*` or no `Accept`; paths under `/api/` stay JSON.
7. Add `X-Content-Type-Options: nosniff` and `X-Frame-Options: SAMEORIGIN` to every response,
   errors and `/up` included.
8. Add a test for each change, run the tests, and update the `Skill:` line to 0.5.1.

## 0.5.0: renamed to Unravl; the edges pinned down; corrections

A probe of 202 edge cases against the four bookmarks builds found about 35 where they disagreed,
all in places the skill didn't specify, plus a few where an app broke a rule the skill did state.
This release specifies every one of them (`http.md`, "Exact behaviour at the edges").
- Renamed `skill-for-laraskill` → `skill-for-unravl` ("Lara-" names are discouraged by Laravel's
  trademark policy). The skill now triggers only when asked for by name or for an app that
  already uses it, never on "new laravel app".
- HEAD on every GET route; OPTIONS answers 200 with `Allow`; `Allow` is alphabetical,
  `GET, HEAD, POST`.
- Route ids are ASCII digits only (`+5`, `-1` are 404). Paths are matched as sent, with no
  redirects.
- `Authorization`: `Bearer` in any case, any number of spaces; the token's shape is checked
  before the database is touched.
- Malformed input (bad percent-encoding, invalid UTF-8, NUL characters) is a 400, never a 500.
- Query strings: `&` only, last value wins, values trimmed and validated like body fields.
- Apps without HTML forms ignore form bodies. A JSON object is never a list; only `[]` is "not
  present". Exact URL rule. Rule order within a field; list items checked even when the list
  is too long; `errors` in declared order.
- JSON keys in a fixed order; `<`, `>`, `&`, `/` and non-ASCII written unescaped.
- Errors use HTML for clients that don't want JSON, outside `/api/`, in every language.
- Database: 5-second connect and 10-second statement timeouts; a request never hangs on the
  database. JSON list columns get a `CHECK` constraint.
- Credentials are removed from error messages before they are logged.
- Secrets are compared with the platform's or a vetted library's constant-time function.
- Mail headers are encoded with the library's encoder, never by hand.
- Corrected: Laravel Go and Rust accept `LARAVEL_CLOUD` of `1`, `true`, `on` or `yes` (only
  Laravel PHP needs `1`); Laravel's `log` mailer writes the whole message; Cloud installs a
  pinned Rust toolchain; `ring` needs a C compiler too (the crate is maintained, though
  recent rustls 0.23 releases mark their `ring` provider deprecated).

Upgrade:
1. Change `Skill:` in `DECISIONS.md` to `skill-for-unravl 0.5.0`, and "Deploys to: Laravel
   Cloud" to "Target: Laravel Cloud (not yet deployed)". Rename other mentions of
   `skill-for-laraskill` in the app (README, package metadata).
2. Read `http.md` "Exact behaviour at the edges", `routing.md`, `validation.md`,
   `auth-tokens.md`, `database.md` and `errors-logging.md` again, and change the app wherever it
   differs. Add a test for each behaviour that changes.
3. Add the timeouts to the database connection and the `CHECK` constraint as a new migration.
4. Remove credentials from logged errors, with a test.
5. Replace hand-written constant-time comparisons and header encoders with the library's.
6. If the app has `laravel-cloud.json`, add `"LARAVEL_CLOUD": "1"` to its `env`
   (cloud-deploy-for-laravel-cloud 0.3.0).
7. Run the tests, `conformance.sh` if the app has one, and the deploy skill's preflight.

## 0.4.1: Ruby

- `languages.md` maps the Laravel shape onto Ruby (Rack + Puma, `pg`, `artisan` as a Ruby
  script, minitest), with Laravel Cloud's Ruby runtime (3.3, 3.4, 4.0).

Upgrade: nothing to change in existing apps; update the `Skill:` line.

## 0.4.0: renamed; corrections from review

- Renamed `laravel` → `skill-for-laraskill`, and `laravel-cloud-deploy` →
  `cloud-deploy-for-laravel-cloud`, following Laravel's trademark policy.
- Listening: Laravel's code checks `LARAVEL_CLOUD=1`, not `true`. Accept both, and treat `PORT`
  being set as "on a host" too: listen on `::` and `PORT`.
- Redirects are 302, as in Laravel (0.3 said 303 after form POSTs).
- Login throttling: 5 failed attempts per email + IP per minute (`auth-session.md`).
- Emails are stored and looked up trimmed and lowercased.
- Bootstrap errors go through the error handler and never print config values.
- Statements about Laravel corrected where the skill makes its own choice: the `--force`
  refusal, the `.eml` mail file, JSON for `/api/` paths, the simplified token table.
- Queues reserve with `FOR UPDATE SKIP LOCKED`; the cache lives in the database.
- Rust: pin the toolchain with `rust-toolchain.toml`; `RUST_TEST_THREADS` in `.cargo/config.toml`.

Upgrade:
1. Change `Skill:` in `DECISIONS.md` to `skill-for-laraskill 0.4.0`.
2. Listening rules and their tests: `LARAVEL_CLOUD` of `1` or `true`, or a set `PORT`, means
   `::` and `PORT`. Proxy trust (if the app has it) uses the same `LARAVEL_CLOUD` check.
3. HTML apps: 303 redirects become 302; apps with session login add throttling, with a test.
4. Lowercase and trim emails where they are stored and looked up.
5. PHP: catch bootstrap errors in `public/index.php` and in `artisan` (the deploy command).
6. Rust: add `rust-toolchain.toml` and `.cargo/config.toml`.
7. Apps with queues: reserve jobs with `FOR UPDATE SKIP LOCKED`. Apps with a cache: move it to
   the `cache` table.
8. Other languages: make sure errors during bootstrap go through the error handler and print no
   config values.
9. Run the tests and the deploy skill's preflight.

## 0.3.1: TLS to Postgres, smaller fixes

- The database connection honours `sslmode` in `DATABASE_URL`; hosted Postgres needs TLS.
- `migrate:fresh` drops the tables, not the `public` schema (a hosted user may not own it).
- Proxy trust only when the app uses the client IP or scheme; otherwise record "no".
- Usage lines name the program as run (`php artisan` / `./app`).
- The database connection opens lazily; tests refuse to reset a database whose name doesn't end
  in `_test`; the migration lock is held on one dedicated connection.

Upgrade:
1. Make the database driver use TLS when `sslmode` is `require` or stricter (Rust: add a TLS
   connector; PHP: pass `sslmode` into the DSN; Go/pgx: already done by the driver). Add the
   library row to `DECISIONS.md` (Go/pgx: no code change and no new row; note "TLS via pgx" in
   the existing row). Test: connect with `?sslmode=require` to a TLS-only server (the deploy
   skill's preflight does this).
2. Change `migrate:fresh` (and any test reset that drops the schema) to drop tables.
3. Connect to the database lazily (first query), so `/up` and commands that don't need it never
   connect.
4. Tests refuse to reset a database whose name doesn't end in `_test`.
5. The migration advisory lock is taken and released on one dedicated connection.
6. Update `Skill:` in `DECISIONS.md`.

## 0.3.0: production shape (deployable to Laravel Cloud)

Taken from Laravel's own Cloud starters (`laravel/cloud-starter-laravel`, `-laravel-go`,
`-laravel-rust`) and the Laravel Cloud docs. See SKILL.md, "Production shape".

Changed:
- Postgres through `DATABASE_URL` is the default database. SQLite is allowed only for apps that
  never leave one machine; Laravel Cloud doesn't support it.
- New `/up` health route.
- Listening: `127.0.0.1:8000` by default, `SERVER_HOST`/`SERVER_PORT` override, `::` and `PORT`
  when `LARAVEL_CLOUD=true`.
- Compiled languages: one `app` binary; no arguments serves, `./app <command>` runs commands. The
  old separate console binary or `artisan` subcommand goes.
- Console: `migrate`, `migrate:fresh`, `migrate:rollback` need `--force` in production.
  `migrate:fresh` (drop everything, migrate) is now required.
- Stateless processes, proxy trust on Cloud, graceful shutdown, no `.env` needed in production.
- The `run` contract starts a Postgres container; tests use their own database.

Traps when moving from SQLite to Postgres:
- `?` placeholders become `$1, $2` (Go, Rust); `LastInsertId` → `INSERT ... RETURNING id`.
- `COLLATE NOCASE` → `lower(email)` unique indexes and `ON CONFLICT (..., lower(email))`.
- `json_each` → `JSONB` with `@>`; `sqlite_master` → `information_schema` or `pg_tables`.
- Timestamps come back as timestamp types, not strings (Go's database/sql formats them as
  RFC 3339 when scanned into a string): format them explicitly.
- PHP: `ext-pdo_sqlite` → `ext-pdo_pgsql` in `composer.json`, then `composer update --lock`;
  Composer's image lacks the extension, so pass `--ignore-platform-req=ext-pdo_pgsql`.

Upgrade:
1. Add `Skill: laravel 0.3.0` and `Deploys to:` lines to `DECISIONS.md`; update the database row
   (driver library and why) and add rows for anything new.
2. Database: switch the driver to Postgres (see `references/languages.md` for the usual library
   per language) and read `DATABASE_URL` (PHP: also the `DB_*` fallback). Rewrite migrations
   in Postgres SQL (`BIGINT GENERATED BY DEFAULT AS IDENTITY` or `BIGSERIAL` ids, `TIMESTAMP(0)`
   timestamps, `JSONB` for JSON columns, `TEXT`, `BOOLEAN`). Replace SQLite-only SQL
   (`json_each`, `AUTOINCREMENT`, `datetime('now')`, `INSERT OR ...`). Keep migration file names
   (the `migrations` table records them).
3. Add `GET /up` and its test.
4. Implement the listening rules and the `+` → `%20` rule for `DATABASE_URL` on Cloud, with tests.
5. Compiled languages: merge the server and console into one binary named `app` (Go: `package
   main` at the module root, module `app`; Rust: package `app`, `src/lib.rs` + thin
   `src/main.rs`, `rust-version` in `Cargo.toml`).
6. Console: add `--force` handling and `migrate:fresh`.
7. Update `run` to the new contract (Postgres container, `SERVER_HOST=0.0.0.0` for serve, test
   database). Tests reset the test database themselves (`references/testing.md`).
8. Check that nothing writes to the app folder at runtime; logs to stderr; mail in production
   without `MAIL_DSN` goes to the log, not to files.
9. Run the tests; exercise every route over HTTP; if the app deploys to Laravel Cloud, follow the
   `laravel-cloud-deploy` skill's preflight (now `cloud-deploy-for-laravel-cloud`).

## 0.2.1: behaviour pinned down after the first cross-language builds

Builders of the 0.2.0 apps found places where the skill let them choose. These are now fixed:
- JSON timestamps use Laravel's format, `2026-12-09T01:23:01.000000Z`.
- Invalid JSON, or a JSON body that isn't an object, is treated as empty input, so validation
  answers 422 (not 400).
- Each field reports every rule it fails; message wordings for `string`, `array`, list `max`
  and `min`; an empty list item is an error for that item.
- Body over the cap: 413 `{"message": "Content Too Large"}`; 405 includes `Allow`.
- Strings are trimmed and empty strings become null (not passwords).
- `token:create <email> [name]`, name defaulting to `cli`.

Upgrade:
1. Apply each point above, with a test for each one that changes behaviour.
2. Timestamps and 400 → 422 change the API's output: tell existing clients in the release notes.

## 0.2.0: language-neutral

The skill describes Laravel's decisions as behaviour, for any language, with `languages.md`
mapping roles per language. The PHP templates were removed.

## 0.1.0: PHP proof of concept

PHP only, with copyable templates.
