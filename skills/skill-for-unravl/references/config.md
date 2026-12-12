# Config and `.env`

**Laravel's decision:** environment-specific values and secrets come from environment variables,
with a `.env` file for local development (never committed) and `.env.example` (committed, every
key, safe defaults). Config is read once into a typed structure; the rest of the app reads that,
not the environment.

## Keys (only those the app reads)
| Key | Default | Notes |
|---|---|---|
| `APP_ENV` | `production` | `local` in `.env.example` (so cookies aren't `Secure` over plain http) |
| `APP_DEBUG` | `false` | `true` in `.env.example` |
| `APP_URL` | `http://localhost:8000` | links in mail and redirects that must be absolute |
| `SERVER_HOST`, `SERVER_PORT` | `127.0.0.1`, `8000` | when `PORT` is set or `LARAVEL_CLOUD` is true (`1`, `true`, `on`, `yes`, any case), `::` and `PORT` |
| `SERVER_SHUTDOWN_TIMEOUT` | `20` | seconds to finish requests after SIGTERM |
| `DB_CONNECT_TIMEOUT`, `DB_STATEMENT_TIMEOUT` | `5`, `10` | seconds (`database.md`) |
| `LARAVEL_CLOUD`, `PORT` | unset | set by Laravel Cloud; never in `.env.example` |
| `DATABASE_URL` | local: `postgres://postgres:secret@127.0.0.1:5432/app` | required in production |
| `LOG_CHANNEL` | `stderr` | |
| `MAIL_DSN`, `MAIL_FROM` | unset → log in production, files locally | |

## Behaviour
- Real environment variables override `.env`. Production needs no `.env` at all.
- `.env` format: `KEY=value` lines, `#` comments, optional surrounding quotes.
- `./run install` copies `.env.example` to `.env` if `.env` is missing.
- Tests set their own values (`APP_ENV=testing`, `APP_DEBUG=false`, the test `DATABASE_URL`) so a
  developer's `.env` can't change test results.

## Bespoke (default)
A small `.env` loader (a dozen lines) and a config struct/record/dict built at startup.

## Escalate when
- Variable expansion, multi-line values: the language's established dotenv library.
