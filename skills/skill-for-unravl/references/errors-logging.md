# Errors and logging

**Laravel's decision:** one exception handler turns errors into responses (details only in
debug), and logs go to a configurable channel (a file or stderr).

## Behaviour
- Known HTTP errors (`abort`) → their status and message, in JSON or HTML (see `http.md`).
- Validation → 422 / redirect (see `validation.md`).
- Anything else → 500 "Server Error", logged with its detail to stderr. With `APP_DEBUG=true` the
  message may be shown; never a stack trace on a non-local environment.
- Never log passwords, tokens, `Authorization` headers or full request bodies.
- Database drivers often put the connection URL, password included, in their errors (libpq does,
  for a URL it can't parse). Before logging or printing any error, replace anything shaped like
  `scheme://user:password@` with `scheme://[redacted]@`, and never print `DATABASE_URL`.

## Bespoke (default)
The language's standard logger to stderr (`LOG_CHANNEL=stderr`); Docker, Laravel Cloud and most
hosts collect stdout and stderr. In Rust and Go, panics in handlers are recovered into a 500 by
middleware.
- Errors during bootstrap (bad config, a malformed `DATABASE_URL`) go through the same handler:
  log the detail, answer a plain 500, never print config values. In PHP, wrap `public/index.php`
  and `artisan` in a try/catch, because a fatal error before the handler is set up can be
  displayed, and its stack trace can include config values.

## Escalate when
- Several channels, structured logs shipped elsewhere, error tracking: the language's established
  logging library or the service's SDK.

## Tests
- Unknown route → 404 in the right format; a forced error → 500 with no internal detail when debug
  is off. Silence the expected log line in that test.
- A malformed `DATABASE_URL` with a password: the password appears in no output.
