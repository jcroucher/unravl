# HTTP: request, response, kernel, middleware

**Laravel's decision:** one entry point builds the app and hands it requests. A kernel runs
global middleware, then the router. Exceptions and errors become responses in one place, and
any code can stop a request with `abort(404)`. The same app object is used by the server and by
tests, in-process.

## Behaviour
- Bootstrap returns something that takes a request and gives a response (an `http.Handler`, a
  router value, a function). The server entry point and the tests both use it; the tests never
  need a real port.
- JSON vs HTML: a request expects JSON (Laravel's `expectsJson()`) if the type it prefers most in
  `Accept` (highest `q`, the first listed on a tie; a missing `q` is 1, an unreadable one 0, and
  `q=0` gets no special treatment, all as in Laravel) contains `/json` or `+json`, or if it sends
  `X-Requested-With: XMLHttpRequest` and accepts anything (no `Accept`, or `*/*` as its most
  preferred type, as Laravel's `acceptsAnyContentType()`). A path under `/api/` always gets
  JSON, as in all three Laravels (Laravel PHP's skeleton sets `shouldRenderJsonWhen` for
  `api/*`). `Accept: text/html,
  application/json` prefers HTML. Errors are answered in that format:
  - JSON: `{"message": "Not Found"}` with the status.
  - HTML: a small page with the status and message, escaped.
- `abort(status, message?)`: whatever is idiomatic for an early return with a status (a typed
  error, a `Result` with an HTTP error type, an exception). One place turns it into a response.
- Unexpected errors: log them (stderr), answer 500 with "Server Error". Never show internals
  unless debug is on.
- Request bodies: JSON when `Content-Type` contains `json`; form bodies only for apps with HTML
  forms. An app without HTML forms treats any other body (a form post included) as empty input.
  A body that isn't valid JSON is a 400 `{"message": "The request body is not valid JSON."}`, as
  in Laravel Go and Laravel Rust (the message is Go's; Laravel PHP treats it as empty input). Valid JSON that isn't an
  object is empty input, so validation answers 422, and so is a body that is empty or only whitespace.
  Never a crash.
- Input normalisation (Laravel's TrimStrings + ConvertEmptyStringsToNull): trim string values
  except passwords, then treat empty strings as null (passwords included).
- Body size capped at 2 MiB (2,097,152 bytes; uploads may raise it): over that, 413
  `{"message": "The POST data is too large."}` (Laravel Go's and Laravel Rust's limit; the
  message is the same in all three Laravels).
- Every response carries `X-Content-Type-Options: nosniff` and `X-Frame-Options: SAMEORIGIN`
  (Laravel Go adds both to every response; Laravel Rust to every response except `/up`).
- 405 responses include an `Allow` header.

## Exact behaviour at the edges
These rules apply to every app built with this skill, whatever it does. They settle the
questions any HTTP app meets, which builds in different languages would otherwise answer
differently. Each follows Laravel PHP, except where Laravel Go and Laravel Rust both do
something else; then it follows them. Where they disagree, or none has an answer, the rule is
this skill's own (`laravel-differences.md` lists every case, with what each Laravel does).
- **Order.** Route match (404, 405, OPTIONS) → body size (413) → auth (401) → reading the input
  (400 for invalid JSON or malformed input) → validation (422) → the action. A server-level body
  limit (Puma's, nginx's) may refuse a request before the app sees it, but only above twice the
  app's cap, so an ordinary oversized body still gets the app's 413 in the app's format. (Laravel
  PHP checks body size before routing; Laravel Go and Laravel Rust after, as here. Laravel Rust
  checks it before auth, as here; Laravel Go only when the body is read, after auth. Both parse
  the input after auth.)
  Apps with CSRF check it after the body size and before auth (403), as Laravel's `web`
  middleware does. The token is read from the form body, so the form parser keeps every field
  that parsed even if another is malformed; the malformed field is then the 400 after auth.
- **HEAD.** Every GET route answers HEAD with the same status and headers and no body, as in
  Laravel. A GET route's 401 is a 401 for HEAD too.
- **OPTIONS** on a known path: 200, empty body, an `Allow` header, no auth (as Laravel).
  On an unknown path: 404.
- **`Allow`** lists the path's methods, with `HEAD` wherever there is `GET`, in alphabetical order,
  joined by a comma and a space: `GET, HEAD, POST`. The same header on 405 and OPTIONS. (As
  Laravel Go and Laravel Rust; Laravel PHP lists them in route order, joined by `,` on OPTIONS
  and `, ` on 405.)
- **Paths are matched as sent.** No redirects to a cleaned-up path: a doubled slash
  (`//api/things`) makes a different path, so it is a 404, never a redirect. Trailing slashes
  are ignored, however many (`/api/things//`). Matching is case-sensitive. (Ignoring trailing
  slashes is as in all three Laravels; only Laravel PHP's shipped Apache `.htaccess` adds a
  redirect. The doubled-slash and case rules were not checked against them.)
- **Malformed input → 400** (this skill's own rule) `{"message": "Bad Request"}` (an HTML page
  for HTML clients): bad
  percent-encoding (`%ZZ`), bytes that aren't valid UTF-8, or a NUL character (`%00`, `\u0000`),
  anywhere in the path, the query, a form body or a string inside valid JSON. (A JSON body that
  isn't valid UTF-8 isn't valid JSON: it gets the invalid-JSON 400 below.) Never a 500. If the
  HTTP server itself rejects a malformed request line with its own plain 400 before the app sees it, that is
  acceptable. (No Laravel does this. Laravel PHP passes a NUL through, and the value stored in
  Postgres silently loses everything after it; Laravel Go drops a bad `%` pair; Laravel Rust
  decodes invalid UTF-8 lossily. The skill rejects it so the database never gets a value the
  client didn't send.) A JSON body that isn't
  valid JSON (bad syntax, invalid UTF-8, a raw control character inside a string, or a `\u`
  escape for half a surrogate pair, such as `"\ud800"`) gets the invalid-JSON 400 above. Don't
  let the parser replace a lone surrogate with U+FFFD.
- **Query strings and form bodies.** Only `&` separates parameters; `;` is part of a value. A
  repeated parameter keeps its last value, as PHP does. Values are trimmed and an empty value is
  absent, like body input. `name[]=x` makes `name` a list. Query parameters an action uses are
  validated like body fields (`validation.md`), with the same 422.
- **Error format.** Chosen per request as above, for every error from every route, including
  404s for unknown paths: a client that doesn't want JSON gets the HTML page, even from an API,
  outside `/api/`.
- **JSON output.** Object keys in a fixed, documented order: a record's fields in the order
  its resource declares them (`id` first, timestamps last), `errors` fields in the order
  their rules are declared. `<`, `>`, `&`, `/` and non-ASCII characters are written as
  themselves, not as `\u` escapes, as in Laravel Go and Laravel Rust. (Laravel PHP escapes `/`
  and non-ASCII, a `json_encode` default.)
- **Oversized headers.** The server's own limit applies (at least 8 KB). A 431, a 400 or closing
  the connection are all acceptable; never a 401 or a 500.

## Serving
- Listen per SKILL.md "Production shape": `127.0.0.1:8000` by default; all interfaces (`::`)
  and `PORT` on a host; `SERVER_HOST`/`SERVER_PORT` win.
- `GET /up` → 200, outside every middleware that touches sessions, auth, CSRF or the database,
  and whatever its query string or headers say (it is never a 400).
- On Laravel Cloud (`LARAVEL_CLOUD` is true, as SKILL.md defines it), and only if the app uses the client IP or
  scheme, trust `X-Forwarded-Proto` and `X-Forwarded-For`.
- On SIGTERM: stop accepting, finish in-flight requests, exit within `SERVER_SHUTDOWN_TIMEOUT`
  (20s).

## Middleware
A middleware wraps a handler: it can act before (check auth), after (add a header), or stop the
request (401). Use the language's natural shape: `func(http.Handler) http.Handler`, a Tower/axum
layer, a function that takes `(request, next)`. Global middleware go on the app; per-route ones in
the route list.

## Bespoke (default)
Use the standard library's request and response types where they exist. Add only the helpers
the app calls: `json(status, value)`, `redirect(to)`, `abort(status)`, `wantsJson(request)`,
`bearerToken(request)`.

## Escalate when
- The language has no usable HTTP server in its standard library (Rust): one HTTP library,
  with only the features used enabled. Record it.
- Streaming, HTTP/2 push, websockets at scale: the language's established library.

## Tests
Feature tests build the app as bootstrap does (with the test database, see `testing.md`) and send
requests to it in-process: `httptest` in Go, `tower::ServiceExt::oneshot` in Rust, calling the
handler directly elsewhere.
