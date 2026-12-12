# Database and models

**Laravel's decision:** one configured connection, a model per table, plural snake_case tables,
integer `id` primary keys, `created_at`/`updated_at` columns, and "find or fail" giving a 404.
Laravel's Cloud starters for Go and Rust connect to Postgres through `DATABASE_URL`; that is the
default here.

## Behaviour
- **Connection:** `DATABASE_URL`, e.g. `postgres://postgres:secret@127.0.0.1:5432/app`. Parse it
  with the URL parser of the language or driver, not by hand.
  - On Laravel Cloud (`LARAVEL_CLOUD` is true, as SKILL.md defines it), a `+` in the user or password part
    means a space: replace it with `%20` before parsing. Only then: a set `PORT` alone doesn't
    mean Cloud, and elsewhere a `+` in a password is a plus.
  - PHP apps also accept Laravel's variables when `DATABASE_URL` is unset and `DB_CONNECTION`
    or `DB_HOST` is set: `DB_CONNECTION` (`pgsql`), `DB_HOST`, `DB_PORT`, `DB_DATABASE`,
    `DB_USERNAME`, `DB_PASSWORD`, and `DB_SSLMODE` for TLS (Laravel's name).
  - **Connect lazily**, on first query, so `/up` and commands that don't need the database never
    open a connection. This matters most where bootstrap runs per request (PHP).
  - **TLS:** honour `sslmode` in the URL (`require`, `verify-full`; `prefer` when absent).
    Hosted Postgres (Laravel Cloud's serverless Postgres runs on Neon) needs TLS, so the driver
    must have TLS support compiled in. Locally `sslmode=disable` or `prefer` is fine.
  - No usable URL in production → fail at startup with a clear message, never fall back to a
    file or in-memory database.
  - **Timeouts:** connecting gives up after 5 seconds per address tried (`DB_CONNECT_TIMEOUT`;
    libpq tries each address of a host in turn, so IPv6 plus IPv4 can take 10) and each statement
    after 10 (`DB_STATEMENT_TIMEOUT`, Postgres `statement_timeout`). A request whose database is
    unreachable answers 500 within about that time, and never later than 30 seconds in all; it
    never hangs. Waiting for a free pool connection counts against the same limit. A
    `connect_timeout` or `statement_timeout` in the URL wins over these defaults; check the driver
    doesn't silently replace it with its own (PHP's PDO does).
  - **Shape:** the schema enforces what the app reads back. A JSON column that holds a list gets
    `CHECK (jsonb_typeof(col) = 'array')`. Postgres can't easily check the items' type in a
    `CHECK`; a row with wrong items can only come from outside the app, and is a 500, logged.
- **Engine:** Postgres. SQLite only for an app that will always run on one machine with a
  persistent disk; record why. Laravel Cloud does not support SQLite.
- **Pool:** a small connection pool (Laravel Go's and Laravel Rust's default is 10,
  `DB_MAX_CONNECTIONS`).
- **Timestamps:** `TIMESTAMP(0)` in UTC; JSON output as `2026-12-09T01:23:01.000000Z`.

## Bespoke (default)
Models are small: a type for the row, and functions for the queries the app actually runs.

```
Post.forUser(db, userId, tag?)  -> list   newest first (ORDER BY id DESC breaks ties)
Post.create(db, userId, fields)  -> row    (INSERT ... RETURNING *)
Post.find(db, id)                -> row or none
Post.delete(db, id)
```

Rules:
- Parameterised queries always (`$1, $2` placeholders in Postgres drivers). Table and column
  names come from code, never from input. To sort by a user-chosen column, map it through a
  whitelist first.
- Ownership: fetch by id, then 404 if missing and 403/404 if the owner differs. Never trust an id
  from the request on its own.
- Wrap multi-statement writes in a transaction.
- List-valued fields (tags): a `JSONB` column queried with `@>` or `jsonb_array_elements_text`
  is fine for small apps; a join table when they need their own queries.
- Ids from the URL are parsed as integers before they reach SQL (a non-number is a 404), and
  values out of `BIGINT` range are a 404, not a 500.

## Escalate when
- The driver is the component: one per language (see the language's file in `languages/`). Not a reason to take an ORM.
- Many relations, eager loading, pagination across many screens: the language's established
  query builder or ORM (Eloquent, `sqlx`, `sqlc`, ...).

## Tests
- Refuse to reset any database whose name doesn't end in `_test`, so a wrong `DATABASE_URL`
  can't wipe the development database.
- A separate test database (`./run test` provides one). Each test starts from a known state:
  drop every table (as `migrate:fresh` does) and migrate, or run each test in a transaction
  that is rolled back. Tests in one package must not share rows.
- A user cannot read, change or delete another user's rows.
