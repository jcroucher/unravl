# Rust

Read with `../languages.md` (the shared `run` contract and caches) and `../porting.md`.

The layout is modelled on Laravel's own Cloud starter (`laravel/cloud-starter-laravel-rust`, built
on Laravel Rust), so a developer moving between a framework app and a skill-built app finds most
things in the same places. Some rows are this skill's own: the starter writes migrations as Rust
code, not `.sql` files; its `main.rs` calls `app::configure().run()`, not `app::run()`, and keeps test helpers in `src/testing.rs`.

## Role map

| Role | Where |
|---|---|
| Entry point | `src/main.rs` (thin) → `app::run()`; package `app` |
| Bootstrap | `src/app.rs`, re-exported from `src/lib.rs` |
| Routes | `src/routes/api.rs`, `src/routes/web.rs` |
| Controllers | `src/http/handlers/` |
| Middleware | `src/http/middleware/` |
| Models | `src/models/` |
| Mail | `src/mail.rs` |
| Support | `src/support/` |
| Config | `src/config/` |
| Migrations | `database/migrations/*.sql` via `include_str!` |
| Views | `resources/views/*.html` |
| Console | `src/console/`; same binary: `app <cmd>` |
| Tests | `tests/*.rs` + shared helpers (`tests/common/mod.rs`) |

## Tier split

| Capability | Tier |
|---|---|
| HTTP server | component (`axum` + `tokio`) |
| Routing | from axum |
| Postgres driver | component (`postgres`, or `tokio-postgres` + a small pool) |
| JSON | component (`serde_json`) |
| Password hashing | component (`bcrypt` or `argon2`) |
| Secure random, sha256 | component (`getrandom`, `sha2`) |
| Constant-time compare | `subtle` crate or compare fixed-length digests |
| HTML templates (escaping) | component (`askama` or `minijinja`) |
| Mail | component (`lettre`) |
| Tests | bespoke (`cargo test`) + `tower` (dev) |

## Runtime image and version

| Local image | Version pin | Caches inside the app folder (gitignored) |
|---|---|---|
| `rust:1` | `rust-toolchain.toml` (Cloud builds with it, else a recent stable); `rust-version` in `Cargo.toml` only declares the minimum | `CARGO_HOME=/app/.cache/cargo`, `target/` |

## Notes

- Package `app`, app code in `src/lib.rs`, a thin `src/main.rs`; integration tests in `tests/`
  can only reach the library. Shared test helpers in `tests/common/mod.rs` (the Laravel Rust
  starter keeps its helpers in `src/testing.rs`). One binary, so Laravel Cloud's start-command
  detection is unambiguous (set `default-run = "app"` anyway).
- Pin the toolchain in `rust-toolchain.toml`: Cloud's rustup installs the pinned version during
  the build. Pin the version in the local `rust:1` image, because `./run` runs as your user and
  that image's rustup folders belong to root, so it can't install another one locally.
  `rust-version` in `Cargo.toml`, as the Laravel Rust starter has, only declares the minimum.
- With `axum`: default features off, enable only what's used. `.fallback(...)` and
  `.method_not_allowed_fallback(...)` for proper 404/405 bodies. Auth with `route_layer`, not
  `layer`, so unmatched routes are 404/405 rather than 401. Strip trailing slashes before routing.
- Panics → 500: `tower-http`'s `CatchPanicLayer` or spawn each handler and map a `JoinError`.
- Postgres: the sync `postgres` crate behind `spawn_blocking`, or `tokio-postgres` with a small
  pool (`deadpool-postgres`); record which. `NoTls` is not enough for hosted Postgres: add
  `tokio-postgres-rustls` (with `rustls` + `webpki-roots`) or `postgres-native-tls`. Follow
  libpq's meaning: `require` encrypts **without** checking the certificate (a rustls verifier
  that accepts any certificate but still checks handshake signatures), `verify-ca`/`verify-full`
  check against the root store. tokio-postgres 0.7 rejects `verify-ca`/`verify-full` in the URL:
  map them before parsing. rustls' crypto providers (`aws-lc-rs`, the default, and `ring`) both
  need a C compiler; `ring` is smaller, in security-only maintenance, and its rustls provider is
  marked deprecated in recent 0.23 releases (no post-quantum key exchange). Record the choice.
  The accept-any-certificate verifier for `require` is the one place the app touches TLS
  itself: keep it to rustls' documented `danger` API, and test that `verify-full` rejects a
  self-signed certificate.
- Compare secrets with the `subtle` crate (`ConstantTimeEq`), not a hand-written loop.
- Bind `::` with `tokio::net::TcpListener` (dual-stack on Linux).
- The package is named `app`; keep bootstrap in `src/app.rs` and re-export what `main.rs` and
  tests need from `src/lib.rs`, as the Laravel Rust starter does (`pub use app::{configure,
  create}`).
- Tests share one database: set `RUST_TEST_THREADS = "1"` under `[env]` in `.cargo/config.toml`,
  so plain `cargo test` is serial too.
- Integration tests use `tower::ServiceExt::oneshot` (`tower` as a dev dependency).
