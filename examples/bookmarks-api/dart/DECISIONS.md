# Decisions
Skill: skill-for-unravl 0.6.0
Brief: a JSON API where users created from the command line save, list (newest first, `?tag=` filter) and delete their own bookmarks, authenticated with API tokens.
Language: Dart 3.14 (AOT-compiled with `dart compile exe`), runtime image dart:stable
Target: any host that runs a container (not Laravel Cloud); `Dockerfile` builds the image

| Capability | Needed | Tier | Library | Why |
|---|---|---|---|---|
| HTTP server | yes | bespoke | - (`dart:io` `HttpServer`) | Dart's SDK has an HTTP/1.1 server; see Language map for what it does wrong and how the app copes |
| Routing and controllers | yes | bespoke | - | three routes plus `/up`: a small `(method, pattern, handler)` table in `lib/support/router.dart` |
| Responses | yes, JSON only | bespoke | - (`dart:convert`) | API Resources shape (`{"data": ...}`); HTML only for error pages to non-JSON clients outside `/api/` |
| Database and models | yes | component | `postgres` 3.7.1 (pub.dev; latest per `dart pub outdated` on 12 Dec 2026; release date not checked, no web access) | Dart's SDK has no Postgres driver; this one has a pool, TLS and parameterised queries |
| Engine | yes | Postgres | - | the brief allows SQLite, but the target is a container host with no promised persistent disk; the skill says SQLite only for one machine with a persistent disk |
| Migrations | yes | bespoke | - | `.sql` files with `-- up`/`-- down` in `database/migrations`, embedded into the binary by `tool/embed_migrations.dart` (Dart has no `embed`) |
| Validation | yes | bespoke | - | rules used: required, string, url, max, array (list), max items, list items |
| Login with sessions | no | - | - | users never log in; tokens only |
| Password hashing | no | - | - | users have no password (`auth-tokens.md`) |
| API tokens | yes | bespoke + component | `crypto` 3.0.8 (pub.dev, dart.dev publisher; latest on 12 Dec 2026) | Dart's SDK has no sha256; `Random.secure()` is the SDK's secure random; `Digest ==` in `crypto` is a constant-time comparison |
| CSRF | no | - | - | token-only API, no cookies |
| Mail | no | - | - | nothing to send |
| Queues | no | - | - | nothing runs in the background |
| Cache | no | - | - | nothing to cache; no public routes that write |
| Throttling | no | - | - | no public route writes or sends (`/up` only reads) |
| Console commands | yes | bespoke | - | `migrate`, `migrate:fresh`, `migrate:rollback`, `user:create`, `token:create`, `list`, `serve`: a map from name to function |
| Config and `.env` | yes | bespoke | - | small `.env` loader and a `Config` class |
| Errors and logging | yes | bespoke | - | one handler in the kernel; log lines to stderr with URL credentials redacted |
| Tests | yes | component (dev) | `test` 1.34.0 (pub.dev, dart.dev publisher) | Dart's SDK ships no test runner; `package:test` is the standard one (`dart test`). Brings 39 more transitive dev packages (analyzer, shelf, ...), none in the app binary |
| Trust proxy headers | no | - | - | the app uses neither the client IP nor the scheme |
| Deployment | yes | bespoke | - | multi-stage `Dockerfile`: AOT binary on `scratch` with Dart's `/runtime`; `migrate --force` is a separate deploy step |

Runtime dependencies `postgres` and `crypto` bring 9 transitive packages (async, buffer, charcode, collection, meta, path, pool, stack_trace, stream_channel). `pubspec.lock` is the lock file.

## Own choices (not settled by the brief or the skill)

- **Bookmark rules.** `url`: required, string, url, max 2048 characters. `title`: optional, string, max 255. `tags`: optional list, at most 20 items; each item required, string, max 50 characters ("short strings"). Tags are kept as sent (trimmed), not lowercased or de-duplicated. `?tag=`: optional string, max 50; exact, case-sensitive match.
- **Someone else's bookmark** is a 404, same as a missing one (its existence is private).
- **No pagination**: the brief asks for the user's list; none was asked for.
- **Table** `bookmarks(id, user_id → users ON DELETE CASCADE, url TEXT, title TEXT NULL, tags JSONB CHECK array, created_at, updated_at)`, index on `(user_id, created_at)`. Newest first is `ORDER BY created_at DESC, id DESC`.
- **`/up`** answers a short HTML page, like Laravel's.
- **Header limit.** `dart:io` has no limit on request header size, so the server adapter answers 431 `{"message": "Request Header Fields Too Large"}` when the headers add up to more than 16 KB (the skill allows 431 and asks for at least 8 KB).
- **Malformed path** (`%FF`, `%00` in the path) is a 400 before routing (the path has to be decoded to route it); malformed query is a 400 when the action reads it, after auth (`http.md` order).
- **`DATABASE_URL` parameters.** Read: `sslmode`, `connect_timeout` (seconds), `statement_timeout` (Postgres syntax, e.g. `5000` or `5s`). Other parameters are ignored. `sslmode` absent means `prefer`: the driver has no `prefer` (it treats `prefer` as `require`), so the app tries TLS on the first connection and falls back to plain only if the server says it has no TLS.
- **Duplicate keys in a JSON body**: last wins (as Go's and PHP's decoders); they are valid JSON syntax.
- **Console arguments**: `user:create` takes exactly `<email> <name>` (quote a name with spaces); missing or extra arguments print the usage line and exit 1. The email must contain one `@` with text on both sides and no whitespace ("The email field must be a valid email address.").
- **Build output** goes to `build/app`, not `bin/app`: in Dart, `bin/` holds the entry point's source.
- **Reason phrases.** `dart:io` has no reason phrase for 422 or 431 (it sends `Status 422`); the adapter sets "Unprocessable Content" and "Request Header Fields Too Large".
- **Huge unread bodies.** After a 413 for a `Content-Length` over the cap, the adapter cancels the body and closes the connection instead of waiting for bytes it will not read.
- **Production image** runs as an unprivileged user on `scratch`, works with `--read-only`; `DATABASE_URL` missing with `APP_ENV=production` exits 1 at startup with "DATABASE_URL is required in production."
- **Image**: `dart:stable` locally and in the `Dockerfile` (the image given for this build); the SDK floor is pinned in `pubspec.yaml` (`sdk: ^3.14.0`).

## Language map

Dart has no file in `references/languages/`; worked out from `porting.md`.

| Role | Where |
|---|---|
| Entry point | `bin/app.dart`; `dart compile exe` builds one binary `app`: no arguments or `serve` serves, otherwise a command (`./app migrate --force`) |
| Bootstrap | `lib/bootstrap/app.dart` (`App.create(config)`; `app.handle(request)` is what the server and the tests call) |
| Routes | `lib/routes/api.dart` |
| Controllers | `lib/http/controllers/bookmark_controller.dart` |
| Middleware | `lib/http/middleware/authenticate.dart` |
| Models | `lib/models/` (`user.dart`, `bookmark.dart`, `personal_access_token.dart`) |
| Support | `lib/support/` (kernel, router, request/response, validator, database, migrator, log, server adapter) |
| Config | `lib/config/config.dart` |
| Migrations | `database/migrations/*.sql`, embedded as `lib/database/migrations.g.dart` by `dart run tool/embed_migrations.dart` (run by `./run` before build and test, and by the `Dockerfile`) |
| Views | none (JSON API); error pages are built in `lib/support/http.dart` with escaping |
| Console | `lib/console/commands.dart`; same binary |
| Tests | `test/feature/*_test.dart`, `test/unit/*_test.dart`, helper `test/helpers.dart`; `dart test -j 1` (files share one database) |

| Concern | Tier and library |
|---|---|
| HTTP server | bespoke, `dart:io` `HttpServer` |
| Postgres driver | component, `postgres` 3.7.1 |
| Password hashing | not needed |
| Secure random | bespoke, `Random.secure()` (`dart:math`) |
| sha256 | component, `crypto` |
| Constant-time compare | `crypto`'s `Digest ==` (XOR-accumulate over equal-length digests; both sides are sha256 digests, so lengths always match) |
| HTML escaping | bespoke, `HtmlEscape` from `dart:convert` (error pages only) |
| Mail | not needed |
| Test runner | component (dev), `test` |
| Local image | `dart:stable` (Dart 3.14.3) |
| Version pin | `environment: sdk: ^3.14.0` in `pubspec.yaml` |
| Lock file | `pubspec.lock` |
| Caches in the app folder | `PUB_CACHE=/app/.cache/pub`, `.dart_tool/`, `build/` (all gitignored) |
| Listening | `HttpServer.bind('::', port, v6Only: false)` accepts IPv4 too; `PORT`/`LARAVEL_CLOUD`/`SERVER_HOST`/`SERVER_PORT` per SKILL.md, in `Config` |
| SIGTERM | `ProcessSignal.sigterm.watch()` → `HttpServer.close()` (stops listening, closes idle connections, lets in-flight requests finish), exit after `SERVER_SHUTDOWN_TIMEOUT` at the latest |

### Answers to `porting.md` section 7 (each has a test)

- **`//x`, `/x/`, `/a/../b`**: `dart:io` never redirects. `//x` arrives as host `x`: the adapter rebuilds `//x` and it is a 404. Trailing slashes are stripped by the kernel. **`/a/../b` and `/a/./b` are resolved to `/b` by `dart:io` (`Uri.parse`) before the app sees them, and the raw request line is not available**, so they are matched as `/b`. Deviation from "paths are matched as sent"; no redirect happens.
- **`%FF`, `%ZZ`**: `%FF` (invalid UTF-8) and `%00` stay encoded, and the app answers 400. **`%ZZ` (and a lone `%`) is rewritten by `dart:io` to `%25ZZ`**, which is indistinguishable from a client that really sent `%25ZZ`; the app reads it as the text `%ZZ`. Deviation: no 400 for bad percent-escapes. Working around it would mean writing an HTTP/1.1 parser, which the skill puts at the component tier, and pub.dev has no maintained server that doesn't use `dart:io`'s parser.
- **HEAD**: the router answers HEAD for every GET route; `dart:io` drops the body and keeps `Content-Length`. **OPTIONS**: the router, with `Allow`.
- **Body cap**: `dart:io` has none. The kernel refuses a `Content-Length` over 2 MiB before reading, and counts bytes of a chunked body, stopping at the cap.
- **Errors in responses**: `dart:io` prints nothing into responses.
- **Router 404/405**: bespoke router, so always the app's JSON or HTML.
- **`::` and IPv4**: yes, with `v6Only: false`.
- **JSON parser**: `jsonDecode` rejects comments, trailing commas and `NaN` and raw control characters; duplicate keys last-wins; **it silently replaces a lone surrogate (`"\ud800"`) with U+FFFD**, so the app scans the body's `\u` escapes first and answers the invalid-JSON 400. Invalid UTF-8 is caught by a strict `utf8.decode`. `\u0000` decodes to NUL, which the app answers with 400 "Bad Request".
- **URL/form decoder**: `Uri.decodeQueryComponent` throws on invalid UTF-8 (`%FF`) → 400. Form bodies aren't read (no HTML forms).
- **Number vs string**: `jsonDecode` gives `int`, `double` or `String`; the validator never converts a number to a string.
- **`sslmode`**: the driver reads it only through its own URL parser, maps `prefer` to `require`, and defaults to `require`; the app parses the URL itself and implements `prefer` (above). `require` encrypts without verifying, as libpq.
- **Timeouts in the URL**: the driver's parser rejects `statement_timeout` as unknown; the app reads it itself. `connect_timeout` is honoured.
- **Pool wait**: every request's action runs under a 30-second limit that includes waiting for a pool connection (500 after that).
- **Advisory lock**: `migrate` opens its own dedicated connection, not a pooled one.
- **Template escaping**: no templates; error pages escape with `HtmlEscape`.
- **Constant-time compare**: `Digest ==`; different lengths return false early, which can't happen for two sha256 digests.
- **bcrypt**: not used. **Secure cookies**: not used.
- **Passwords in errors**: `Uri.parse`'s `FormatException` contains the whole URL; the app replaces it with its own message, and the logger redacts `scheme://user:pass@` in every line.
- **`PORT` and SIGTERM**: unit test of the config, and a test that an in-flight request finishes after shutdown starts.
- **Clean build, no `.env`, non-root**: `./run` runs as the host user; `Dockerfile` builds from a clean copy.
