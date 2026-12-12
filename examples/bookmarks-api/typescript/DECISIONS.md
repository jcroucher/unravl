# Decisions
Skill: skill-for-unravl 0.6.0
Brief: A JSON API where token-holding users save, list (newest first, optional `?tag=`) and delete their own bookmarks; users and tokens are created from the command line.
Language: TypeScript on Node 26 (type stripping, no build step), runtime image node:26
Target: Laravel Cloud (not yet deployed)

| Capability | Needed | Tier | Library | Why |
|---|---|---|---|---|
| HTTP server | yes | bespoke | - | `node:http`, with the path, body-limit, HEAD and timeout handling `typescript.md` lists |
| Routing and controllers | yes | bespoke | - | three routes plus `/up`: a small (method, pattern) table with 404/405/OPTIONS |
| Responses | yes (JSON API only) | bespoke | - | `JSON.stringify` already writes `/` and non-ASCII as themselves |
| Database and models | yes | component | `postgres` 4.3.0 (porsager, modified 2026-12-08; no transitive dependencies) | Node has no Postgres driver; this one reads `sslmode` as libpq does, has a pool, and its tagged queries are parameterised |
| Database engine | yes | - | Postgres | The brief allows SQLite but doesn't ask for it; the skill's default is Postgres, `./run` provides it, and the target is Laravel Cloud, which has no SQLite (own choice, see below) |
| Migrations | yes | bespoke | - | `database/migrations/*.sql` with `-- up` / `-- down`, read at startup; advisory lock on a reserved connection |
| Validation | yes | bespoke | - | four fields (`url`, `title`, `tags`, `tags.*`) and one query parameter (`tag`) |
| Login with sessions | no | - | - | no browser users; tokens only |
| Password hashing | no | - | - | users never have passwords (`auth-tokens.md`: token-only users have no password column) |
| API tokens | yes | bespoke | - | `node:crypto` (`randomBytes`, `createHash('sha256')`, `timingSafeEqual`) |
| CSRF | no | - | - | no sessions, no cookies, no forms |
| Mail | no | - | - | nothing to send |
| Queues | no | - | - | nothing runs in the background |
| Cache | no | - | - | nothing to cache |
| Views | no | - | - | JSON only; the HTML error page for non-JSON clients is one escaped template in `src/support/http.ts` |
| Console commands | yes | bespoke | - | `migrate`, `migrate:fresh`, `migrate:rollback`, `user:create`, `token:create`, `list`, `serve`: a map from name to function |
| Config and `.env` | yes | bespoke | - | a small `.env` loader and a frozen config object |
| Errors and logging | yes | bespoke | - | one logger writing to stderr, with credentials in URLs redacted |
| Tests | yes | bespoke | - | `node:test`; requests over loopback to the app's server on port 0 (`typescript.md`) |
| Type checking (dev) | yes | component | `typescript` 7.0.2 (dev, modified 2026-12-12; its native compiler comes as one optional per-platform package, `@typescript/typescript-<platform>`; 19 are listed in the lock file, one is installed) | Node strips types without checking them; `tsc --noEmit` runs in `./run test` as `typescript.md` says |
| Node type definitions (dev) | yes | component | `@types/node` 26.6.12 (dev, modified 2026-12-10; 1 transitive: `undici-types`) | `tsc` needs types for `node:http`, `node:crypto`, `node:test` |
| Deployment target | yes | - | - | Laravel Cloud: `laravel-cloud.json` (runtime node, start `node src/main.ts`, deploy `node src/main.ts migrate --force`, health `/up`, `LARAVEL_CLOUD=1`); preflight passes |
| Proxy trust (`X-Forwarded-*`) | no | - | - | the app uses neither the client IP nor the scheme |
| Throttling | no | - | - | no public route writes anything |
| Uploads, scheduling, websockets | no | - | - | not in the brief |

## Own choices (where the skill and the brief are silent)

- **Postgres, not SQLite.** The brief says "SQLite is fine"; that is permission, not a requirement. The skill's default is Postgres, SQLite is only for an app that always runs on one machine, and the target is Laravel Cloud (no SQLite).
- **Field rules.** `url`: required, string, url (`http`/`https`, as `validation.md`), max 2048 characters. `title`: optional, string, max 255. `tags`: optional, array, max 10 items; each `tags.N`: required, string, max 50 characters ("short strings"). Query `tag`: optional, string, max 50.
- **A value of the wrong type** (a number for `url`, an object for `tags`) gets only the type message for that field; its format and size rules are skipped, the same as the "wrong shape" rule in `validation.md`.
- **Tags** are trimmed (input normalisation applies to list items, as Laravel's middleware does recursively), kept in the order sent, duplicates kept. The `?tag=` filter is an exact, case-sensitive match on one stored tag.
- **Someone else's bookmark** is a 404, never a 403: the brief says users must never see each other's bookmarks, so its existence is private.
- **Bookmark JSON** has exactly the brief's fields: `id, url, title, tags, created_at`. The table also has `updated_at`, as the skill's convention says; it isn't in the resource because the brief lists the fields.
- **Newest first** is `ORDER BY created_at DESC, id DESC`.
- **Request timeouts.** `typescript.md` says to set Node's `requestTimeout` and `headersTimeout` "to the skill's values", but the skill gives none. Chosen: `requestTimeout` 30 s (the skill's "never later than 30 seconds" for a request), `headersTimeout` 20 s.
- **Pool wait.** HTTP requests use postgres.js `query_timeout: 30` (seconds, covering the wait for a pool connection and the query), the skill's "never later than 30 seconds". Console commands use none, so `migrate` can wait for the advisory lock; `statement_timeout` still applies to their statements.
- **JSON nesting** deeper than 512 levels (PHP's `json_decode` limit) is the invalid-JSON 400, so no recursive step can overflow the stack.
- **`/up`** answers `{"status": "up"}` as JSON.
- **Malformed path** (`%ZZ`, invalid UTF-8, NUL) is a 400 before routing (a path that can't be decoded can't be matched). Malformed query strings are a 400 at "reading the input", after auth, as `http.md` orders it; `/up` never reads its query.
- **`DATABASE_URL` that isn't a valid URL**, or missing in production: the process exits 1 at startup with a message that never contains the value.
- **`LOG_CHANNEL`** is not read: logs always go to stderr, the only channel this app has.
- **Console usage lines** name the deployed command, `node src/main.ts` (the Cloud start/commands value in `typescript.md`).
- **`token:create`** prints `Token: <id>|<secret>` and a reminder; an unknown email is an error on stderr, exit 1. **`user:create`** validates the email (`email` rule) and name (required, max 255) and refuses a taken email ("The email has already been taken.").
- **Tests talk to the app over loopback**, on a server started on port 0 (as `typescript.md` says), not strictly "in-process, no ports" (`testing.md`). They use `node:http`'s client rather than `fetch`, because `fetch` normalises paths (`/a/../b`, raw bytes) that the edge-case tests must send as they are. The test database is reset (`migrate:fresh`, refused unless its name ends in `_test`) before every test.
- **Console flags** (`--force`) may come anywhere, even before the command name.
