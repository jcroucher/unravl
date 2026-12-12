# Built without the skill (the control)

Four agents were given the bookmarks brief from `../PROMPT.md` with "with the laravel skill"
removed, plus the `./run` interface the test drives (`install`, `serve`, `artisan`, `test`, and
`token:create` printing `Token: <token>`). They worked in empty folders outside this repo, were
told not to read anything else or use any skill, and chose everything themselves. Same model
and harness as the skill builds (Claude Code, Claude Opus 5.5), 2026-12-09, one run per
language, no human changes to their code.

Each folder is that build as the agent left it (dependency and build folders removed), plus
`conformance-result.txt`: the output of `../conformance.sh` (the version for skills 0.5.1 and 0.5.2, rerun on 10 December 2026) against it.
The copy into this repo dropped the Ruby build's `bin/` folder along with the build folders;
its one file, `bin/artisan` (three lines), was restored word for word from the agent's
transcript.

| Build | Original 34 checks | Edge checks (0.5.0 and 0.5.1) | `[choice]` checks |
|---|---|---|---|
| php | 33 | 31 of 55 | 0 of 3 |
| go | 34 | 25 of 55 | 0 of 3 |
| rust | 33 | 24 of 55 | 1 of 3 |
| ruby | 33 | 26 of 55 | 1 of 3 |

Three edge checks are tagged `[choice]` and scored apart: they assume limits (URL length, number
and length of tags) that neither the brief nor the skill sets. Until 10 December they were counted
as skill checks, out of 58.

Scored against skill 0.5.0's test, they got 32, 33, 32 and 32 of the original 34, and 18–24 of
42 edge checks. 0.5.1 moved the skill to current Laravel's 422 message, which all four builds
had already used, and to Laravel Go and Laravel Rust's answers on several edges, which some of
them had also chosen. So the scores went up without the builds changing.

Things to know when reading these numbers:
- All four pass every check of what the brief states ([brief] 12/12). They miss only things the
  brief doesn't mention: `/up` (in the original 34), and edge cases like Laravel's timestamp
  format, `Allow` headers, malformed input and security headers.
- On the original 34 checks the four builds gave the same response as each other on 33. On the
  55 edge checks, on 29 (and on 1 of the 3 `[choice]` checks).
- The edge checks were written after a probe found the skill builds disagreeing there, and the
  skill was then changed to settle each one. The skill builds pass them by construction; these
  builds never saw them. Agreement between these builds is the fairer measure.
- All four chose Laravel-style `{"data": ...}` responses unprompted; three said the brief's
  `artisan` commands suggested Laravel. The brief gives part of the answer away.
- All four used SQLite, as the brief allows, and none has `/up` or a Laravel Cloud
  configuration, so none would pass the Cloud preflight as built. That gap comes partly from the
  brief, which was written before the Cloud work.
