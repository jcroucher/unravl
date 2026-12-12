# Brief

The apps in `php/`, `go/`, `rust/` and `ruby/` were built from scratch on 10 December 2026 with
skill-for-unravl 0.5.2, one agent per language, each in an empty folder outside this repo. Each had
a copy of the two skills and this brief, with "the laravel skill" changed to "the
skill-for-unravl skill" and the language filled in. They were told to follow the skill and to run
the Cloud preflight, and not to read anything else. They never saw `conformance.sh`. A check of
their transcripts afterwards found none read this repo, another build's code or the test. They
did share a scratch folder for temporary files; the Go agent read two token files another build
left there, by mistake. No human changes were made to their code. Transcripts are kept locally,
not published.

The apps in `typescript/`, `python/` and `dart/` were built the same way on 12 December 2026 with
skill-for-unravl 0.6.0, the language given as "TypeScript (Node)", "Python" and "Dart". The skill
has a language file for TypeScript and Python but none for Dart, so the Dart build worked from
`references/porting.md` alone, and was told its target was any container host, not Laravel Cloud.
These three kept their temporary files inside their own folders; their transcripts show no reads
outside them.

Earlier versions of these apps (built with skill 0.2–0.4, then upgraded by following the
`CHANGELOG.md`) were replaced by these rebuilds.

For the control (`no-skill/`), four more agents got the same brief without "with the laravel
skill", in empty folders outside the repo, plus the `./run` interface the test needs. See
`no-skill/README.md`.

All agents: Claude Code with Claude Opus 5.5, one run per language.

> Build this with the laravel skill, in **{LANGUAGE}**.
>
> A JSON API for saving bookmarks. Users don't sign up through the API; an admin creates a user
> and an API token from the command line (`./run artisan user:create <email> <name>` and
> `./run artisan token:create <email>`). With a token, a client can list its own bookmarks
> (newest first, optional `?tag=` filter), add one (url required, title optional, tags as a list
> of short strings), and delete one. Users must never see or delete each other's bookmarks.
> SQLite is fine.
>
> Endpoints: `GET /api/bookmarks`, `POST /api/bookmarks`, `DELETE /api/bookmarks/{id}`.
> A bookmark is `id`, `url`, `title` (null when not given), `tags` (a list, empty when not
> given) and `created_at`.

`conformance.sh` checks any build over real HTTP, without knowing the language. Its first 34
checks are the original test; the "edges" section was added in skill 0.5.0 and extended in 0.5.1,
after a review found the builds disagreeing there. Each check is tagged `[brief]` or `[skill]`;
three are tagged `[choice]` because they assume limits (URL length, number and length of tags)
that neither the brief nor the skill sets, and are scored separately.

The skill was called `laravel` when the brief was written (later `skill-for-laraskill`); it is now
`skill-for-unravl`. The brief says SQLite is fine; every build chose Postgres, because the skill
defaults to it and Laravel Cloud doesn't support SQLite.
