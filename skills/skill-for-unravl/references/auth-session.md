# Login with sessions (browser users)

**Laravel's decision:** a `users` table (`name`, unique `email`, hashed `password`), register /
login / logout, the session id regenerated on login, `auth` and `guest` middleware, and "the
current user" available to every handler and view. Logout invalidates the session.

Requires `database.md`, `migrations.md`, `validation.md`, `views.md` and **`csrf.md`**.

## Behaviour
- **Session store:** a random id (32+ bytes from a secure source) in a cookie named like
  `app_session`, `HttpOnly`, `SameSite=Lax`, `Path=/`, `Secure` outside local. Data server-side
  (a `sessions` table, or signed+encrypted cookie only with a vetted library). Expire after
  inactivity (Laravel: 120 minutes). If saving the session fails (the database is down), the
  request fails with a 500; never answer as if the login or the form post had worked.
- **Flash data:** values flashed in one request are readable in the next request only.
- **Register:** `name` required max 255; `email` required, valid, max 255, unique; `password`
  required, min 8, confirmed (`password_confirmation`). Store the hash, then log in.
- **Login:** look up by email, verify the hash. On failure one generic message, "These
  credentials do not match our records.", whether or not the email exists. On success:
  regenerate the session id, store the user id, redirect to the intended page or home.
- **Logout:** POST only. Invalidate the session and start a fresh one (new id, new CSRF token),
  as Laravel does; redirect to `/`.
- **Login throttling** (Laravel Fortify's built-in login limiter, `EnsureLoginIsNotThrottled`):
  after 5 failed attempts for one email + IP within a minute, answer "Too many login attempts.
  Please try again in {n} seconds." for the rest of the minute. (Laravel's current starter kits
  replace it with a named limiter that counts every login POST, successful ones included, and
  answers 429 "Too Many Attempts."; this skill keeps Fortify's own.) Keep the counter in the database (`cache.md`), not in memory.
- Expired sessions are swept occasionally (Laravel: a 2-in-100 chance per request).
- bcrypt only uses the first 72 **bytes**: validate `password` with a byte limit (72) as well as
  `min:8`, or some libraries error and the request becomes a 500.
- **auth middleware:** no user → redirect to `/login` (HTML) or 401 (JSON).
- **guest middleware:** a logged-in user visiting `/login` or `/register` is redirected home.

## Bespoke (default)
In languages where headers are sent on first write (Go), save the session and set its cookie
before the handler writes the body: wrap the response writer.

A sessions table plus a small session type with `get / put / forget / flash / regenerate /
invalidate`. Tests must be able to keep one session across several requests (a cookie jar in
the test client, or passing the session in).

Password hashing: the platform's bcrypt/argon2 if it has one (`password_hash` in PHP), otherwise
one vetted library (see the language's file in `languages/`). Never write a hash function.

## Escalate when
- Password reset, email verification, remember-me, 2FA, OAuth: add each bespoke only if the
  brief asks for it; if the app needs most of them, consider the framework tier. OAuth logins:
  the language's established OAuth2 client.
- More than login throttling (lockouts, captchas): add only if the brief asks.

## Tests
- Register stores a hash, not the password.
- Wrong password: generic message. Right password: logged in, session id changed.
- The sixth failed login in a minute is refused, even with the right password.
- Protected page redirects to `/login` when logged out. Logout via GET is 405; via POST clears the
  user.
