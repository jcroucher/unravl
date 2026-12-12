# PHP

Read with `../languages.md` (the shared `run` contract and caches) and `../porting.md`.

## Role map

| Role | Where |
|---|---|
| Entry point | `public/index.php` |
| Bootstrap | `bootstrap/app.php` |
| Routes | `routes/api.php`, `routes/web.php` |
| Controllers | `app/Http/Controllers/` |
| Middleware | `app/Http/Middleware/` |
| Models | `app/Models/` |
| Mail | `app/Mail/` |
| Support | `app/Support/` |
| Config | `config/app.php` |
| Migrations | `database/migrations/*.php` |
| Views | `resources/views/*.php` |
| Console | `artisan` → `php artisan <cmd>` |
| Tests | `tests/Feature/` (PHPUnit) |

## Tier split

| Capability | Tier |
|---|---|
| HTTP server | bespoke (built-in server locally; the host's web server in production) |
| Routing | bespoke |
| Postgres driver | bespoke (PDO `pdo_pgsql`, a PHP extension) |
| JSON | bespoke |
| Password hashing | bespoke (`password_hash`) |
| Secure random, sha256 | bespoke |
| Constant-time compare | `hash_equals` |
| HTML templates (escaping) | bespoke (`e()` helper) |
| Mail | component (`symfony/mailer`) |
| Tests | PHPUnit (dev) |

## Runtime image and version

PHP's official image has no `pdo_pgsql`. The `run` script builds a local image once:

```dockerfile
FROM php:8.4-cli
RUN apt-get update && apt-get install -y --no-install-recommends libpq-dev \
 && docker-php-ext-install pdo_pgsql && rm -rf /var/lib/apt/lists/*
```
(`docker build -t <app>-php -` with that text on stdin.) `run install` uses `composer:2` with
`--ignore-platform-req=ext-pdo_pgsql` (the Composer image has no `pdo_pgsql`; the local runtime
image does).

| Local image | Version pin | Caches inside the app folder (gitignored) |
|---|---|---|
| `php:8.4-cli` + `pdo_pgsql` (build a small local image, below); Composer via `composer:2` | `"php": "^8.4"` in `composer.json`; pin `config.platform.php` to the local image's version. Cloud doesn't read it: choose the PHP version (8.2–8.6, default 8.6) in the environment's settings | `vendor/`, `COMPOSER_CACHE_DIR=/app/.cache/composer` |

## Notes

Build the PDO DSN from the URL's parts and pass `sslmode` through
(`pgsql:host=...;port=...;dbname=...;sslmode=require`). Composer's image runs a newer PHP than
`php:8.4-cli`: pin `config.platform.php` to the local image's exact version before requiring
anything. PHPUnit is the one dev dependency; take the newest major that supports the pinned PHP.
Locally `php -S` serves `public/`; on Laravel Cloud the platform's web server serves
`public/index.php` (the PHP startup check is that web server, not `PORT`).
