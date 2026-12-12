# Bookmarks API (PHP)

A small JSON API for saving bookmarks. Plain PHP 8.4 + SQLite, no framework.
Only Docker is needed on the host: `./run` drives the official `php:8.4-cli`
and `composer:2` images.

## Running it

```sh
./run install                              # composer install + create the SQLite schema (safe to re-run)
./run artisan user:create ann@example.com "Ann Lee"
./run artisan token:create ann@example.com # prints "Token: <token>" (shown once)
PORT=8200 ./run serve                      # http://localhost:8200 (default port 8000)
./run test                                 # PHPUnit suite
./run artisan migrate:fresh --force        # drop and recreate all tables
```

```sh
curl -H "Authorization: Bearer $TOKEN" -H 'Accept: application/json' \
     -H 'Content-Type: application/json' \
     -d '{"url":"https://php.net","title":"PHP","tags":["php","docs"]}' \
     http://localhost:8000/api/bookmarks
```

## API

All endpoints need `Authorization: Bearer <token>`.

| Request | Success | Notes |
|---|---|---|
| `GET /api/bookmarks[?tag=x]` | `200 {"data": [bookmark, ...]}` | Newest first. `tag` is an exact, case-sensitive match; an empty `tag` is ignored. |
| `POST /api/bookmarks` | `201 {"data": bookmark}` | Body: `url` (required), `title` (optional), `tags` (optional list). |
| `DELETE /api/bookmarks/{id}` | `204` (empty body) | |

A bookmark is `{"id": 1, "url": "...", "title": null, "tags": [], "created_at": "2026-12-09T05:33:11.788133Z"}`.

Errors are JSON `{"message": "..."}`:
`401` missing/unknown token, `404` unknown route or bookmark, `405` wrong method,
`400` malformed JSON or a body that isn't an object, and
`422` validation failures with field errors, e.g. `{"message": "...", "errors": {"url": ["The url field is required."]}}`.

Validation:
- `url`: required, must be `http`/`https` with a host, at most 2048 characters, trimmed.
- `title`: string or null, at most 255 characters. Blank becomes `null`.
- `tags`: a JSON list (or null) of at most 20 non-empty strings, each at most 50 characters. Tags are trimmed and duplicates are removed, keeping order.

## Design decisions

- **No framework.** The brief is three endpoints and four commands, so a tiny
  router (`src/App.php`) and PDO are simpler than Laravel, start instantly in a
  fresh container, and have no runtime Composer dependencies. Composer is only
  used for PHPUnit. The `artisan` script copies Laravel's command names so the
  admin interface feels familiar.
- **Tenant isolation in the data layer.** Every query in `src/Bookmarks.php`
  takes the user id and filters on it. Deleting someone else's bookmark returns
  the same `404` as a missing one, so ids can't be probed.
- **Tokens are hashed.** Only the SHA-256 of a 256-bit random token is stored.
  `token:create` prints it once. A user can have several tokens.
- **Tags in their own table** (`bookmark_tags`, with position) so `?tag=` is an
  indexed lookup and tag order is kept. Deleting a bookmark cascades to its tags.
- **Ordering**: `created_at` has microsecond precision, with `id` as tie-breaker.
- **Responses are wrapped in `data`** (Laravel API resource style), which leaves
  room for pagination metadata later.
- **Serving** uses PHP's built-in server with `PHP_CLI_SERVER_WORKERS=4`. That's
  fine for this brief and for tests. In production you'd put the same
  `public/index.php` behind php-fpm.
- The database lives at `database/database.sqlite`. Set `DB_PATH` to override it.

## Layout

```
run                 Docker wrapper (install/serve/artisan/test)
artisan             CLI entry point -> src/Console.php
public/index.php    HTTP entry point -> src/App.php
src/                Database (schema), Users (+tokens), Bookmarks, Http/*
tests/              PHPUnit: API (in-process), console, end-to-end over real HTTP
```
