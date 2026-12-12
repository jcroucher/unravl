# Decisions
Skill: skill-for-unravl 0.5.2
Brief: A token-authenticated JSON API where each user lists, adds and deletes their own bookmarks; users and tokens are created from the command line.
Language: PHP 8.4 (8.4.28), runtime image php:8.4-cli + pdo_pgsql (local image `bookmarks-api-php`), Composer via composer:2
Target: Laravel Cloud (not yet deployed)

| Capability | Needed | Tier | Library | Why |
|---|---|---|---|---|
| HTTP server | yes | bespoke | - | `php -S` serves `public/index.php` locally (`php artisan serve` applies the listening rules); on Cloud the platform's PHP web server serves it |
| Routing and controllers | yes | bespoke | - | three API routes plus `/up`: a small `(method, pattern, action)` table in `app/Support/Router.php` |
| Responses | yes (JSON only) | bespoke | - | `json_encode`; errors for non-JSON clients outside `/api/` get a tiny escaped HTML page built in the exception handler (no views) |
| Database and models | yes | bespoke | - (PDO `pdo_pgsql`, a PHP extension) | Postgres via `DATABASE_URL` (or Laravel's `DB_*`); the brief allows SQLite, but the skill's default is Postgres and Laravel Cloud doesn't support SQLite |
| Migrations | yes | bespoke | - | `database/migrations/*.php` returning up/down SQL; `migrate`, `migrate:rollback`, `migrate:fresh`, advisory lock |
| Validation | yes | bespoke | - | rules used: `required`, `string`, `array`, `url`, `max` (url, title, tags, tags.*, and the `tag` query parameter) |
| Login with sessions | no | - | - | API clients only; users have no password, so password hashing is also "no" |
| API tokens | yes | bespoke | - | Sanctum-shaped `personal_access_tokens`, `random_bytes`, `hash('sha256')`, `hash_equals` |
| CSRF | no | - | - | token-only API, no cookies |
| Mail | no | - | - | nothing to send |
| Queues | no | - | - | nothing runs in the background |
| Cache | no | - | - | nothing worth caching |
| Console commands | yes | bespoke | - | `php artisan`: `list`, `serve`, `migrate`, `migrate:rollback`, `migrate:fresh`, `user:create`, `token:create` |
| Config and `.env` | yes | bespoke | - | a small `.env` loader; `config/app.php` builds the typed config array once |
| Errors and logging | yes | bespoke | - | one handler in `app/Support/ExceptionHandler.php`; logs to stderr; credentials redacted |
| Tests | yes | component (dev) | phpunit/phpunit ^13.5 (dev; 13.5.2 locked, plus 26 transitive dev packages: PHPUnit's own `phpunit/*` and `sebastian/*`, `nikic/php-parser`, `myclabs/deep-copy`, `phar-io/*`, `staabm/side-effects-detector`) | PHP has no built-in test runner; PHPUnit 13 is the newest major whose PHP constraint accepts the pinned 8.4.28 |
| Deployment target | yes | - | - | Laravel Cloud: `laravel-cloud.json`, checked with the cloud-deploy-for-laravel-cloud preflight |
| Database pool | no | - | - | one lazy connection per PHP request/worker, as Laravel PHP |
| Proxy trust (`X-Forwarded-*`) | no | - | - | the app uses neither the client IP nor the scheme |
| Graceful shutdown | n/a in-app | - | - | PHP doesn't own the server: Cloud's PHP web server handles SIGTERM; locally `./run serve` runs with `--init` so `docker stop` ends `php -S` promptly |
| Pagination | no | - | - | the brief asks for the whole list, newest first |

## Choices where the skill or brief left room
- **Database engine: Postgres, not SQLite.** The brief says SQLite is fine; the skill says Postgres by default and never SQLite on Laravel Cloud, and the task includes the Cloud preflight.
- **Field rules.** `url`: required, string, url (http/https only, as `validation.md`), max 2048 characters. `title`: optional string, max 255. `tags`: optional list; each item required, string, max 50 characters ("short strings"); no limit on the number of tags (the 2 MiB body cap bounds it); tags are stored as given (order kept, no de-duplication, case kept). `?tag=`: optional string, max 50; an exact, case-sensitive match on one tag.
- **Non-string on a string field.** A number, boolean, list or object given for `url`, `title`, a tag or `?tag=` gets only "must be a string." and that field's other rules are skipped (the skill's "wrong shape" rule, applied to every non-string; Laravel PHP would also run `url`).
- **Ids too large for a signed 64-bit integer** don't match the `{id}` route pattern at all, so they are a 404 before auth, like `abc` or `+5`.
- **Someone else's bookmark** is a 404 `{"message": "Not Found"}`, the same as a missing one (its existence is private).
- **Input source for `store`.** As Laravel's `$request->all()`: query parameters merged with the JSON body, body wins.
- **Input parsing happens for every route except `/up`**, after auth, so a malformed query string is a 400 on `DELETE` too, and `/up` is never a 400.
- **`/up`** answers `{"status": "up"}` as JSON (the app has no views).
- **Listening rules in PHP.** PHP can't choose its own listen address; `php artisan serve` computes it (SERVER_HOST/SERVER_PORT > PORT or LARAVEL_CLOUD → `::` and PORT > 127.0.0.1:8000) and starts `php -S`; `./run serve` uses it. On Cloud the platform serves.
- **statement timeout.** Set with `SET statement_timeout` after connecting (not the `options` startup parameter, which some poolers refuse). A `statement_timeout` query parameter in `DATABASE_URL` overrides `DB_STATEMENT_TIMEOUT`; a `connect_timeout` in the URL overrides `DB_CONNECT_TIMEOUT` and is passed as PDO's `ATTR_TIMEOUT`, because pdo_pgsql appends its own `connect_timeout` (30 s by default) to the DSN.
- **`php -S` is started with `-d display_errors=0`** (`php artisan serve` and `laravel-cloud.json`'s preflight start). The php:8.4-cli image has no php.ini, so PHP prints its own "POST Content-Length exceeds the limit" warning (bodies over `post_max_size`, 8 MiB, above twice the app's cap) into the response before the app runs; `ini_set` in `public/index.php` is too late for that. With it off, the app answers its own 413. `public/index.php` also turns `display_errors` off and `default_mimetype` off (no `Content-Type` on a 204).
- **Status lines.** `php -S` doesn't know 422 ("Unknown Status Code"), so responses send their own reason phrase.
- **Oversized headers.** No app-level limit: `php -S` accepts about 70 KB of headers and closes the connection somewhere below 200 KB; anything it accepts is handled normally (a 401 without a token).
- **Laravel Cloud.** `laravel-cloud.json` records the settings; `database_env` is `DATABASE_URL` (Laravel's `DB_*` variables also work when it is unset). No `required_env`: the app builds no absolute URLs, so it reads no `APP_URL`.
