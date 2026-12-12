# Bookmarks API (Ruby)

A small JSON API for saving bookmarks. It's a plain Rack app served by Puma and stores data in SQLite.

## Running it

You only need Docker. `./run` runs every command in the official `ruby:3.3-bookworm` image. Gems go in `./vendor/bundle` and the database is `./storage/database.sqlite`.

```sh
./run install                               # install gems, create schema (safe to re-run)
./run artisan user:create ann@example.com "Ann Smith"
./run artisan token:create ann@example.com  # prints "Token: <token>"
PORT=8200 ./run serve                       # foreground; default port 8000
./run test                                  # minitest suite
./run artisan migrate:fresh --force         # drop and recreate all tables
```

```sh
curl -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
     -d '{"url":"https://ruby-lang.org","title":"Ruby","tags":["ruby","lang"]}' \
     http://localhost:8000/api/bookmarks
```

## API

Every endpoint needs `Authorization: Bearer <token>`. Without a valid token, the response is `401 {"message":"Unauthenticated."}`.

| Method & path | Result |
|---|---|
| `GET /api/bookmarks[?tag=x]` | `200 {"data":[bookmark…]}`, newest first. `tag` is an exact match. |
| `POST /api/bookmarks` | `201 {"data":bookmark}` or `422 {"message", "errors":{field:[…]}}` |
| `DELETE /api/bookmarks/{id}` | `204`, or `404` if the bookmark doesn't exist or belongs to someone else |

A bookmark looks like this: `{"id":1,"url":"…","title":null,"tags":[],"created_at":"2026-12-09T05:32:57.828848Z"}`

Validation rules:

- `url` is required. It must be an `http` or `https` URL with a host, at most 2048 characters.
- `title` is optional: a string of at most 255 characters. A missing or blank title is stored as `null`.
- `tags` is optional: a list of at most 20 non-empty strings, each at most 50 characters. Tags are trimmed and duplicates are removed, but case and order are kept.

Other errors:

- Malformed JSON returns `400`.
- A body that is not a JSON object returns `422`.
- A form-encoded body returns `415`.
- A body over 64 KB returns `413`.
- Unknown routes return a JSON `404`, and a wrong method returns `405`.

## Design decisions

- **No framework.** With only three endpoints, a hand-written router on Rack (`lib/bookmarks/app.rb`) keeps the dependencies to `rack`, `puma` and `sqlite3`. Plain SQL, no ORM.
- **Ownership enforced in the data layer.** Every bookmark query in `Store` includes `user_id = ?`. Deleting someone else's bookmark returns 404, not 403, so it doesn't reveal that the id exists.
- **Tokens are hashed.** `token:create` makes a random 256-bit token and prints it once. Only its SHA-256 hash is stored. A user can have several tokens.
- **Tags in their own table** (`bookmark_tags`), so the `?tag=` filter is an indexed join rather than string matching. A `position` column keeps the original order.
- **Timestamps** are UTC ISO-8601 with microseconds, so "newest first" holds even when several bookmarks are created in the same second. The `id` breaks any remaining ties.
- **SQLite** runs in WAL mode with a busy timeout. Each request opens a short-lived connection, so Puma threads never share one.
- **The `artisan` commands** live in `bin/artisan` / `lib/bookmarks/cli.rb`. The name matches the required interface. `migrate:fresh` accepts `--force` and doesn't need it.

## Layout

```
run                       Docker wrapper (install/serve/artisan/test/shell)
config.ru, config/puma.rb Server entry point
lib/bookmarks/app.rb       HTTP routing, auth and JSON handling
lib/bookmarks/store.rb     All SQL; per-user scoping
lib/bookmarks/validator.rb Input validation and normalisation
lib/bookmarks/database.rb  Connection and schema
lib/bookmarks/cli.rb       Admin commands
test/                      Minitest + rack-test (API and CLI)
```
