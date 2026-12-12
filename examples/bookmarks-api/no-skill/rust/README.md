# Bookmarks API (Rust)

A small JSON API for saving bookmarks. Admins create users and API tokens from
the command line; clients use a bearer token to list, add and delete their own
bookmarks.

## Running it

Only Docker is needed on the host. `./run` runs everything inside the official
`rust:1.100` image (override with `RUST_IMAGE=...`).

```sh
./run install                              # build (release) and create the SQLite DB; safe to re-run
PORT=8200 ./run serve                      # serve on http://localhost:8200 (default 8000)
./run artisan migrate:fresh --force        # drop and recreate the schema
./run artisan user:create jane@example.com "Jane Doe"
./run artisan token:create jane@example.com   # prints "Token: <token>"
./run test                                 # run the test suite
```

The database is `storage/database.sqlite`. Build output (`target/`) and the
cargo cache (`.cargo-home/`) also live in this folder.

## API

All endpoints need `Authorization: Bearer <token>`. Otherwise they return
`401 {"message": "Unauthenticated."}`.

| Method | Path | Result |
|---|---|---|
| `GET` | `/api/bookmarks[?tag=x]` | `200 {"data": [bookmark, ...]}`, newest first |
| `POST` | `/api/bookmarks` | `201 {"data": bookmark}` |
| `DELETE` | `/api/bookmarks/{id}` | `204` with no body, or `404` |

A bookmark looks like this:

```json
{"id": 1, "url": "https://example.com", "title": null, "tags": ["rust"], "created_at": "2026-12-09T05:34:59.105994Z"}
```

`POST` body: `url` (required, http/https, at most 2048 characters), `title`
(optional string, at most 255 characters), and `tags` (optional list of up to 20
strings, each 1 to 50 characters). A validation failure returns `422` with
Laravel-style errors, for example
`{"message": "...", "errors": {"url": ["The url field is required."]}}`. A body
that isn't valid JSON returns `400`.

## Design decisions

- **Stack:** axum 0.7, tokio and rusqlite. SQLite is compiled into the binary
  (`bundled`), so the only runtime dependency is the single binary and a writable
  file. One `Mutex<Connection>` serialises database access. That is plenty for
  SQLite, because it only allows one writer at a time anyway.
- **One binary for everything:** `serve`, `migrate`, `migrate:fresh`,
  `user:create` and `token:create` are subcommands. `./run artisan ...` passes its
  arguments straight to the binary.
- **Tokens:** 32 random bytes, shown as 64 hex characters and printed only once.
  Only the SHA-256 hash is stored. A user can have several tokens.
- **Isolation:** every query is scoped by the authenticated user's id. Deleting
  someone else's bookmark returns `404`, the same as a missing one, so other
  users' ids can't be probed.
- **Tags:** stored in a separate `bookmark_tags` table, so `?tag=` is an indexed
  exact match. Tags are trimmed, de-duplicated and kept in their given order. Case
  is preserved, and the filter is case-sensitive.
- **Ordering:** `created_at` is stored as an ISO-8601 UTC string with
  microseconds. Bookmarks are sorted by `created_at DESC, id DESC`, so ties stay
  stable.
- **Inputs:** an empty or whitespace-only `title` becomes `null`. The URL is
  trimmed but otherwise stored exactly as sent, not normalised.
- **Schema:** created with `CREATE TABLE IF NOT EXISTS` on `install`, on
  `serve` and before CLI commands. Foreign keys cascade, so deleting a bookmark
  removes its tags.
- **Concurrency with the CLI:** the CLI runs in its own container against the same
  file. The database uses SQLite's default rollback journal (not WAL, which needs
  shared memory across containers) and a 5 s busy timeout.
- **Docker:** containers run as the host user, so files aren't owned by root.
  `serve` uses `--init` and a fixed container name per port. Stopping
  `./run serve` stops the container, and a leftover container is removed on the
  next start.

## Tests

`./run test` runs 24 tests. `tests/api.rs` has 19 HTTP-level tests run in-process
against an in-memory database: auth, validation, ordering, tag filtering,
deletion and isolation between users. `tests/db.rs` has 5 storage tests: migrations,
token hashing and cascades.
