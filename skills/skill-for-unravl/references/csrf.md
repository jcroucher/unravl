# CSRF protection

**Laravel's decision:** a session-backed app checks a per-session token on POST, PUT, PATCH and
DELETE. Forms carry it as `_token`, JavaScript sends `X-CSRF-TOKEN`, and a mismatch is refused.
Laravel PHP answers 419 "Page Expired"; Laravel Go and Laravel Rust both changed that to a 403
with an `X-CSRF-Error: token-mismatch` header, and this skill follows them.

Needed whenever the app uses session cookies and accepts state-changing requests. Not needed
for token-only APIs.

## Behaviour
- Token: 32 random bytes, hex, stored in the session, created on first use.
- Checked on POST/PUT/PATCH/DELETE in constant time. Missing or wrong → 403 with
  `X-CSRF-Error: token-mismatch`: `{"message": "CSRF token mismatch."}` for JSON clients, an HTML
  page saying the page expired and to reload it otherwise.
- Regenerated on login (a new session has a new token).
- Every form includes `<input type="hidden" name="_token" value="...">`, logout too.
- GET requests never change state. Cookies are `SameSite=Lax`.

## Bespoke (default)
A middleware after the session middleware, run once a route has matched: after the body-size
check and before auth (`http.md`, "Order"), as in Laravel's `web` middleware group. So a
tokenless POST to an unknown path is a 404 and a wrong verb a 405, not a 403. Share the token
with every view.

## Escalate when
- Never for this capability alone; it is small and well understood.

## Tests
- POST without `_token` → 403 with `X-CSRF-Error`; wrong token → 403; the session's token →
  passes.
- Form pages include the hidden field.
- Test clients must read the token from the *current* session (login and logout replace it);
  reusing the last token seen gives 403s.
