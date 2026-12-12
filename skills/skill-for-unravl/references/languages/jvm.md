# Java and Kotlin (JVM)

Read with `../languages.md` (the shared `run` contract and caches) and `../porting.md`.

Written from the documentation, Maven Central and probes run in `eclipse-temurin:25`, checked on
12 December 2026. No app in this repo has been built in Java or Kotlin. **Not a Laravel Cloud
runtime:** deploy as a container anywhere ("Production shape" in SKILL.md).

## Role map (Java; Kotlin the same with `.kt`)

| Role | Where |
|---|---|
| Entry point | `src/main/java/app/Main.java`: no arguments (or `serve`) serves; anything else is a command: `java -jar app.jar migrate` |
| Bootstrap | `src/main/java/app/bootstrap/App.java` |
| Routes | `src/main/java/app/routes/Api.java`, `Web.java` |
| Controllers | `src/main/java/app/http/controllers/` |
| Middleware | `src/main/java/app/http/middleware/` |
| Models | `src/main/java/app/models/` (records) |
| Mail | `src/main/java/app/mail/` |
| Support | `src/main/java/app/support/` |
| Config | `src/main/java/app/config/Config.java` |
| Migrations | `src/main/resources/database/migrations/*.sql` (inside the jar) |
| Views | `src/main/resources/views/` |
| Console | `src/main/java/app/console/` |
| Tests | `src/test/java/app/feature/` (JUnit) |

## Tier split

| Capability | Tier |
|---|---|
| HTTP server | component: Javalin 7 (on Jetty 12). The JDK's `com.sun.net.httpserver` is, by its own docs, for testing and development, not production. Kotlin: Ktor is the alternative |
| Routing | from Javalin |
| Postgres driver | component: pgJDBC (`org.postgresql:postgresql`) + HikariCP for the pool |
| JSON | component: Jackson 3 (`tools.jackson.core:jackson-databind`); the JDK has no JSON |
| Password hashing | component: `spring-security-crypto` (`BCrypt`), used standalone; check in a test that it runs without `spring-core` on the classpath |
| Secure random, sha256 | bespoke (`SecureRandom`, `MessageDigest`) |
| Constant-time compare | `MessageDigest.isEqual` (time depends only on length, per its JDK 25 docs) |
| HTML templates (escaping) | component: JMustache (escapes `{{x}}` by default; `{{{x}}}` is raw) or JTE with `ContentType.Html` |
| Mail | component: Jakarta Mail + Angus Mail (last release September 2025; record the date) |
| Tests | JUnit 6 (dev) + `java.net.http.HttpClient` against the server on port 0 |

## Runtime image and version

| Local image | Version pin | Caches inside the app folder (gitignored) |
|---|---|---|
| `gradle:jdk25` to build, `eclipse-temurin:25` to run | Gradle toolchain `languageVersion = 25`; the Gradle wrapper committed | `GRADLE_USER_HOME=/app/.cache/gradle`, `build/` |

Lock file: Gradle dependency locking (`dependencyLocking { lockAllConfigurations() }`, then
`--write-locks`) commits `gradle.lockfile`. Maven has no lock file; with Maven, pin every version
exactly. Package as one runnable jar (Gradle's Shadow plugin or Maven's shade plugin, a dev
dependency with a row).

## Notes

- **Javalin:** `maxRequestSize` defaults to 1,000,000 bytes (413); set it to the skill's 2 MiB.
  `ignoreTrailingSlashes` is on; `treatMultipleSlashesAsSingleSlash` is off. Whether a `GET`
  route answers `HEAD`, and how Jetty treats `..` and `%FF`, weren't checked: answer them with
  tests (`porting.md`, section 7). Turn on virtual threads; stop gracefully on SIGTERM within
  20 s.
- **If the JDK's `HttpServer` is used anyway** (and recorded): its default executor is one
  thread for all requests (set `Executors.newVirtualThreadPerTaskExecutor()`); no body limit;
  no routing (contexts match by prefix, so `/foo` matches `/foobar`); `getPath()` decodes `%FF`
  to U+FFFD and `%2F` to `/`, so route on `getRawPath()`; `..` isn't removed; a `HEAD` handler
  must not write a body; `sendResponseHeaders(code, 0)` means chunked, `-1` means no body.
- **pgJDBC** accepts only `jdbc:postgresql://host:port/db?user=...&password=...`: convert
  `DATABASE_URL` (both `postgres://` and `postgresql://`, credentials percent-decoded) yourself.
  `sslmode=require` encrypts without verifying, as libpq does, but `ssl=true` alone means
  `verify-full`. `connectTimeout` defaults to 10 s, `socketTimeout` 0; pass
  `options=-c statement_timeout=...` URL-encoded. HikariCP's pool size: `DB_MAX_CONNECTIONS`.
- **Jackson 3:** rejects comments and trailing content; duplicate keys, last wins (as Laravel
  PHP); test what it does with a lone surrogate. Gson is lenient by default (comments, unquoted
  keys, every number a double): don't use it for input. Jackson 2 ignores trailing content.
- **bcrypt:** Spring's `BCrypt` throws on passwords over 72 bytes; validate the byte length
  first, so it is a 422.
- **Kotlin with Ktor:** `HEAD` needs the `AutoHeadResponse` plugin and trailing slashes the
  `IgnoreTrailingSlash` plugin. Tests with `testApplication`.

## Production

`java -jar app.jar` on `eclipse-temurin:25-jre`, listening on `::` and `PORT`;
`java -jar app.jar migrate --force` as the deploy step.
