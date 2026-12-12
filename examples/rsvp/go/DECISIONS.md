# Decisions
Skill: skill-for-unravl 0.5.3
Brief: A small server-rendered site where organisers register, create events and see who has RSVP'd; guests RSVP yes/no on a public page by link, and the organiser gets an email per RSVP.
Language: Go 1.27, runtime image golang:1
Target: Laravel Cloud (not yet deployed)

| Capability | Needed | Tier | Library | Why |
|---|---|---|---|---|
| HTTP server | yes | bespoke | - | net/http; graceful shutdown with `Server.Shutdown` |
| Routing and controllers | yes | bespoke | - | net/http ServeMux handles method + path patterns; a thin wrapper gives HTML/JSON 404/405 with `Allow` |
| Responses | yes (HTML pages) | bespoke | - | html/template; errors answer JSON only when the request expects JSON |
| Database and models | yes | component | github.com/jackc/pgx/v5 | stdlib has database/sql but no Postgres driver; used through its `stdlib` adapter (`database/sql`); 5 transitive modules (pgpassfile, pgservicefile, puddle/v2, x/sync, x/text) |
| Engine | Postgres | - | - | brief says "SQLite is fine", but the target is Laravel Cloud, which doesn't support SQLite; the skill's default is Postgres |
| Migrations | yes | bespoke | - | embedded `.sql` files with `-- up` / `-- down`, advisory lock on one connection |
| Validation | yes | bespoke | - | a few rules: required, string, max, min, email, date, in, confirmed, unique (in controller) |
| Login with sessions | yes | bespoke | - | `sessions` table, cookie `rsvp_session` |
| Password hashing | yes | component | golang.org/x/crypto (bcrypt) | Go's stdlib has no bcrypt; only its `bcrypt` and `blowfish` packages are compiled in, no further modules. Cost from `BCRYPT_ROUNDS` (12; tests use 4, as Laravel's phpunit.xml does) |
| API tokens | no | - | - | browser users only |
| CSRF | yes | bespoke | - | sessions + forms |
| Mail | yes | bespoke | - | net/smtp + mime + mime/quotedprintable; headers encoded with `mime.QEncoding` and `net/mail.Address`; subject's event title cut to 60 characters so the line stays short (no folding). Transports: `smtp://` (STARTTLS when offered, auth only over TLS), `file` (local default, `storage/mail/*.eml`), `log`, `array` (tests). Sent inline; a failure is logged and the RSVP still succeeds |
| Queues | no | - | - | one email per RSVP is sent inline |
| Cache | yes (rate limits only) | bespoke | - | a `cache` table for the login throttle and the public RSVP throttle; no `remember`, nothing slow to cache |
| Public form throttle | yes | bespoke | - | `POST /e/{slug}/rsvps`: 10 per minute per client IP (the skill's default), 429 + `Retry-After` |
| Public form overwrites | no updates | - | - | a second RSVP with the same email for the same event is a validation error ("The email has already responded to this event."), never an update; guests get no edit secret because the brief doesn't ask for changing an answer |
| Public link | yes | bespoke | - | events get a random 32-hex-char slug (`crypto/rand`): `/e/{slug}` |
| Console commands | yes | bespoke | - | `list`, `migrate`, `migrate:fresh`, `migrate:rollback` in the same binary |
| Config and `.env` | yes | bespoke | - | small `.env` loader; real env wins |
| Errors and logging | yes | bespoke | - | stdlib `log` to stderr; `scheme://user:pass@` and `password=` redacted before anything is logged or printed |
| Tests | yes | bespoke | - | `testing` + `httptest`, in-process, against `app_test` |
| Behind a proxy | yes (client IP) | bespoke | - | throttles use the client IP: on Laravel Cloud the last `X-Forwarded-For` entry, else the socket address. The scheme is not used (Secure cookies follow `APP_ENV`) |
| JSON request bodies | yes | bespoke | - | `http.md` says bodies are JSON when `Content-Type` contains `json`; accepted with the same rules, though the app's own pages only post forms |
| Uploads, scheduling, i18n | no | - | - | not in the brief |
| Deployment | Laravel Cloud | - | - | see `laravel-cloud.json` |

## Choices the skill left open
- Home (where login/register redirect) is `/events`.
- Event fields: `title` required, max 255; `date` required, `YYYY-MM-DD` (an HTML date input), message "The date field must be a valid date." (Laravel's wording; not in the skill's list); `location` required, max 255; `description` optional, max 5000.
- RSVP fields: `name` required max 255; `email` required, valid, max 255, unique per event; `response` required, `yes` or `no` ("The selected response is invalid.").
- "Valid email": `net/mail.ParseAddress` must accept it as a bare address with no display name (the skill doesn't define the rule; Laravel's default is RFC validation, which this approximates).
- Passwords: `min:8` plus a 72-byte cap for bcrypt, message "The password field must not be greater than 72 bytes." (Laravel has no such rule or message). Rule order follows Laravel Breeze: required, confirmed, min, the byte cap.
- A duplicate RSVP says "The email has already responded to this event." (a custom message for Laravel's `unique` rule).
- Login throttle: 5 failed attempts per email + IP per minute (the skill's rule), shown as a validation error on `email`; a success clears the count.
- CSRF failure page (HTML) says "Page Expired" and to go back and reload; JSON says "CSRF token mismatch.".
- Throttled RSVP (HTML) says "Too many requests. Please wait a minute and try again."; JSON gets Laravel's "Too Many Attempts.".
- The guest list (names, emails) is shown only to the organiser, never on the public page.
- The organiser's event page (`GET /events/{id}`) answers 404 for someone else's event (its existence is private).
- `MAIL_DSN=file` with `APP_ENV=production` logs instead of writing files ("never write files in production").
