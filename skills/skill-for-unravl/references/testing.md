# Tests

**Laravel's decision:** feature tests that exercise the app through HTTP, unit tests for small
pieces, a fresh database for each test, and helpers to act as a user. Always chosen; run on every
change with `./run test`.

## Behaviour
- Tests build the app exactly as bootstrap does, with `APP_ENV=testing`, `APP_DEBUG=false` and the
  test database (`./run test` passes its `DATABASE_URL`), reset and migrated in setup (see
  `database.md`). Run test packages serially if they share the database (`go test -p 1`,
  `RUST_TEST_THREADS=1`, or a lock).
- Requests are sent to the app in-process: no ports, no sleeps.
- Helpers: `actingAs(user)` per request (a bearer token or a session with the user id), so one
  test can switch users for ownership checks; JSON request/response helpers; a session/cookie
  jar that persists across requests in one test.
- Fakes, not mocks, for the outside world: in-memory mail transport, fixed clock. Don't mock the
  app's own code.

## Use the standard test runner
`go test`, `cargo test`, `node --test`, `unittest`/`pytest`, PHPUnit (PHP has none built in: a dev
dependency with a row). Add assertion libraries only if the standard ones get in the way.

## What to test
- Every route: happy path status and body.
- Every non-negotiable that applies (SKILL.md): auth required, ownership, CSRF, escaping, hashed
  passwords and tokens.
- Validation failures for the fields that matter, with the error format.
- 404, 405, and a 500 that hides details.
- `GET /up` is 200 without auth; the listening rules (`SERVER_HOST`/`SERVER_PORT`, `PORT`,
  `LARAVEL_CLOUD` as `1`, `true`, `on` or `yes`, in any case) as a unit test of the config.
