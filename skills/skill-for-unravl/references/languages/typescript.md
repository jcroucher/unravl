# TypeScript (Node.js, Bun, Deno)

Read with `../languages.md` (the shared `run` contract and caches) and `../porting.md`.

Written from each runtime's documentation and registries and from probes run in the official
images (Node 22, 24 and 26), checked on 12 December 2026. Node is the main case; Bun and Deno
differ where their sections say.

## Role map

| Role | Where |
|---|---|
| Entry point | `src/main.ts`: no arguments (or `serve`) serves, anything else is a command: `node src/main.ts migrate` |
| Bootstrap | `src/bootstrap/app.ts` |
| Routes | `src/routes/api.ts`, `src/routes/web.ts` |
| Controllers | `src/http/controllers/` |
| Middleware | `src/http/middleware/` |
| Models | `src/models/` |
| Mail | `src/mail/` |
| Support | `src/support/` |
| Config | `src/config/` |
| Migrations | `database/migrations/*.sql`, read at startup |
| Views | `resources/views/` |
| Console | `src/console/`; `package.json` script `"artisan": "node src/main.ts"`, so `npm run artisan -- migrate` |
| Tests | `tests/feature/*.test.ts` (`node:test`) |

## Tier split

| Capability | Tier |
|---|---|
| Running TypeScript | bespoke: Node runs `.ts` files itself (type stripping, stable since Node 24.12). No build step. `typescript` as a dev dependency only for `tsc --noEmit` |
| HTTP server | bespoke (`node:http`) |
| Routing | bespoke |
| Postgres driver | component: `postgres` (porsager), which reads `sslmode` as libpq does and has a pool. Or `pg` with care (see Notes) |
| JSON | bespoke (`JSON.parse`, plus the checks in Notes) |
| Password hashing | component: `bcryptjs` (pure JavaScript, so nothing to compile on ARM64) |
| Secure random, sha256 | bespoke (`node:crypto`: `randomBytes`, `createHash('sha256')`) |
| Constant-time compare | `crypto.timingSafeEqual` on two sha256 digests (it throws on different lengths) |
| HTML templates (escaping) | bespoke: a tagged template (`html\`...\``) that escapes every value unless it is marked as already-safe HTML; or component `eta` (escapes `<%= %>` by default) |
| Mail | component (`nodemailer`) |
| Tests | bespoke (`node:test`, `fetch` against the server on port 0) |

## Runtime image and version

| Local image | Version pin | Caches inside the app folder (gitignored) |
|---|---|---|
| `node:26` (Cloud's default; 22 and 24 also run on Cloud) | `"engines": {"node": ">=24.12"}` in `package.json`; Cloud picks the version in its settings, not from the repo | `node_modules/`, `npm_config_cache=/app/.cache/npm` |

`package-lock.json` is the lock file, and on Laravel Cloud it is what marks the app as Node:
never commit a `bun.lock` or `deno.lock` beside it. `"type": "module"` in `package.json`.

## Notes

- **Type stripping, not a compiler.** Node erases types and runs the file; it doesn't type-check
  and ignores `tsconfig.json`. Only erasable syntax works: no `enum`, no namespaces with code, no
  constructor parameter properties, no decorators (`ERR_UNSUPPORTED_TYPESCRIPT_SYNTAX`). Imports
  name the `.ts` file (`import { x } from './x.ts'`); type-only imports use `import type`. Set
  `erasableSyntaxOnly`, `verbatimModuleSyntax`, `allowImportingTsExtensions` and `noEmit` in
  `tsconfig.json` and run `tsc --noEmit` in `./run test`. `--experimental-transform-types` is gone
  in Node 26.
- **`node:http` does almost nothing for you:**
  - `req.url` is the raw path: `//a`, `/a/../b`, `%FF` all arrive untouched. Validate and
    decode the path yourself (`decodeURIComponent` throws `URIError` on bad input: answer 400).
    Don't build the path with `new URL(req.url, base)`: it resolves `..`, and `//evil.com/p`
    becomes host `evil.com`.
  - No body limit: count bytes as they arrive and stop at the limit (`http.md`).
  - HEAD: Node drops the body, but the request reaches your router as `HEAD`: route it as `GET`.
  - Timeouts: `requestTimeout` is 5 minutes and `headersTimeout` 60 s by default; set them to the
    skill's values.
  - SIGTERM: nothing happens by default but the process dying mid-request. Handle it:
    `server.close()` (closes idle keep-alive connections since Node 19), then exit, with a
    `setTimeout(...).unref()` fallback within 20 s.
  - Listen with `server.listen(port, '::')` (dual-stack). Never `0.0.0.0` or `localhost`.
- **Postgres:**
  - `postgres` (porsager): `sslmode=require` encrypts without verifying, as libpq does;
    `verify-full` verifies. URL parameters it doesn't know (including `options` and
    `statement_timeout`) are sent to the server. Pool `max` 10 by default; set `connect_timeout`
    from `DB_CONNECT_TIMEOUT` (the skill's 5 s; the driver's own default is 30 s). Tagged queries (`sql\`... ${v}\``) are
    parameterised; `sql.unsafe` with a value from input is not.
  - `pg` (node-postgres) treats `sslmode=require` as `verify-full`, so it rejects the self-signed
    certificate a libpq client accepts. Add `uselibpqcompat=true` to keep libpq's meaning.
    `connect_timeout` in the URL doesn't set its client timeout (`connectionTimeoutMillis`, default
    0: wait forever).
- **`JSON.parse`:** rejects comments and `NaN`; duplicate keys, last wins; keeps a lone surrogate
  (`"\ud800"`) as is, so check strings with `str.isWellFormed()` and answer 400; integers past
  2^53 lose precision silently, so a numeric id or limit outside `Number.isSafeInteger` is a 422.
- **bcryptjs** silently truncates passwords at 72 bytes: validate the byte length
  (`Buffer.byteLength(pw)`) before hashing, as `auth-session.md` says.
- **`timingSafeEqual`** throws `RangeError` when the lengths differ. Hash both sides with sha256
  first, then compare the digests.
- **Tests:** start the app's server on port 0, read `server.address().port`, use the global
  `fetch`, close it in `after()`. `fetch` keeps no cookies: carry `set-cookie` by hand. Run the
  test files serially (`node --test --test-concurrency=1`) when they share one database.
- **Cloud:** build `npm ci --audit false`; start `node src/main.ts`; commands `node src/main.ts`.
  Cloud sets `NODE_ENV=production` and `APP_URL`.

## Bun

- Detected on Cloud by `bun.lock` (or `bun.lockb`, `bunfig.toml`); Bun 1.4. Image `oven/bun:1`.
  Bun runs TypeScript itself, including `enum`.
- `Bun.serve`: pass `hostname: '::'` explicitly; its default host wasn't checked.
- `Bun.password` defaults to argon2; with bcrypt it pre-hashes passwords over 72 bytes with
  SHA-512 instead of truncating. Keep the 72-byte validation anyway, so every language answers
  the same.
- `Bun.SQL` (built in): `sslmode=require` encrypts without verifying, as libpq does; pool 10;
  connection timeout 30 s. It can replace the Postgres component (record it as bespoke).
- Tests: `bun test`. Commands: `bun src/main.ts migrate`.

## Deno

- Detected on Cloud by `deno.json` or `deno.lock`; Deno 2.9. Image `denoland/deno` (pin the
  tag). Deno runs full TypeScript.
- `Deno.serve` listens on `0.0.0.0:8000` (IPv4 only) by default: pass `hostname: '::'` and the
  port from `PORT`. `server.shutdown()` closes gracefully.
- npm packages through `npm:` specifiers in `deno.json` imports; the lock file is `deno.lock`.
- Permissions: the start command needs `--allow-net --allow-env --allow-read`, nothing more;
  write them in `deno.json` tasks (`deno task start`).
- Tests: `deno test`.
