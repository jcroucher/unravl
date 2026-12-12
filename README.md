# Unravl: Laravel's decisions as a skill, tried in seven languages

> **For discussion only.** This is a starting point for talking about what comes after
> frameworks, and after building them for one specific language. None of it has been fully
> checked, and it isn't meant for production. It goes with two posts:
> [Frameworks like Laravel will fade](https://jcroucher.com/blog/frameworks-like-laravel-will-fade/),
> the argument, and [I tried turning Laravel into a skill](https://jcroucher.com/blog/i-tried-turning-laravel-into-a-skill/),
> the write-up of this repo.
>
> Unravl is an independent experiment. It isn't made, endorsed or supported by Laravel.

A framework is a set of decisions plus the code that carries them out. A fresh Laravel 13
install gives you both: where things go, how routes, validation, auth and migrations behave, plus
77 packages and about 780,000 lines of PHP in `vendor`.

Laravel is taking its ideas to other languages by porting the code: Laravel Go and Laravel Rust
are new frameworks, and Laravel says its ideas "work in any language". This repo tries the other
half of that: **port only the decisions.** `skills/skill-for-unravl` is one
[Agent Skill](https://platform.claude.com/docs/en/agents-and-tools/agent-skills/overview) that
holds Laravel's decisions as instructions, with no code. An agent reads it, works out what the
app needs, and writes only those pieces, with Laravel's layout and names and the chosen
language's own tools. `skills/cloud-deploy-for-laravel-cloud` then checks the result against
Laravel Cloud's contract.

The apps contain no Laravel code. They reproduce Laravel's public behaviour (messages, formats,
status codes, Sanctum's token shape), which the skill spells out. Where the skill chooses
differently from Laravel, its references say so.

## What was built

- **`examples/bookmarks-api`**: one brief (`PROMPT.md`, a token-authenticated JSON API), built by
  separate agents in **PHP, Go, Rust and Ruby**, then **TypeScript, Python and Dart**, each with
  only the skills and the brief.
- **`examples/rsvp`**: a second brief (server-rendered pages, login, sessions, CSRF, forms, an
  email per RSVP), built in **Go**.
- **`examples/bookmarks-api/no-skill`**: the control. The same brief, in the same four languages,
  built by agents that never saw the skill.

The PHP, Go, Rust and Ruby bookmarks apps were built from scratch on 10 December 2026 with skill
0.5.2, the RSVP app on 12 December with 0.5.3, and the TypeScript, Python and Dart bookmarks apps
on 12 December with 0.6.0 (see "Any language"), each by a fresh agent in an empty folder outside this repo,
with no human changes to their code. 0.5.3 only adds rules for routes that need no login or
token; the bookmarks apps have none (every write needs a token), so it changes nothing for them. Earlier versions,
built with older skills and then upgraded, were replaced (see "Upgrading bespoke apps").

Two checks are language-blind:
- **`examples/bookmarks-api/conformance.sh`**: a black-box HTTP test, driving the app only through
  `./run` and HTTP. Its first 34 checks are the original test; 58 more ("edges") were added in
  skill 0.5.0 and 0.5.1. Each check is tagged `[brief]` (the brief says it) or `[skill]` (only
  the skill decides it), except three edge checks tagged `[choice]`: they assume limits (URL
  length, number and length of tags) that neither the brief nor the skill sets, so they are
  scored apart. The builders never saw this test.
- **`skills/cloud-deploy-for-laravel-cloud/scripts/preflight.sh`**: runs the app the way Laravel
  Cloud would, from Cloud's docs (see below).

`scripts/cloud-check.sh` starts each app as a Cloud-shaped production instance with the
preflight, then runs the conformance test against that instance:

| App | Its own tests | Cloud preflight | Conformance: original 34 | Edges (55) | `[choice]` (3) |
|---|---|---|---|---|---|
| `bookmarks-api/php` | 56 (PHPUnit) | 12 / 12 | 34 | 55 | 2: no limit on the number of tags |
| `bookmarks-api/go` | 39 (`go test`) | 12 / 12 | 34 | 55 | 3 |
| `bookmarks-api/rust` | 44 (`cargo test`) | 11 / 11 | 34 | 55 | 3 |
| `bookmarks-api/ruby` | 56 (minitest) | 13 / 13 | 34 | 55 | 3 |
| `bookmarks-api/typescript` (0.6.0) | 67 (`node:test`) | 12 / 12 | 34 | 55 | 3 |
| `bookmarks-api/python` (0.6.0) | 72 (`unittest`) | 12 / 12 | 34 | 55 | 3 |
| `bookmarks-api/dart` (0.6.0, no language file) | 79 (`package:test`) | not a Cloud runtime | 34 | 52 | 3 |
| `rsvp/go` (0.5.3) | 43 (`go test`) | 12 / 12 | no API; its own tests cover the pages | | |

Those are each build's first conformance run. The builders ran the preflight themselves; it
needed no code changes, only each app's `laravel-cloud.json` (RSVP removed one required variable
that the preflight's placeholder value couldn't satisfy). Nothing set the `[choice]` limits, yet
the builds mostly chose the same ones: a URL of at most 2,048 characters and tags of at most 50
in all four, at most 20 tags in three.

The preflight has 10 checks for every app plus 1–3 per language (Go: `go` directive, main
package; Rust: toolchain pin; PHP: PHP constraint, front controller; Ruby: version, ARM64
lockfile platform, `config.ru`).

## With and without the skill

The four control builds were scored with the same test (`no-skill/README.md`):

| | With the skill | Without the skill |
|---|---|---|
| Original 34 checks | 34 in every language | 33–34 (PHP 33, Go 34, Rust 33, Ruby 33) |
| The 12 checks of what the brief states | 12 | 12 |
| Original checks where all four builds gave the same response | 34 | 33 |
| 55 edge checks passed | 55 in every language | 24–31 (PHP 31, Go 25, Rust 24, Ruby 26) |
| Edge checks where all four builds gave the same response | 55 | 29 |
| 3 `[choice]` checks passed | 2–3 | 0–1 |
| Would pass the Cloud preflight | yes | no: SQLite, no `/up`, no Cloud settings |

What this shows, and doesn't:
- **The original test didn't measure the skill.** Without the skill, all four builds still did
  everything the brief asked and agreed with each other on 33 of its 34 checks. They even chose
  Laravel-style `{"data": ...}` responses unprompted: the brief's `artisan` commands gave it away.
- **The skill matters where the brief is silent.** Status codes for odd input, error order,
  which `Allow` header, what a malformed query does, whether a request can hang on the database,
  whether the app can run on Laravel Cloud. Left to themselves, four builds gave four answers;
  with the skill, they give one.
- **But the edge checks were written after seeing the skill builds disagree**, and the skill was
  then changed to settle each case. The skill builds pass them partly by construction, even
  though the rebuilt ones never saw the test. Agreement between the control builds (29 of 55) is
  the fairer number, and it is still one run each.
- **Following Laravel more closely brought the control builds closer.** Under 0.5.0 they scored
  32–33 of 34 and 18–24 of 42 edge checks. 0.5.1 replaced some of the skill's own answers with Laravel's (current
  422 wording, the Go and Rust ports' answers), and the unchanged control builds now score higher:
  agents left alone already lean towards Laravel's answers.
- The skill's rules stay general: every rule added in 0.5.0 to 0.5.3 is about HTTP apps in
  general (HEAD, OPTIONS, id parsing, malformed input, timeouts, public forms), not about
  bookmarks or RSVPs. The
  bookmarks-specific parts live only in `conformance.sh`.

## Where the skill follows Laravel, and where it doesn't

The claim is that the skill carries Laravel's decisions. To keep it honest, 0.5.1 compares every
rule with Laravel 13.45, **Laravel Go** and **Laravel Rust** (Laravel's own frameworks for those
languages, at their 8 December 2026 commits), and applies one rule: **follow Laravel PHP, except
where Laravel Go and Laravel Rust both do something else; then follow them.** Laravel re-decides
some things per language (both ports' upgrade notes say why they moved CSRF failures from 419 to
403), and for apps that aren't PHP, its own ports are the closer guide.

Each Laravel claim was checked on 9 December 2026 by running the framework in Docker and sending
it real requests, or by quoting its code or docs where running wasn't possible.
`skills/skill-for-unravl/references/laravel-differences.md` has the full comparison. In short:
- **Following the ports over Laravel PHP:** body size checked after routing, with a 2 MiB cap;
  invalid JSON is a 400, not a 422; a CSRF failure is a 403 with an `X-CSRF-Error` header, not a
  419; `/` and non-ASCII unescaped in JSON; `Basic x, Bearer y` is a 401; `nosniff` and
  `X-Frame-Options` headers; `Allow` in alphabetical order.
- **Keeping Laravel PHP's where the ports have nothing:** `{"data": ...}` around records,
  six-digit timestamps, Sanctum's `<id>|<secret>` tokens. Neither port ships a token system;
  their docs tell you to write your own guard that stores a SHA-256 hash, which is what these
  apps do.
- **The skill's own choices,** where the Laravels disagree or none has an answer: body size
  before auth (as Rust, not Go); malformed input (`%ZZ`, invalid UTF-8, NUL) is a 400; `{id}` is
  digits only; 5-second connect and 10-second statement timeouts; a lock around migrations (as
  Go, not PHP or Rust); `migrate` refuses at a terminal too; `.eml` files for local mail;
  lowercased emails; Fortify's own login limiter rather than the starter kits'.

0.5.0 had picked some answers just to make the builds agree, including the 422 message "The given
data was invalid.", which Laravel replaced in version 9 and which every control build had avoided.
0.5.1 corrected those, and a second check corrected several of this section's own first claims
about what each Laravel does.

## Upgrading bespoke apps: the CHANGELOG

Who patches bespoke code? A fix to a framework reaches every app through `composer update`. Here,
the skill has a version, each app records the version it was built with in `DECISIONS.md`, and
`skills/skill-for-unravl/CHANGELOG.md` gives every release an **Upgrade** section written for an
agent. The first versions of the apps were upgraded this way, from 0.2 to 0.5.1:
- 0.2 → 0.3/0.4: SQLite to Postgres with TLS, `/up`, the listening rules, graceful shutdown, one
  binary.
- 0.4 → 0.5: the edge-case rules, database timeouts, credentials removed from logs.
- 0.5 → 0.5.1: where Laravel Go and Laravel Rust agree with each other against Laravel PHP, follow
  them (see "Where the skill follows Laravel, and where it doesn't").

Upgraded apps only show that the changelog can carry a change. They can't show that the current
skill, on its own, builds a correct app. So before publishing, the upgraded apps were replaced
by clean builds from 0.5.2 and, for RSVP, 0.5.3 (see "What was built"). The upgraded versions aren't in this repo.

Upgrades found bugs, which went back into the skill so every app got the fix:
- the skill said `LARAVEL_CLOUD=true`, but Laravel PHP checks for exactly `1`, so the apps could
  have listened on the wrong address on Cloud (0.5.2 now accepts what Laravel Go and Rust accept:
  `1`, `true`, `on` or `yes`, in any case);
- PHP's Postgres driver silently replaces a `connect_timeout` with its own 30-second default.
  The PHP agent found it; the skill gained a general rule; the Go agent then found and fixed the
  same mistake in its own app;
- a pooled advisory lock silently does nothing; `RESET` after a `SET` loses the timeout.

This is a partial answer, not the whole one:
- It carries fixes to **the skill's decisions**. Each app then gets its own agent-written patch,
  which has to be checked app by app; nothing guarantees the four patches are equivalent.
- Bugs in an app's own code have no upstream. The first RSVP app let anyone with a link
  overwrite another guest's answer, and emailed the organiser on every submission with no limit;
  a review found it and that app was patched. The fix never went into the skill, so the clean
  rebuild from 0.5.2 did the same again. 0.5.3 added a general rule for every route that needs
  no login or token and writes or sends something: throttle it per client IP, never change a
  record on the strength of a typed value such as an email, and send mail only to addresses the
  app already holds. The RSVP app was then rebuilt from scratch with 0.5.3: a repeat answer
  for the same email is now a validation error, and the 11th RSVP in a minute from one IP gets a
  429. A bug in one app only reaches the others once someone turns it into a rule.
- Nothing here does what `composer audit` or Dependabot does for dependencies.

## Any language

Laravel has already moved its ideas into two other languages itself: Laravel Go and Laravel
Rust keep Laravel's names, messages and status codes, and re-decide what came from PHP's runtime
(a body limit instead of `php.ini`, a connection pool instead of one connection per worker,
single-binary packaging). Skill 0.6.0 writes that pattern down as rules in
`references/porting.md`:
- what never changes between languages;
- what gets re-decided, and how the ports decided it;
- the order for deciding anything else: the brief, then Laravel PHP, then the ports where PHP's
  answer comes from its runtime, then the language's idiom (only for how, never for what), then
  the agent's own labelled choice;
- packaging, tiers, a "Language map" a build writes for a language the skill doesn't list;
- questions every build must answer with a test (does the router redirect `//`? does the JSON
  parser accept a lone surrogate? does the driver read `sslmode` as libpq does?), each taken from
  a real mistake in these builds.

It also has a file per language in `references/languages/`: the four built before, plus
TypeScript (Node, Bun, Deno) and Python, which Laravel Cloud runs, and Java/Kotlin, C# and Elixir,
which it doesn't. The new files come from each language's documentation and registries, and from
probes run in the official images, on 12 December 2026. The Cloud skill and preflight now cover
Node, Bun, Deno and Python as well.

To test it, three more agents built the bookmarks API in empty folders, as before: one in
TypeScript and one in Python from their new files, and one in **Dart**, which the skill never
mentions, from `porting.md` alone. Their transcripts show none read anything outside its own
folder. Results, first run, no changes:
- **TypeScript and Python** passed every check: 34, 55 and 3 of 3, plus the Cloud preflight.
- **Dart** passed 34 of 34, 52 of 55 and 3 of 3. It wrote the Language map and answered
  `porting.md`'s questions with tests. Two misses are a limit it found and recorded: Dart's
  built-in HTTP server parses every request target before the app sees it, turning `%ZZ` into
  `%25ZZ` and `/a/../b` into `/b`, so a malformed escape can't be told apart from a real `%25`.
  The third is a bug in its own code: its 413 has the right status but an empty body.

Of the seven bookmarks builds, in seven languages, six pass every check except PHP's one
`[choice]` limit, and Dart misses three. That is still one run each, by one model, against a test written
by the skill's author, and the edge checks were written after earlier builds disagreed.

What the three builders reported, beyond the gaps below:
- **Two mistakes in the new language files**, both corrected after the builds: the TypeScript
  file gave the driver's 30-second connect timeout as if it were the skill's (the build used the
  skill's 5), and the Cloud skill's contract table still read `LARAVEL_CLOUD` as `1`/`true` only.
- **Driver details the files don't mention.** psycopg-pool opens connections as soon as the pool
  opens unless `min_size=0`; options passed in code override the URL's in psycopg and postgres.js,
  so "the URL wins" needs merging by hand; the Dart driver resets pooled connections with
  `DISCARD ALL`, which loses the statement timeout.
- **Server details.** gunicorn 27 opens a control socket under `$HOME`; Dart's `dart:io` adds its
  own headers, has no header size limit and no reason phrase for 422.
- **Unsettled in the skill:** the console's usage line for interpreted languages, where a
  malformed path's 400 goes in the order, and whether tests may use a real port (`testing.md` says
  no; the TypeScript file says port 0).

## What the clean rebuild found

Each rebuild agent was asked to report where the skill was unclear, contradictory or missing
something. Apart from the public-form rule (0.5.3, above), the skill hasn't been changed in
response, so the apps here match it. What came up in more than one report:
- **A brief that allows SQLite.** All five chose Postgres, because the skill defaults to it, but
  nothing says which wins when a brief allows SQLite.
- **Limits the skill doesn't set.** "Short strings" for tags, and URL and title lengths, were left
  to each agent (see the `[choice]` checks).
- **A malformed path.** Whether `/api/bookmarks/%FF` is a 404 (no route matches) or a 400
  (malformed input), and so before or after auth, isn't settled by the order in `http.md`. Without a
  token, `DELETE /api/bookmarks/%FF` is a 401 from the Go build and a 400 from the other three.
- **A number in a string field.** Whether a field's other rules still run after "must be a
  string" isn't stated; three builds skip them, where Laravel PHP would report both.
- **Database settings.** One file says fail at startup on a bad database setting, another says
  answer a plain 500. The skill lets a `statement_timeout` in the URL win, but the PHP, Ruby and
  Rust drivers reject it as a URL parameter. And a statement timeout doesn't fire when the server
  is unreachable, so four builds added a request deadline of their own.
- **`.env.example` and `PORT`.** Listing every key would put `SERVER_PORT` in `.env`, which would
  override `PORT`; three builds commented it out.
- **Language traps the skill doesn't mention.** Go's `ServeMux` redirects `//` paths, which the
  skill forbids; PHP's built-in server answers an oversized body with a warning page unless
  `display_errors` is off; Ruby's JSON parser accepts comments.
- **An easily misread instruction for Go.** `languages.md` says to look up the handler with
  `mux.Handler(r)` to spot the mux's own 404 and 405. It doesn't say not to call the handler that
  returns; called that way, the handler sees no path values, so every `/{id}` route answers 404.
  The 0.5.3 RSVP agent did that, its own tests caught it, and it fixed its app. The bookmarks
  Go build used the lookup only as a check.
- **Shared state between rebuilds.** The `run` skeleton names the Postgres volume after the app,
  so the 0.5.3 RSVP build found the 0.5.2 build's database already migrated, and reset it.
- **The test only covers what it covers.** For example, it never sends a malformed path, so the
  builds' different answers there don't show in the scores.


**What Cloud needs**, from Cloud's docs and Laravel's own Cloud starters
(`laravel/cloud-starter-laravel`, `-laravel-go`, `-laravel-rust`):
- Cloud sets `PORT`; the app listens on `::`, because Cloud's network and probes use IPv6.
- Startup and readiness checks can point at `GET /up`.
- Every app except Laravel PHP gets Postgres as `DATABASE_URL`; Serverless Postgres requires TLS.
  SQLite isn't supported.
- Disks are ephemeral; `migrate --force` is the deploy step; stdout and stderr are the logs.

`skill-for-unravl` states this as behaviour ("Production shape"). The deploy skill records an
app's Cloud settings in `laravel-cloud.json` and checks them with `preflight.sh`: a clean build
with no `.env`; a TLS-only Postgres 19 whose password has a space in it; `migrate` refusing
without `--force`; the deploy command run twice; two read-only instances on different `PORT`s
probed over IPv6; `/up` while the database is paused; SIGTERM timing; no password in any log.

**What isn't proven.** Nothing here has been deployed to Cloud. The preflight imitates Cloud
from its docs, written by the same author as the skill; the first real deploy is the real test.
Plain (non-Laravel) PHP on Cloud is the least documented path.

## What each build chose, and what it weighs

Each app records its choices in `DECISIONS.md`, one row per capability: yes or no, the tier
(bespoke: written by hand; component: one library; framework) and why.

| Capability | PHP | Go | Rust | Ruby |
|---|---|---|---|---|
| HTTP server | built-in server locally; Cloud's web server in production | bespoke (`net/http`) | components (`axum` on `tokio`) | components (Rack, Puma) |
| Postgres | PHP extension (`pdo_pgsql`, C, not counted) | component (`pgx`, as Laravel Go) | components (`tokio-postgres`, `deadpool-postgres`, `rustls`) | component (`pg`, bundling libpq) |
| JSON | built in | built in | component (`serde_json`) | built in |
| Tokens (random, sha256, constant-time) | built in | built in | components (`getrandom`, `sha2`, `subtle`) | built in (OpenSSL) |
| Migrations, validation, console, config, `/up` | bespoke | bespoke | bespoke | bespoke |

From `scripts/compare.sh` (runtime dependencies only), 10 December 2026 (the rsvp, TypeScript,
Python and Dart rows on 12 December):

| App | Language | Runtime dependencies | App's own lines | Dependency source lines |
|---|---|---:|---:|---:|
| fresh `laravel/laravel` 13.11 (framework 13.45) | PHP | 77 | 1,882 | 780,675 |
| `cloud-starter-laravel-go` (official, empty app) | Go | 37 | 396 | 484,624 |
| `cloud-starter-laravel-rust` (official, empty app) | Rust | 330 | 323 | 2,394,063 |
| bookmarks-api | PHP | 0 | 1,457 | 0 |
| bookmarks-api | Go | 6 | 1,797 | 77,424 |
| bookmarks-api | Ruby | 4 | 1,039 | 27,541 |
| bookmarks-api | Rust | 98 | 1,691 | 548,055 |
| bookmarks-api | TypeScript | 1 | 1,144 | 6,844 |
| bookmarks-api | Python | 5 | 1,184 | 59,413 |
| bookmarks-api | Dart | 11 | 1,304 | 34,901 |
| rsvp | Go | 7 | 3,065 | 79,328 |
| bookmarks-api, no skill (SQLite) | PHP | 0 | 762 | 0 |
| bookmarks-api, no skill (SQLite) | Go | 8 | 804 | 443,779 |
| bookmarks-api, no skill (SQLite) | Ruby | 4 | 479 | 60,761 |
| bookmarks-api, no skill (SQLite) | Rust | 91 | 673 | 507,959 |

How to read it:
- **Lines are counted differently per language**, because the languages differ. Go and Rust count
  only the files compiled for this platform; PHP and Ruby, with no compile step, count every
  installed file. Native code (C in gems, PHP extensions, `ring`'s C and assembly, libpq) and
  standard libraries are never counted. Compare rows within a language more than across them.
- **The Laravel row is the post's measurement**, laravel/laravel 13.11 with framework 13.45 and
  Composer's generated autoloader left out. It moves a little from day to day, because only the
  framework is pinned and Composer resolves the other packages afresh (780,576 on 9 December;
  the post's own script counted 780,575); `laravel/framework` alone is 281,701 lines, and `app/` plus `routes/` is 79. The
  "own lines" column counts more than that (config, migrations, views): 1,882.
- **The starters are empty apps; the bookmarks and rsvp rows are finished apps**, which carry
  their own framework core (router, validator, migrator, token guard). That is the trade:
  shared dependency lines become 1,000–3,100 lines per app that its owner maintains.
- **The skill builds are about twice the size of the control builds**, because they do more: the
  edge-case rules, Postgres with TLS and timeouts, `/up`, the production shape.
- **Rust needs more dependencies than Laravel** (98 crates against 77 packages) for the same
  app, because its standard library has no HTTP server or database driver. The no-skill Go build
  is large because it chose a pure-Go SQLite (`modernc.org/sqlite`, a translation of SQLite's C). Dependency weight follows gaps in each language's standard
  library, not Laravel's decisions.

## Limits

- **Not deployed.** Laravel Cloud readiness is checked against a local imitation of Cloud.
- **One small brief**, plus one HTML app in one language. Each language was built once, by one
  model (Claude Opus 5.5 in Claude Code), on 10 December 2026 (RSVP, TypeScript, Python and Dart on
  12 December, the controls on 9 December). The transcripts are kept locally, not published, and there is no git history of the builds. Agent
  output varies between runs; how much wasn't measured.
- **"Only the skill" was an instruction, not a sandbox.** The builders were told to read nothing
  outside their own folder. Their transcripts show none read this repo, another build's code or
  the test, but they shared a scratch folder for temporary files, and one read two token files
  another build had left there. The 0.5.3 RSVP build kept its temporary files in its own
  folder and read nothing outside it. The PHP, Go, Rust and Ruby files were written while building
  the earlier versions of these same apps; the TypeScript and Python files were written before
  their builds, from documentation and probes, and the Java, C# and Elixir files have never been
  used for a build.
- **Agents wrote both the code and its own tests.** The conformance test and the preflight were
  written by the skill's author. RSVP, the app with the riskiest code, has no outside test.
- **Every app writes its own security code.** Each has its own token check; RSVP has its own
  sessions, CSRF and login throttling; the Rust app has its own accept-any-certificate TLS
  verifier for `sslmode=require` (as libpq does). That is exactly the risk Laravel raises about
  "vibe coding" authentication. None of it has had a security review.
- **The skill was tightened three times after seeing results** (0.2.1, 0.5.0 and 0.5.1), and
  0.5.2 came from a sweep for inconsistent wording just before the rebuild; 0.5.3 from the
  RSVP bug the rebuild repeated. See "With and
  without the skill" for what that does to the numbers.
- **The skill still leaves gaps.** The rebuild agents reported where it was unclear; see "What
  the clean rebuild found".
- **Some rules are the skill's own, not Laravel's.** They are listed, with reasons, in "Where the
  skill follows Laravel, and where it doesn't".

## How the skills are laid out

```
skills/skill-for-unravl/
  SKILL.md             tiers, intake, the Laravel shape as roles, behaviour, production shape, run contract, non-negotiables
  CHANGELOG.md         versions, with "Upgrade" steps for existing apps
  references/
    porting.md         how to work out the Laravel way in any language
    languages.md       what every language shares: roles, caches, the run skeleton
    languages/         one file per language: role map, tiers, image, traps
    http.md            includes "Exact behaviour at the edges"
    laravel-differences.md  the checked places the skill differs from Laravel PHP, Go or Rust, and why
    routing.md ...     one file per capability: Laravel's decision, the behaviour, when to escalate, tests
skills/cloud-deploy-for-laravel-cloud/
  SKILL.md             Cloud's contract with sources, laravel-cloud.json, steps, what can't be proven
  CHANGELOG.md
  scripts/preflight.sh run the app the way Cloud would
scripts/
  cloud-check.sh       preflight + conformance on the Cloud-shaped instance, for every example
  compare.sh           dependency and line counts, including Laravel and its official starters
```

## Try it

Needs Docker, `jq` and `curl`. `scripts/compare.sh` also needs `python3`, `git` and network
access, and takes several minutes. Nothing is installed locally; every toolchain runs in Docker.

```sh
cd examples/bookmarks-api/go       # or php, rust, ruby, typescript, python, dart
./run install
./run test
./run artisan migrate
./run artisan user:create ann@example.com Ann
./run artisan token:create ann@example.com      # prints Token: <id>|<secret> once
./run serve                                      # http://localhost:8000

# from the repo root
examples/bookmarks-api/conformance.sh examples/bookmarks-api/go
skills/cloud-deploy-for-laravel-cloud/scripts/preflight.sh examples/bookmarks-api/rust
scripts/cloud-check.sh
scripts/compare.sh
```

Each app's Docker containers and volume are named after its folder (`bookmarks-api-go-db`).

To use the skills in Claude Code, add this repo as a plugin marketplace
(`/plugin marketplace add jcroucher/unravl`, then `/plugin install unravl@unravl`), or copy
`skills/skill-for-unravl` and `skills/cloud-deploy-for-laravel-cloud` into `.claude/skills/`.
The skill only triggers when asked for by name; it never answers a request for a real Laravel app.

## Licence

MIT, see `LICENSE`. Laravel and Laravel Cloud are trademarks of Laravel Holdings Inc. Unravl is
an independent experiment, not affiliated with or endorsed by Laravel Holdings Inc.
