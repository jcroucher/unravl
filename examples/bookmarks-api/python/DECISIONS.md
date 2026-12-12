# Decisions
Skill: skill-for-unravl 0.6.0
Brief: a JSON API where token-holding clients list, add and delete their own bookmarks; users and tokens are created from the command line.
Language: Python 3.14, runtime image python:3.14-slim (`.python-version`)
Target: Laravel Cloud (not yet deployed); see `laravel-cloud.json`

| Capability | Needed | Tier | Library | Why |
|---|---|---|---|---|
| HTTP server | yes | component | gunicorn 27.0.1 (gthread worker) | `http.server`/`wsgiref` are not for production by their own docs; gunicorn is the WSGI server `languages/python.md` names. Started from `python -m app` through `gunicorn.app.base.BaseApplication`. No transitive dependencies. Its control socket (new in 25.1, written under `$HOME`) is turned off: unused, and the app writes nothing to disk |
| HTTP routing and controllers | yes | bespoke | - | a small table of (method, pattern, action) in `app/support/http.py`; three routes plus `/up` |
| Responses | yes, JSON API only | bespoke | - | `json` from the standard library; no HTML pages except the small error page for clients that don't want JSON |
| Database and models | yes | component | psycopg[binary] 3.3.10, psycopg-pool 3.3.4 | the standard library has no Postgres driver; `[binary]` bundles libpq (aarch64 wheel exists: installed in the aarch64 image). The pool gives the skill's pool of 10. Brings 2 transitive packages (`psycopg-binary`, `typing_extensions`) |
| Migrations | yes | bespoke | - | `database/migrations/*.sql` with `-- up` / `-- down` sections, a `migrations` table, advisory lock |
| Validation | yes | bespoke | - | four fields, five rules (`required`, `string`, `array`, `url`, `max`) |
| Login with sessions | no | - | - | no browser users; clients use tokens |
| Password hashing | no | - | - | users have no password (token-only, `auth-tokens.md`) |
| API tokens | yes | bespoke | - | `secrets`, `hashlib.sha256`, `hmac.compare_digest` |
| CSRF | no | - | - | token-only API, no cookies |
| Mail | no | - | - | nothing to send |
| Queues | no | - | - | nothing runs in the background |
| Cache | no | - | - | nothing to cache; no public routes that write, so no throttle |
| Console commands | yes | bespoke | - | `migrate`, `migrate:fresh`, `migrate:rollback`, `user:create`, `token:create`, `list`: a dict of functions |
| Config and `.env` | yes | bespoke | - | a small `.env` loader and a frozen dataclass |
| Errors and logging | yes | bespoke | - | `logging` to stderr, one handler in the kernel, URL credentials redacted |
| Tests | yes | bespoke | - (`unittest`) | the standard runner; the WSGI app is called in-process |
| Proxy trust (`X-Forwarded-*`) | no | - | - | the app uses neither the client IP nor the scheme |
| Deployment target | yes | - | - | Laravel Cloud; `laravel-cloud.json` |

Library versions were checked with `pip index versions` against PyPI on 12 December 2026 (each
is the latest release). Release dates were not checked: the build had no web access beyond pip.

## Own decisions (where the brief and the skill were silent or unclear)

| Question | Decision | Why |
|---|---|---|
| Brief says "SQLite is fine" | Postgres | The skill's default, the `run` contract starts Postgres, and Laravel Cloud has no SQLite. SQLite was permitted, not asked for |
| Validation rules | `url`: required, string, url (http/https), max 2048. `title`: nullable, string, max 255. `tags`: nullable, array, max 20 items. `tags.*`: required, string, max 50 | "short strings" read as at most 50 characters; 20 tags and 2048-character URLs are this build's own limits |
| Tags | Stored as given after trimming; not lowercased or de-duplicated; JSONB with `CHECK (jsonb_typeof(tags) = 'array')` | The brief asks for none of that; the smaller choice |
| `?tag=` | Validated like a body field (`nullable`, `string`, max 50); exact, case-sensitive match with `@>`; `?tag=` (empty) means no filter; `tag[]=x` is a 422 "must be a string" | `http.md` "Query strings and form bodies" |
| Ordering | `ORDER BY created_at DESC, id DESC` | `database.md` example: id breaks ties within a second |
| Pagination | none: the list returns every bookmark of the user | not in the brief |
| `updated_at` on bookmarks | the column exists (skill's table shape) but isn't in the JSON | the brief lists the bookmark's fields exactly |
| Someone else's bookmark | 404 "Not Found", the same as a missing one | existence is private |
| Malformed path (`%ZZ`, invalid UTF-8, NUL in the path) | 400 before route matching | `http.md` puts "400 for malformed input" after auth, but a path that can't be decoded can't be matched; the skill doesn't say. Malformed query strings and bodies are 400 after auth, as the order says |
| Console usage line | `Usage: python -m app user:create <email> <name>` | `console.md` gives PHP, Ruby and compiled forms; `python -m app` is how this app is deployed (`laravel-cloud.json` `commands`) |
| `user:create` input | email validated with the `email` rule shape (one `@`, non-empty local part and domain, no whitespace), name required, max 255; duplicate email: "The email has already been taken." exit 1 | `validation.md` messages; the skill doesn't define the `email` rule's exact shape |
| `token:create` for an unknown email | "No user with email <email>." on stderr, exit 1 | not specified |
| Trimming | Python's `str.strip()` (Unicode whitespace) | Laravel's TrimStrings trims Unicode whitespace too; exact character set not specified by the skill |
| Pool wait | psycopg-pool `timeout` 15 s; `min_size` 0, so no connection opens before the first query | "waiting for a free pool connection counts against the same limit" (`database.md`): 15 s wait + 10 s statement stays under 30 s |
| Integers in JSON over 4300 digits | 400 "The request body is not valid JSON." | `languages/python.md` allows 400 or 422 |
| Production without `DATABASE_URL` | the process exits at startup with "DATABASE_URL is required in production." | `database.md`: fail at startup, never fall back |
| Migration timeouts | the migrator's own connection gets `connect_timeout` and `statement_timeout` like the pool's | `migrations.md` |
| Lock files | `requirements.txt` (exact pins, runtime + transitive) is the lock; `pyproject.toml` names the direct dependencies and `requires-python`. No dev dependencies, so no `requirements-dev.txt` | `languages/python.md` |
| 405 body | `{"message": "Method Not Allowed"}` (the status phrase) | `http.md` gives the JSON for 404 only; Laravel PHP's own 405 message names the route, which the skill doesn't ask for |
| `/up` body | a short HTML page, like Laravel's | SKILL.md allows HTML or JSON |
| Pool on shutdown | gunicorn's `worker_exit` hook closes the pool | otherwise psycopg-pool's threads raise at interpreter shutdown |
| Library log lines | a logging filter redacts every record on the root handler | psycopg-pool logs connection errors itself (`errors-logging.md`) |
| How `statement_timeout` is applied | `set_config(...)` on each new connection (pool `configure` hook), skipped when the URL's `options` already set one; `connect_timeout` added to the URL's params only when absent | the URL wins (`database.md`); psycopg keyword arguments would override the URL, so they are not used |
