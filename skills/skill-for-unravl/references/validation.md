# Validation

**Laravel's decision:** rules declared per field, read as `required|email|max:255`. Validation
returns only the declared fields. Failure is 422 JSON with every error for APIs, or a redirect
back with errors and old input for HTML forms.

## Behaviour (the message format is part of the decision)
- 422 body: `{"message": "The url field is required.", "errors": {"url": ["The url field is
  required."]}}`.
- All failing fields are reported at once, and each field reports every rule it fails (Laravel's
  default, without `bail`), in rule order: `required`, then the type (`string`, `array`), then the
  format (`url`, `email`), then the size (`max`, `min`). A value that fails both a format and a
  size rule gets the format message first. A list with too many items still has each item checked,
  so it can report both `items` and `items.N`.
- `errors` lists fields in the order their rules are declared, each list's item errors
  (`items.0`, `items.1`...) after the list's own.
- The top-level `message` is the first error in `errors`, followed by " (and 1 more error)" or
  " (and N more errors)" when there are others, N counting every other message, not fields. As in
  Laravel PHP, Go and Rust: "The url field is required. (and 2 more errors)".
- A field that is missing, null, empty string or empty list is "not present": `required` fails;
  otherwise its other rules are skipped.
- Wrong shape: a list where a single value is expected (or the reverse) is an error for that
  field, and its other rules are skipped. A JSON object is never a list, even `{}` or `{"0":
  "a"}`: for a list field it gets "must be an array", for a string field "must be a string". Only
  an empty JSON list `[]` counts as "not present" (so `"name": []` on an optional field stores
  null). Numbers, booleans and objects are never converted to strings.
- `max`/`min` count characters for strings (even `"2026"`), items for lists, and compare the
  value only for fields with a `numeric` or `integer` rule.
- List items are validated each and reported as `items.0`, `items.1`...; an empty or null item
  is an error for that item, not silently dropped: "The items.1 field is required." (list items
  are `required` unless the app says otherwise). A non-string item in a list of strings gets
  "The items.1 field must be a string."
- Messages follow Laravel's wording: "The {field} field is required.", "The {field} field must be
  a valid URL.", "The {field} field must not be greater than {n} characters.", "The {field} field
  must be a valid email address.", "The selected {field} is invalid.", "The {field} field
  confirmation does not match.", "The {field} field must be a string.", "The {field} field must
  be an array.", "The {field} field must not have more than {n} items.", "The {field} field must
  be at least {n} characters."

## Bespoke (default)
Implement only the rules the app uses. In typed languages a request struct plus a `validate()`
method returning a field → messages map is idiomatic and fine; it doesn't need to parse rule
strings. What matters is the behaviour above, not the syntax.

Database rules (`unique`, `exists`) live in the controller after validation, adding an error to
the same map ("The email has already been taken.").

URLs (Laravel's `url:http,https` rule; plain `url` in Laravel also accepts a long list of other
schemes, and `_` in hosts, which this skill doesn't): `http` or `https` (any case), `://`, an
optional `user:pass@`, a host, an optional `:port` (any digits, as Laravel's rule allows), then
an optional path, query and fragment. The host is a domain name (dot-separated labels of letters,
non-ASCII letters included, digits and hyphens), an IPv4 address, or an IPv6 address in
brackets. No whitespace or control characters anywhere. So `https://example.com/a b` fails,
`https://例え.jp` and `https://example.com:99999` pass, `https://` and `http:///x` fail.

## Escalate when
- Many forms with nested data and conditional rules: the language's established validation
  library (`illuminate/validation`, `go-playground/validator`, `validator` crate, `zod`,
  `pydantic`).

## Tests
- Per validated endpoint: valid input passes; each rule that matters fails with 422 (API) or
  redirect + flashed errors (HTML); the error body has the format above.
