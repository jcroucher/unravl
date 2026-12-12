# Routing

**Laravel's decision:** routes are one readable list mapping verb + path to a controller action.
Path segments like `{id}` are parameters passed to the action. Controllers use resource action
names: `index, show, create, store, edit, update, destroy`. Middleware attaches per route or
globally.

## Behaviour
- Exact verb + path match; trailing slashes ignored (`http.md`).
- Unknown path → 404. Known path, wrong verb → 405. HEAD and OPTIONS as in `http.md`.
- Parameters arrive as strings; the action parses them (a non-numeric id is a 404, not a 500).
  An `{id}` is ASCII digits only (`[0-9]+`, the same as Laravel PHP's `whereNumber()` and Laravel
  Go's `routing.Number`; this skill applies it to every id, while Laravel Go's and Laravel
  Rust's integer parameters accept `+5` unless constrained): no sign, spaces,
  decimal point or `0x`. `+5`, `-1`, `%205` and `5.0` are 404, and so is a number too big for a signed 64-bit integer. Leading
  zeros are allowed (`007` is 7). Don't rely on the language's integer parser: most accept a
  sign.
- HTML forms can't send PUT/PATCH/DELETE: accept a POST with a `_method` field for those.

## Bespoke (default)
Use the language's standard router if it has one (Go's `ServeMux` takes `"GET /posts/{id}"`).
Otherwise a small table of `(method, pattern, handler)` matched in order is enough: compile
`{name}` to a capture group, try each route, collect "path matched but verb didn't" to give 405.

Keep all routes in the routes file, wired in bootstrap, in the order a reader would scan them:

```
GET    /api/posts         PostController.index    [auth]
POST   /api/posts         PostController.store    [auth]
DELETE /api/posts/{id}    PostController.destroy  [auth]
```

Dependencies (database handle, mailer, config) are given to controllers when bootstrap builds
them: a struct with fields, a constructor, a closure. That is the whole "service container"
for a small app. Laravel's container exists to wire hundreds of services; three dependencies
are wired in a few lines.

Do not add route names, groups or prefixes until two or more routes need them.

## Escalate when
- The HTTP library the language needs already includes a router (Rust's `axum`): use it rather
  than writing another.
- Dozens of routes with groups, named routes, URL generation: a focused routing library.

## Tests
- Each route's happy path; unknown path 404; wrong verb 405 with the exact `Allow`; HEAD on a
  GET route; OPTIONS; bad ids (`abc`, `+5`, `-1`, 20 digits) 404.
