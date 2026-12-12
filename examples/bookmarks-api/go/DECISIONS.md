# Decisions
Skill: skill-for-unravl 0.5.2
Brief: A JSON API where token-holding clients list, add and delete their own bookmarks; users and tokens are created from the command line.
Language: Go 1.27, runtime image golang:1
Target: Laravel Cloud (not yet deployed)

| Capability | Needed | Tier | Library | Why |
|---|---|---|---|---|
| HTTP server | yes | bespoke | - | `net/http` |
| Routing and controllers | yes | bespoke | - | `net/http` ServeMux handles method + path patterns; a thin wrapper gives JSON/HTML 404/405, OPTIONS and the `Allow` header |
| Responses | yes (JSON API only) | bespoke | - | `encoding/json`, `SetEscapeHTML(false)`; HTML only for error pages for non-JSON clients outside `/api/` |
| Database and models | yes | component | github.com/jackc/pgx/v5 (pgxpool) | stdlib has `database/sql` but no Postgres driver; pgx reads `sslmode` and has a pool. v5.13.0; 5 transitive modules (puddle/v2, pgpassfile, pgservicefile, x/sync, x/text) |
| Database engine | yes | - | Postgres 18 locally | The brief allows SQLite, but the skill makes Postgres the default and Laravel Cloud (the target) has no SQLite |
| Migrations | yes | bespoke | - | embedded `.sql` files with `-- up` / `-- down`, `migrations` table, advisory lock |
| Validation | yes | bespoke | - | three fields and one query parameter |
| API tokens | yes | bespoke | - | Sanctum shape, `crypto/rand`, `crypto/sha256`, `crypto/subtle` |
| Login with sessions / password hashing | no | - | - | users never log in; tokens are issued from the CLI, so `users` has no password column |
| CSRF | no | - | - | token-only API, no cookies |
| Mail | no | - | - | nothing to send |
| Queues | no | - | - | nothing runs in the background |
| Cache | no | - | - | nothing worth caching |
| Console commands | yes | bespoke | - | `migrate`, `migrate:fresh`, `migrate:rollback`, `user:create`, `token:create`, `list`, `serve` in the same binary |
| Config and `.env` | yes | bespoke | - | a small `.env` loader and a typed struct |
| Errors and logging | yes | bespoke | - | `log` to stderr, panics recovered into a 500, DSN passwords redacted |
| Tests | yes | bespoke | - | `testing` + `httptest`, in-process, against `app_test` |
| Trusted proxy (`X-Forwarded-*`) | no | - | - | the app uses neither client IP nor scheme |
| Pagination | no | - | - | not in the brief; `GET /api/bookmarks` returns every bookmark of the user |
| Deployment target | yes | - | - | Laravel Cloud, `laravel-cloud.json`, checked with the preflight |

## Choices the brief and skill left open

| What | Decision |
|---|---|
| "short strings" for tags | each tag at most 50 characters; at most 20 tags per bookmark |
| `url` | required, `http`/`https` URL per `validation.md`, at most 2048 characters |
| `title` | optional string, at most 255 characters; absent or empty → `null` |
| tags normalisation | items trimmed (as all input); kept in the order sent, duplicates kept, case kept |
| `?tag=` | optional string, max 50 characters, exact (case-sensitive) match against one of the bookmark's tags; same 422 as body fields |
| Someone else's bookmark | 404 (existence is private) |
| "Newest first" | `ORDER BY created_at DESC, id DESC` |
| Bookmark JSON | `id, url, title, tags, created_at` (no `updated_at` in output, as the brief lists the fields; the column exists) |
| Malformed path bytes (`%FF`, `%00`) on a matched route | 400 after auth, before validation and the id check (the "reading the input" step of `http.md`'s order) |
| `user:create` input | email must be a valid email address and unique (stored trimmed and lowercased), name required, max 255 |
| `/up` body | `{"status": "up"}` |
| `LOG_CHANNEL`, `APP_URL` | not read: logs always go to stderr; the app builds no absolute URLs |
| Request deadline | each request's database work is cancelled after 25 s, so a hung connection still answers 500 before 30 s |
| `DATABASE_URL` missing vs malformed | missing in production: `serve` exits 1 at startup; malformed: parsed lazily, so `/up` still answers and database routes answer a logged, redacted 500 |
| `.env.example` server keys | `SERVER_HOST`/`SERVER_PORT` listed but commented out, because a set value would win over `PORT` |
