# Bookmarks API (Go)

A small JSON API for saving bookmarks. Admins create users and API tokens from
the command line. Clients use a bearer token to list, add and delete their own
bookmarks.

## Running it

The only thing the host needs is Docker. Every command runs in the official
`golang:1` image through `./run`.

```sh
./run install                          # download deps, build bin/bookmarks, create the schema (safe to re-run)
PORT=8200 ./run serve                  # run in the foreground on http://localhost:$PORT (default 8000)
./run artisan user:create a@example.com "Alice Smith"
./run artisan token:create a@example.com   # prints "Token: <token>"
./run artisan migrate                  # create missing tables
./run artisan migrate:fresh --force    # drop everything and recreate the schema
./run test                             # go vet + go test
./run build                            # rebuild after code changes
```

```sh
curl -H "Authorization: Bearer $TOKEN" -H "Accept: application/json" \
     -H "Content-Type: application/json" \
     -d '{"url":"https://go.dev","title":"Go","tags":["go","lang"]}' \
     http://localhost:8000/api/bookmarks
```

## API

All responses are JSON, including errors (`{"message": "..."}`).

| Method | Path | Result |
|---|---|---|
| `GET` | `/api/bookmarks[?tag=x]` | `200 {"data": [bookmark, ...]}`, newest first |
| `POST` | `/api/bookmarks` | `201 {"data": bookmark}` |
| `DELETE` | `/api/bookmarks/{id}` | `204` with an empty body |
| `GET` | `/up` | `200 {"status":"ok"}`, a health check without auth |

A bookmark looks like `{"id": 1, "url": "...", "title": "..." | null, "tags": ["..."], "created_at": "2026-12-09T05:35:13.024355Z"}`.

- **401** `{"message":"Unauthenticated."}` when the bearer token is missing or invalid.
- **422** `{"message": "...", "errors": {"url": ["..."], "tags.0": ["..."]}}` when validation fails. This follows Laravel's shape.
- **400** when the body is not a JSON object. **404** when the bookmark is missing *or belongs to someone else*. **405** for a wrong method.

Validation rules:
- `url` is required. It must be an absolute `http`/`https` URL of at most 2048 characters, and it is trimmed.
- `title` is optional. It may be a string of at most 255 characters or `null`. A blank title is stored as `null`.
- `tags` is optional. It is a list of at most 20 strings, each 1 to 50 characters after trimming. Duplicates are removed and the order is kept. Tags are case-sensitive, and so is `?tag=`.

## Design decisions

- **Standard library HTTP.** The app uses Go 1.22+ `net/http` method and path patterns, with no web framework. The only dependency is `modernc.org/sqlite`, a pure-Go SQLite driver. It needs no cgo, so the binary is static and builds in a plain container.
- **Layout.** `main.go` handles wiring, `serve` and graceful shutdown on SIGTERM/SIGINT. Everything else is in `internal/app`: `db.go` (schema and migrations), `store.go` (queries), `http.go` (routes, auth, validation) and `cli.go` (admin commands).
- **Tokens** are 32 random bytes, hex-encoded. Only the SHA-256 hash is stored, so a leaked database does not leak usable tokens. A token is shown once. A user may have several tokens.
- **Isolation.** Every query is scoped by `user_id` from the token. Deleting another user's bookmark returns 404, not 403, so ids belonging to other users are not revealed.
- **Tags** live in a separate `bookmark_tags` table with a position column. This allows an indexed `?tag=` filter and keeps the original order. The list loads all tags in a single second query, which avoids N+1 queries.
- **Ordering.** `created_at` is stored as fixed-width UTC text with microseconds, so text order matches time order. Results sort by `created_at DESC, id DESC`, so ties are still newest first.
- **Responses are wrapped in `data`**, following the Laravel API resource convention that the `artisan`-style interface suggests.
- **`migrate:fresh` requires `--force`** because it destroys data. `serve`, `user:create` and `token:create` all run the idempotent `migrate` first, so the app works without a separate setup step.
- **Docker.** The container runs as your uid. The Go module and build caches are kept in `.cache/`, so builds after the first are fast and nothing is written outside the folder. The SQLite file is `storage/database.sqlite` (override it with `DB_PATH`). `serve` publishes the container's port 8000 on host port `$PORT`.

## Not included (deliberately)

There is no pagination, no update endpoint and no token revocation command. The brief didn't ask for them.
