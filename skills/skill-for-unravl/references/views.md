# Views

**Laravel's decision:** templates in `resources/views`, addressed with dots (`posts.show`), a
layout that pages extend, partials, escaping on by default, and `errors` / `old` input available
after a failed form.

## Behaviour
- Every value printed into HTML is escaped unless the app itself built it as HTML (the inner
  page inside a layout).
- Shared on every page: the current user (or none), the CSRF token, flashed `errors`, `old` and
  a `status` message. Keep these under reserved names (a `shared` object or `__` prefix) so
  page data can't overwrite them.
- A failed form re-renders with its errors under each field and the user's input refilled,
  except passwords.

## Bespoke (default)
Use the language's escaping template engine if the standard library has one (Go's
`html/template`). PHP's plain templates with an `e()` helper are bespoke too. Embed templates
in the binary where the language allows it.

Keep CSS small, in the layout or one file. No JavaScript build step unless the brief needs
client-side behaviour.

## Escalate when
- No escaping template engine in the standard library (Rust): one template library that escapes
  by default (`askama`, `minijinja`). Never build HTML by string concatenation of user data.
- Many designers, components, deep inheritance: the language's established engine (Blade,
  Twig, Jinja...).

## Tests
- Pages contain the expected text; user-supplied `<script>` appears escaped.
