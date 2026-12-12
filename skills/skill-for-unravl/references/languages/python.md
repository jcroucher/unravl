# Python

Read with `../languages.md` (the shared `run` contract and caches) and `../porting.md`.

Written from Python's documentation, PyPI and probes run in `python:3.14-slim`, checked on
12 December 2026.

## Role map

| Role | Where |
|---|---|
| Entry point | `app/__main__.py`: `python -m app` (no arguments, or `serve`) serves; anything else is a command: `python -m app migrate` |
| Bootstrap | `app/bootstrap.py` (builds the WSGI application) |
| Routes | `app/routes/api.py`, `app/routes/web.py` |
| Controllers | `app/http/controllers/` |
| Middleware | `app/http/middleware/` |
| Models | `app/models/` |
| Mail | `app/mail/` |
| Support | `app/support/` |
| Config | `app/config.py` |
| Migrations | `database/migrations/*.sql` |
| Views | `resources/views/` |
| Console | `app/console/` |
| Tests | `tests/feature/test_*.py` (`unittest`) |

## Tier split

| Capability | Tier |
|---|---|
| HTTP server | component: `gunicorn` (WSGI), started from `python -m app` through its Python API (`gunicorn.app.base.BaseApplication`). `http.server` and `wsgiref` are not for production, by their own docs |
| Routing | bespoke (a small WSGI application) |
| Postgres driver | component: `psycopg` 3 (libpq underneath), with `psycopg-pool` for the pool |
| JSON | bespoke (`json`, plus the checks in Notes) |
| Password hashing | component: `bcrypt` |
| Secure random, sha256 | bespoke (`secrets`, `hashlib`) |
| Constant-time compare | `hmac.compare_digest`, on bytes |
| HTML templates (escaping) | bespoke: a small renderer that passes every value through `html.escape`; or component `jinja2` with `autoescape=True` (its default is no escaping) |
| Mail | bespoke (`smtplib` + `email.message.EmailMessage`) |
| Tests | bespoke (`unittest`, calling the WSGI application in-process) |

## Runtime image and version

| Local image | Version pin | Caches inside the app folder (gitignored) |
|---|---|---|
| `python:3.14-slim` (Cloud's default; 3.11–3.15 run on Cloud) | `.python-version` (`3.14`; Cloud reads it first) and `requires-python` in `pyproject.toml` | `.venv/` (created inside the container at `/app/.venv`), `PIP_CACHE_DIR=/app/.cache/pip` |

Lock file: `requirements.txt` with exact pins (`==`) for runtime dependencies, which Cloud
installs with pip; development-only tools in `requirements-dev.txt`. (`uv.lock` also works on
Cloud; record which.)

## Notes

- **gunicorn:**
  - Use the threaded worker (`worker_class = "gthread"`, `threads` equal to the pool size), not
    the default single sync worker: with one sync worker, a request waiting on the database
    blocks `/up`.
  - `graceful_timeout` defaults to 30 s; set it to the skill's 20 (`SERVER_SHUTDOWN_TIMEOUT`).
    `timeout` 30 is its worker timeout.
  - Bind `[::]:PORT`; it accepts IPv4 there too. It reads `WEB_CONCURRENCY` for the worker
    count, which Cloud sets.
  - No body limit: read `wsgi.input` up to the limit and stop (`http.md`).
  - Paths: no normalisation (`//`, `..` arrive as sent) and `%2e%2e` is decoded to `..`.
    `PATH_INFO` is decoded as Latin-1 (PEP 3333), so `%FF` becomes `ÿ`, not an error: decode the
    raw path (`RAW_URI`) yourself as UTF-8 with `errors="strict"` and answer 400 on failure.
  - HEAD: the server drops the body; route `HEAD` as `GET`.
- **ASGI instead** (`uvicorn`, `granian`, `hypercorn`) only if the app is async throughout. Note
  that `uvicorn --host ::` didn't accept IPv4 in testing, and all three replace `%FF` with U+FFFD
  in `path` (the raw path is kept in `raw_path`).
- **psycopg 3** passes `DATABASE_URL` to libpq: `sslmode`, `connect_timeout` and
  `options=-c statement_timeout=...` all work as in libpq. Use `%s` placeholders with a parameter
  tuple, never f-strings. `psycopg[binary]` bundles libpq; check that the wheel exists for
  `aarch64` (Laravel Cloud runs on ARM64). Accept both `postgres://` and `postgresql://`.
- **`json.loads`:**
  - accepts `NaN`, `Infinity` and `-Infinity` by default: pass `parse_constant` that raises,
    so they are a 400; serialise with `allow_nan=False`;
  - `1e400` becomes `inf`, and an integer of more than 4300 digits raises `ValueError`: both 400
    or 422, never a 500;
  - a lone surrogate is accepted and later fails to encode: check strings and answer 400;
  - duplicate keys, last wins; comments rejected.
- **URL and form decoding:** `urllib.parse.unquote` replaces invalid UTF-8 with U+FFFD by
  default: use `errors="strict"`. `parse_qs` drops empty values unless `keep_blank_values=True`.
- **bcrypt** raises `ValueError` for passwords over 72 bytes: validate the byte length first, so
  it is a 422, not a 500.
- **`hmac.compare_digest`** on `str` with non-ASCII characters raises `TypeError`: compare bytes.
- **`smtplib.SMTP`** has no timeout unless you pass `timeout=`.
- **Jinja2:** `Environment()` doesn't escape; `select_autoescape()` escapes only `.html`, `.htm`
  and `.xml` files. If used, set `autoescape=True`.
- **Tests:** call the WSGI application directly with an environ built by
  `wsgiref.util.setup_testing_defaults`, so no server or extra package is needed; keep cookies
  by hand. One test database: run tests serially.
- **Cloud:** no build command needed (Cloud installs `requirements.txt` itself). Start
  `python -m app`; commands `python -m app`. Cloud pre-fills a start command only when it finds a
  known server in the dependencies; set it explicitly.
