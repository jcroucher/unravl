# Cache

**Laravel's decision:** `get / put(ttl) / remember / forget` behind a configurable store (file,
database, Redis), used for expensive lookups and rate limits.

Ask first: is there a measured slow thing? If not, "no", unless rate limiting is needed (login
throttling in `auth-session.md`, public forms): that brings in the cache table.

## Behaviour
- `remember(key, ttl, compute)` returns the cached value within the TTL, else computes and stores.
- Values serialised as JSON (never a format that can execute code when read back).
- Rate limiting: a counter per key (`login:<email>|<ip>`) per window.

## Public forms
Any route that needs no login or token and writes a record or sends mail (sign-up forms, RSVPs,
comments, contact forms):
- **Throttle it** like Laravel's `throttle` middleware: a counter per client IP and route per
  window, kept in the cache table; over the limit, answer 429 with a `Retry-After` header (an HTML
  app shows a plain "Too many requests" page). The limit is the app's choice, recorded in
  `DECISIONS.md`; this skill's default is 10 per minute. The client IP comes from the trusted proxy
  rule (SKILL.md, "Behind a proxy").
- **No overwrites by guessable keys.** If a later submission should be able to change an earlier
  one, give the visitor a secret when the record is created (a random token in a link or cookie,
  stored hashed, as in `auth-tokens.md`) and require it to change the record. Without that
  secret, a second submission with the same email is a new record or a validation error, never an
  update.
- **Mail goes to addresses the app holds** (the owner of the thing being submitted to), never to
  an address from the form, so the form can't be used to send mail to strangers.

## Bespoke
- A `cache (key TEXT PRIMARY KEY, value JSONB, expires_at TIMESTAMP(0))` table, so every
  instance sees the same values (SKILL.md, "stateless processes"). An in-process map with expiry
  only for an app recorded as single-instance.

## Escalate when
- Several app servers or high traffic: Redis with the language's established client.

## Tests
- Hit within TTL; recompute after expiry (inject the clock).
- Public forms: the request over the limit gets 429 with `Retry-After`; a second submission with
  the same email doesn't change the first without its secret.
