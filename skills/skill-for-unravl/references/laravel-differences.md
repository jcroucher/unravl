# How this skill compares with Laravel PHP, Laravel Go and Laravel Rust

The rule: follow Laravel PHP, except where Laravel Go and Laravel Rust (Laravel's own frameworks
for those languages) both do something else; then follow them. Laravel re-decides some things per
language, and for apps that aren't PHP, the ports are the closer guide. Anything none of them does
is this skill's own choice. The tables below list the differences that were checked; a few more
rules are labelled as this skill's own where they appear in the references, and are not compared
here.

**How this was checked.** On 9 December 2026, against laravel/laravel 13.11.0 with
laravel/framework 13.45.0 (PHP 8.4, Postgres 18), Laravel Go (commit 8f2bff5) and Laravel Rust
(commit 340dab7), each run in Docker and sent real requests. A few rows rest on reading code or
docs instead: Laravel PHP's `Allow` format, the `PORT` and `LARAVEL_CLOUD` rows, the pool size (both ports' code), the email and login-throttling rows
(Fortify v1.45.0, the starter kits), Laravel Rust's migration lock (its docs) and the API-token
row (both ports' docs). Recheck when any of them releases a new version.

## Where the ports agree with each other, not with Laravel PHP: this skill follows the ports

| What | Laravel PHP | Laravel Go | Laravel Rust | This skill |
|---|---|---|---|---|
| Body-size check, relative to routing | before routing (global `ValidatePostSize`) | after routing | after routing (a fallback route counts as a match) | after routing |
| Body-size limit | PHP's `post_max_size` | 2 MiB | 2 MiB | 2 MiB |
| Body that isn't valid JSON | treated as empty input, so a 422 | 400 "The request body is not valid JSON." | 400 "Invalid JSON body: " plus the parser's error | 400, Go's message |
| CSRF failure | 419 "Page Expired" | 403, `X-CSRF-Error: token-mismatch`, "CSRF token mismatch." | the same | the same |
| `/` and non-ASCII in JSON output | escaped (`\/`, `\u00e9`) | written as themselves | written as themselves | written as themselves |
| `Authorization: Basic x, Bearer y` | `bearerToken()` returns `y` | no token: 401 | no token: 401 | 401 |
| `X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN` | neither, by default | on every response | on every response except `/up` | on every response |
| `Allow` header | route order; `,` on OPTIONS, `, ` on 405 | alphabetical, `, `, `HEAD` with `GET` | the same | the same |
| `LARAVEL_CLOUD` values that count as true | `1` only (`laravel_cloud()`) | `1`, `true`, `on`, `yes`, any case | the same | the same |
| Default database pool size | not applicable (one connection per PHP worker) | 10, `DB_MAX_CONNECTIONS` | the same | the same |

The 413 message, "The POST data is too large.", is the same in all three.

## Where all three agree, and so does this skill

- The 422 `message`: the first error, plus " (and 1 more error)" or " (and N more errors)",
  counting messages, not fields. ("The given data was invalid." was the message before
  Laravel 9.)
- Any number of trailing slashes is ignored, with no redirect. (Laravel PHP's shipped Apache
  `.htaccess` adds a 301 redirect; `php artisan serve` and the router don't.)
- Errors under `/api/` are always JSON (Laravel PHP's skeleton sets `shouldRenderJsonWhen` for
  `api/*`); elsewhere, JSON when the most preferred `Accept` type is JSON, or for an XHR request
  that accepts anything.
- `Bearer` in any case. The 401 body is `{"message": "Unauthenticated."}`.
- `migrate` in production without `--force`, with no terminal: "Command cancelled.", exit 1.
  (Laravel asks for confirmation at a terminal; this skill refuses there too, and its message
  names `--force`.)

## Where the ports dropped something Laravel PHP has: this skill keeps PHP's

| What | Laravel PHP and this skill | Laravel Go and Laravel Rust |
|---|---|---|
| `{"data": ...}` around records | API resources wrap records in `data` | no resource layer; only paginators use `data` |
| Timestamps in JSON | always six fraction digits, `.000000Z` | as many digits as needed (`.5Z`, `.123456Z`) |
| API tokens | Sanctum: `<id>\|<secret>`, the secret stored as SHA-256 | none built in; the docs say to write a guard that stores a SHA-256 hash of the token |

Neither port has a resource or token layer, so they have no answer to follow here.

## Where they disagree, or none has an answer: this skill's own choices

| What | This skill | Laravel PHP | Laravel Go | Laravel Rust | Why |
|---|---|---|---|---|---|
| Body-size check, relative to auth | before auth (as Rust) | before (before routing too) | after auth: the body is checked when it's read | before auth | an oversized body is refused before any work |
| Empty or whitespace-only JSON body | empty input, a 422 | empty input | empty input, when validating | empty: 422; whitespace: 400 | one answer |
| Malformed input (`%ZZ`, invalid UTF-8, NUL) | 400 "Bad Request" | passed through; Postgres then silently drops everything after a NUL | a bad `%` pair dropped; NUL passed through | decoded lossily to U+FFFD | the database never gets a value the client didn't send |
| `{id}` in a path | ASCII digits only; `+5`, `-1`, `abc` are 404 | model binding passes the text to the database: `+1` and `01` find record 1; `abc` and `1.0` are a 500 on Postgres. `whereNumber()` is `[0-9]+` | `+1` finds record 1; `routing.Number` is digits only | `+5` accepted for integers | one answer in every language, and never a 500 |
| Database timeouts | 5 s to connect, 10 s per statement, a 500 within 30 s | 30 s to connect (PHP's driver default), no statement timeout | none; the 30 s route timeout answers 503 | 30 s to get a connection, then 500; no statement timeout; 30 s request timeout (503) | a request never hangs on the database |
| Lock around migrations | always, a Postgres advisory lock | only with `--isolated` (a cache lock) | always, a Postgres advisory lock | none (the docs say run it from one server) | two instances may start at once on Laravel Cloud |
| `PORT` set, `LARAVEL_CLOUD` not | listen on `::` and `PORT` | not applicable | `PORT` ignored | `PORT` ignored | Cloud's docs don't say non-Laravel apps get `LARAVEL_CLOUD` |
| HTML page for a CSRF failure | says the page expired | "Page Expired" (419) | "403 Forbidden" | "403 Forbidden" | the user needs to know to reload |
| Local mail | `.eml` files in `storage/mail` | the `log` mailer | not checked | not checked | the files open in any mail client |
| Logged mail | a summary, never the body | the `log` mailer writes the whole message | not checked | not checked | the body can hold reset links |
| Emails | stored trimmed and lowercased | as typed; Fortify lowercases once its config is published | not checked | not checked | one account per address |
| Login throttling | 5 failed attempts per email and IP per minute (Fortify's built-in limiter) | starter kits: 5 login POSTs per minute, successful ones included, 429 | not checked | not checked | a correct login never counts against the user |
| Token table | `user_id` | Sanctum: polymorphic `tokenable_type`/`tokenable_id` | none | none | one user model |
| Failed jobs | `failed_at` on the job row | a `failed_jobs` table | not checked | not checked | fewer tables |
