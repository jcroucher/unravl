# Decisions
Skill: skill-for-unravl 0.5.2
Brief: A JSON API where token-holding clients list (newest first, `?tag=` filter), add and delete their own bookmarks; users and tokens are created from the command line.
Language: Rust 1.100.1 (edition 2024), runtime image rust:1
Target: Laravel Cloud (not yet deployed)

| Capability | Needed | Tier | Library | Why |
|---|---|---|---|---|
| HTTP server | yes | component | `axum` 0.8 (features `http1`, `tokio` only) + `tokio` 1 (`rt-multi-thread`, `macros`, `net`, `signal`, `time`) | Rust's standard library has no HTTP server; axum is the one `languages.md` names. ~45 transitive crates (hyper, tower, http...) |
| Routing and controllers | yes | component (from axum) | - | axum includes a router (`routing.md`: use it rather than writing another). Trailing-slash stripping, the `{id}` digits rule, `Allow` on 405/OPTIONS are bespoke middleware |
| Responses | yes, JSON API only | bespoke | `serde` (derive) + `serde_json` | no JSON in std. Resources are `#[derive(Serialize)]` structs so key order is the declared order; `errors` is serialised in rule order by hand. ~5 transitive crates |
| Database and models | yes | component | `tokio-postgres` 0.7 | std has no Postgres driver. Postgres, not SQLite: the brief allows SQLite but the target is Laravel Cloud, which doesn't support it, and the preflight runs Postgres. ~30 transitive crates |
| Connection pool | yes | component | `deadpool-postgres` 0.15 | `languages.md` names it; pool of `DB_MAX_CONNECTIONS` (10), lazy (no connection until the first query), wait/create timeouts. ~5 transitive crates |
| Postgres TLS | yes | component | `tokio-postgres-rustls` 0.14 (`ring`), `rustls` 0.23 (default features off: `ring`, `std`, `tls12`), `webpki-roots` 1 | hosted Postgres needs TLS. `ring` chosen over `aws-lc-rs`: smaller and no cmake/nasm; trade-off: ring's provider is in security-only maintenance and has no post-quantum key exchange. `require`/`prefer` encrypt without checking the certificate (accept-any verifier through rustls' `danger` API, handshake signatures still checked); `verify-ca` checks the chain only; `verify-full` checks chain and host name against webpki roots. ~8 transitive crates |
| Migrations | yes | bespoke | - | `.sql` files with `-- up` / `-- down`, embedded with `include_str!`; advisory lock on one pooled connection held for the run |
| Validation | yes | bespoke | - | four fields (`url`, `title`, `tags`, query `tag`) |
| Login with sessions | no | - | - | token-only API; no passwords, so password hashing is also no |
| API tokens | yes | bespoke + components | `sha2` 0.11, `getrandom` 0.4, `subtle` 2 | std has no sha256, secure random or constant-time compare (`languages.md`). Hex encoding is bespoke. ~6 transitive crates |
| CSRF | no | - | - | no sessions, no cookies |
| Mail | no | - | - | nothing to send |
| Queues | no | - | - | nothing runs in the background |
| Cache | no | - | - | nothing to cache |
| Console commands | yes | bespoke | - | `serve`, `list`, `migrate`, `migrate:fresh`, `migrate:rollback`, `user:create`, `token:create` in the same binary |
| Config and `.env` | yes | bespoke | - | small `.env` reader; real environment wins |
| Errors and logging | yes | bespoke | - | stderr, credentials redacted; panics caught by spawning the handler (no `tower-http`) |
| Tests | yes | bespoke (`cargo test`) | `tower` 0.5 (dev, `util`) | `ServiceExt::oneshot` for in-process requests (`languages.md`) |
| Pagination | no | - | - | not in the brief; the list returns every bookmark of the user |
| Proxy trust (`X-Forwarded-*`) | no | - | - | the app uses neither client IP nor scheme |
| Deployment | yes (Laravel Cloud) | - | - | `laravel-cloud.json`; checked with the cloud-deploy-for-laravel-cloud preflight |

## Choices where the skill or brief left room
- Limits: `url` max 2048 characters; `title` max 255; `tags` max 20 items; each tag `required|string|max:50` (brief: "short strings"); query `tag` `string|max:50`. Tags are stored as given (trimmed, case kept, duplicates kept) in a `JSONB` column with an array `CHECK`; `?tag=` is an exact, case-sensitive match.
- Someone else's bookmark is a 404 on delete (its existence is private), the same as a missing one.
- A value of the wrong type (number, boolean, object, or a list for a string field) gets only the type message ("must be a string" / "must be an array"); its format and size rules are skipped, extending `validation.md`'s "wrong shape" rule to every type mismatch.
- A malformed path (`%ZZ`, invalid UTF-8, `%00`) is a 400 before routing: no route can match it, and `http.md` says malformed input "anywhere in the path" is a 400. A malformed query string is checked after auth (CHANGELOG 0.5.1: `?tag=%ZZ` without a token is 401) on every authenticated route.
- Paths are matched on the raw (still percent-encoded) path, as sent: `/api/bookm%61rks` is a 404.
- `DATABASE_URL` missing in production, or unparseable anywhere: the binary prints a redacted error and exits 1 at startup (the Rust answer to "fail at startup"; there is no per-request bootstrap to answer a 500 from).
- A `statement_timeout` query parameter in `DATABASE_URL` is taken out before the driver parses the URL (tokio-postgres rejects unknown keys) and wins over `DB_STATEMENT_TIMEOUT`; so does a `statement_timeout` inside `options`.
- Every request has a 25-second deadline (500 when it passes), so a request never hangs on a paused database even though Postgres' own `statement_timeout` can't fire then.
- `APP_URL`, `LOG_CHANNEL`, `MAIL_*` are not read: nothing builds absolute links or sends mail, and logs always go to stderr.
- Locally `./run` uses debug builds (`target/debug/app`) for speed; Cloud builds `cargo build --release`.
- `./run`'s Postgres has TLS on (Postgres' snakeoil certificate, plain connections still allowed), so the tests can check that `sslmode=require` encrypts and `verify-full` rejects a self-signed certificate.
- Laravel Cloud settings are in `laravel-cloud.json` (build `cargo build --release`, start `app`, deploy `app migrate --force`, health `/up`, `LARAVEL_CLOUD=1`). The cloud-deploy-for-laravel-cloud 0.3.0 preflight passes (11 passed, 0 failed, 0 warnings).
