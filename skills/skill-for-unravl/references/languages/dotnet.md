# C# (.NET)

Read with `../languages.md` (the shared `run` contract and caches) and `../porting.md`.

Written from the documentation, NuGet and probes run in `mcr.microsoft.com/dotnet/sdk:10.0`,
checked on 12 December 2026. No app in this repo has been built in C#. **Not a Laravel Cloud
runtime:** deploy as a container anywhere ("Production shape" in SKILL.md).

## Role map

| Role | Where |
|---|---|
| Entry point | `Program.cs`: no arguments (or `serve`) serves; anything else is a command: `dotnet app.dll migrate` |
| Bootstrap | `Bootstrap/App.cs` |
| Routes | `Routes/Api.cs`, `Routes/Web.cs` |
| Controllers | `Http/Controllers/` |
| Middleware | `Http/Middleware/` |
| Models | `Models/` (records) |
| Mail | `Mail/` |
| Support | `Support/` |
| Config | `Config/AppConfig.cs` |
| Migrations | `Database/Migrations/*.sql` (embedded resources) |
| Views | `Resources/Views/` |
| Console | `Console/` |
| Tests | `tests/Feature/` (a separate test project) |

## Tier split

| Capability | Tier |
|---|---|
| HTTP server | bespoke: ASP.NET Core minimal APIs on Kestrel. They ship in the `Microsoft.AspNetCore.App` shared framework with the SDK, with no package to add; this skill counts that as the platform (its own judgement) |
| Routing | minimal APIs (`MapGet`, `MapMethods`) |
| Postgres driver | component: Npgsql (pool built in) |
| JSON | bespoke (`System.Text.Json`) |
| Password hashing | component: `BCrypt.Net-Next` 4.x. (ASP.NET Identity's `PasswordHasher` is PBKDF2, not bcrypt or argon2) |
| Secure random, sha256 | bespoke (`RandomNumberGenerator`, `SHA256.HashData`) |
| Constant-time compare | `CryptographicOperations.FixedTimeEquals` |
| HTML templates (escaping) | bespoke: build HTML with every value through `HtmlEncoder.Default` (it also encodes `'` and non-ASCII as entities); or Razor components via `Results.RazorComponent<T>()` |
| Mail | component: MailKit (Microsoft's docs recommend it over `SmtpClient` for new code) |
| Tests | xUnit v3 (`xunit.v3`; the old `xunit` package is deprecated) + `Microsoft.AspNetCore.Mvc.Testing` (`WebApplicationFactory`), dev only |

## Runtime image and version

| Local image | Version pin | Caches inside the app folder (gitignored) |
|---|---|---|
| `mcr.microsoft.com/dotnet/sdk:10.0` to build, `mcr.microsoft.com/dotnet/aspnet:10.0` to run | `global.json` with the SDK version and `rollForward: disable`; `<TargetFramework>net10.0</TargetFramework>` | `NUGET_PACKAGES=/app/.cache/nuget`, `bin/`, `obj/` |

Lock file: `<RestorePackagesWithLockFile>true</RestorePackagesWithLockFile>` writes
`packages.lock.json`; restore with `--locked-mode`. Pin ASP.NET packages to `10.0.x` (11.0 is
out, not LTS). Publish with `dotnet publish -c Release`.

## Notes

- **Kestrel and routing traps:**
  - It sends `Server: Kestrel`: set `AddServerHeader = false`.
  - `MaxRequestBodySize` is 30,000,000 bytes: set the skill's 2 MiB.
  - `MapGet` doesn't match `HEAD` (it falls through to a 404): map
    `MapMethods(path, ["GET", "HEAD"])`.
  - Dot segments are removed before routing (`/a/../hello` reaches `/hello`), a trailing slash
    matches, `//hello` doesn't. Apply `http.md`'s rules to the raw target
    (`IHttpRequestFeature.RawTarget`) in middleware, before routing.
  - `%FF` stays as the literal text `%FF` in the path; `%00` is a 400.
  - Shutdown on SIGTERM is built in; `HostOptions.ShutdownTimeout` is 30 s: set 20.
  - Listen with `ListenAnyIP(port)` (IPv6 `[::]`); whether IPv4 also arrives there wasn't
    checked: test it.
- **Npgsql** takes a connection string (`Host=...;Username=...;Password=...;Database=...`), not a
  URL: convert `DATABASE_URL` (both schemes, credentials percent-decoded). `SSL Mode=Require`
  encrypts without verifying, as libpq does. Its defaults differ from the skill's: pool maximum
  100 (set `Maximum Pool Size` from `DB_MAX_CONNECTIONS`, 10), `Timeout` 15 s (set the connect
  timeout), `Command Timeout` 30 s; statement timeout with `Options=-c statement_timeout=...`.
- **System.Text.Json:** rejects comments, trailing commas, invalid UTF-8 and lone surrogates;
  duplicate keys, last wins; maximum depth 64; property names case-sensitive by default (keep
  that).
- **BCrypt.Net-Next 4.x** silently truncates at 72 bytes: validate the byte length first.
- **Tests:** `WebApplicationFactory<Program>` runs the app in-process. Point it at the test
  database through configuration.

## Production

`dotnet app.dll` on the `aspnet:10.0` image, listening on `::` and `PORT`;
`dotnet app.dll migrate --force` as the deploy step.
