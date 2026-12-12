# Decisions
Skill: skill-for-unravl 0.5.2
Brief: a JSON API where token-holding users list (newest first, optional `?tag=`), add and delete their own bookmarks; users and tokens are created with `artisan`.
Language: Ruby 4.0, runtime image ruby:4.0
Target: Laravel Cloud (not yet deployed)

| Capability | Needed | Tier | Library | Why |
|---|---|---|---|---|
| HTTP server | yes | component | `puma` ~> 8.2 (1 native extension, 1 transitive gem: `nio4r`) | Ruby's standard library has had no HTTP server since 3.0; Puma is what Laravel Cloud's Rack launcher runs |
| Rack interface | yes | component | `rack` ~> 3.2 (no transitive gems) | the interface between Puma and the app; also gives `Rack::Head`, `Rack::Lint` and `Rack::Utils.secure_compare` |
| Routing and controllers | yes | bespoke | - | a table of (verb, pattern, action) in `app/support/router.rb`; 4 routes |
| Responses | yes, JSON only | bespoke | `json` (default gem) | API resources shape `{"data": ...}`; HTML only for error pages outside `/api/` (inline, escaped with `ERB::Util.h`) |
| Database and models | yes | component | `pg` ~> 1.7 (precompiled with libpq + TLS; no transitive gems) | Postgres driver; the brief allows SQLite but does not require it, and the skill and the Laravel Cloud target rule SQLite out |
| Connection pool | yes | bespoke | - | a `Thread::Queue` of slots, size `DB_MAX_CONNECTIONS` (10) = Puma's max threads |
| Migrations | yes | bespoke | - | `-- up` / `-- down` SQL files in `database/migrations`, advisory lock on a dedicated connection |
| Validation | yes | bespoke | - | rules for 4 fields (`url`, `title`, `tags`, `tags.*`) plus the `tag` query parameter |
| Login with sessions | no | - | - | no browser users; no passwords, so password hashing is "no" too |
| API tokens | yes | bespoke | - | `SecureRandom`, `Digest::SHA256`, `Rack::Utils.secure_compare` |
| CSRF | no | - | - | token-only API, no cookies |
| Mail | no | - | - | nothing to send |
| Queues | no | - | - | nothing runs in the background |
| Cache | no | - | - | nothing worth caching |
| Console commands | yes | bespoke | - | `artisan`: list, serve, migrate, migrate:fresh, migrate:rollback, user:create, token:create |
| Config and `.env` | yes | bespoke | - | a 15-line `.env` loader and a `Data` config |
| Errors and logging | yes | bespoke | - | `$stderr` directly (Ruby 4.0 no longer ships `logger` as a default gem); credentials redacted |
| Tests | yes | component (test group) | `minitest` ~> 6.1, `rack-test` ~> 2.3 (2 transitive gems via minitest: `drb`, `prism`) | the skill's choice for Ruby; minitest is a bundled gem, so it is listed |
| Views | no | - | - | JSON API |
| Proxy trust (`X-Forwarded-*`) | no | - | - | the app uses neither the client IP nor the scheme |
| Pagination | no | - | - | not in the brief |
| Deployment target | yes | - | - | Laravel Cloud: `laravel-cloud.json`, preflight with `cloud-deploy-for-laravel-cloud` |

## Choices where the brief or the skill left a gap

| Question | Decision |
|---|---|
| SQLite ("SQLite is fine") vs Postgres | Postgres. The skill's default, its `run` contract and the Laravel Cloud target all need it; "fine" is a permission, not a requirement. |
| Validation rules | `url`: required, string, url (http/https), max 2048. `title`: string, max 255 (null when absent). `tags`: array, max 20 items; each item required, string, max 50 ("short"). Query `tag`: string, max 50. |
| Type failure on a scalar (`"url": 123`) | Only "must be a string"; the field's other rules are skipped, as the skill says for list/scalar mismatch. Numbers are never stringified. |
| Tags | Stored as sent (order kept, duplicates kept), trimmed; the `?tag=` filter is an exact, case-sensitive match. |
| Someone else's bookmark | 404 (existence is private), same as a missing id. One `DELETE ... WHERE id = $1 AND user_id = $2`. |
| `{id}` constraint | Checked by the router (ASCII digits, fits a signed 64-bit integer), so a bad id is 404 before auth, as Laravel's `whereNumber()` route constraint would be; OPTIONS on it is 404 too. |
| Which routes read input | Every route except `/up` reads query and body after auth, so `%ZZ` in a query or an invalid JSON body is a 400 on any API route; `/up` reads nothing. A malformed path is a 400 before routing (it can't be matched). |
| JSON comments | Ruby's `json` accepts `/* */` and `//` comments with no option to refuse them; a parsed body that has `/` outside its strings is treated as invalid JSON (400), as PHP and Go would. |
| Trimming | Laravel's TrimStrings set: Unicode whitespace plus U+FEFF, U+200B, U+200E, at both ends, recursively through lists. |
| Error messages for 404/405 | `Not Found`, `Method Not Allowed` (the skill's wording), not Laravel PHP's "The route ... could not be found." |
| `/up` body | `{"status":"up"}` (JSON, the app is an API). |
| Timestamps | Generated in Ruby (UTC, whole seconds) and stored in `TIMESTAMP(0)`; output `...T..:..:...000000Z`. `updated_at` exists on every table but is not in the bookmark resource (the brief lists the fields). |
| Request deadline | Every request that reaches the database is cut off after 25 s (500), since a paused or unreachable server would otherwise hang a query past the server-side `statement_timeout`; a connection interrupted mid-query is closed, not reused. |
| Console argument count | Exactly the positional arguments the usage line shows (`<name>` is one argument; quote it). Too few or too many: usage line, exit 1. |
| `user:create` validation | email: a simple `local@domain` shape (no spaces, one `@`), stored trimmed and lowercased; name: required, max 255. Duplicate email: "The email has already been taken.", exit 1. |
| Invalid `SERVER_PORT` | Ignored (the port chosen from `PORT`/default stays), as an invalid `PORT` is. |
| `LOG_CHANNEL`, `APP_URL` | Not read: logs always go to stderr, and the app builds no absolute URLs. Not in `.env.example`. |
| Lock file platforms | `aarch64-linux` and `x86_64-linux` only (Cloud is ARM64; Docker on Intel is x86_64). |
