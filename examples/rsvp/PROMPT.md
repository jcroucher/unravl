# Brief

Built in Go (at `go/`) from scratch on 12 December 2026 with skill-for-unravl 0.5.3, by one agent
in an empty folder outside this repo, with a copy of the two skills and this brief (prefixed "Build
this with the skill-for-unravl skill, in **Go**."). It was told to follow the skill, run the
Cloud preflight, and read nothing else; its transcript shows it didn't. No human changes were
made to its code. Claude Code with Claude Opus 5.5, one run.

Two earlier versions were replaced: one built with the skill when it was called `laravel` and
upgraded through the `CHANGELOG.md`, and a clean build from 0.5.2 on 10 December that again let a
repeat RSVP overwrite the first and email the organiser without limit. 0.5.3's public-form rule
came from that. The brief says SQLite is fine; the build chose
Postgres, because the skill defaults to it and Laravel Cloud doesn't support SQLite.

"A small server-rendered website for event RSVPs. Organisers register and log in with email and password, create events (title, date, location, description) and see a list of their own events with who has RSVP'd. Each event has a public page anyone can open by link, where a guest enters their name and email and says yes or no. The organiser gets an email for every RSVP. Guests don't have accounts. Keep the pages plain and tidy; no JavaScript needed. SQLite is fine."
