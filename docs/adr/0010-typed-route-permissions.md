# ADR 0010: The route table carries the permission, not its key

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-16 |
| Roadmap item | A14 |
| Deciders | epistemer; proposed by Claude |

## Context

Since v0.1 each handler has its own permission by default, and `//h:perm`
and `//h:auth` only change that default: routes share one (a form's GET and
POST), a route opts out (`public`, `session`), or (A7) a route takes one
another routes package declares. The permissions generator declares a typed
`*access.Perm` for each, and an app grants and checks those.

The route table, though, carried the permission's key as a string, and
`authguard` looked it up by key at registration. So a route and the code
that grants or checks its permission met only at run time, through a
string, and a permission an app declared in its own Go code could not gate
a route at all: the app had to repeat its key in a directive and hope the
two agreed.

The point of the directives is that these mistakes are found when the app
is built, not when it runs or in review.

## Options

1. Keep the key, and check at generation that each key matches a declared
   permission. Still a string at run time, and still no way to name a
   permission the app declares in Go.
2. Make `Route.Permission` an `*access.Perm`. The root module would require
   auth, which it deliberately doesn't.
3. Make `Route.Permission` a small interface, `handlers.Perm`
   (`Key() string`), which `*access.Perm` implements; the generated table
   holds the variable itself; `//h:perm <package>.<Name>` names an exported
   `*access.Perm` a Go package declares.

## Decision

Option 3. The generated table holds the permission's variable, the guard
checks that very value, and a handler can name a permission an app declares
in Go with `//h:perm <package>.<Name>`, resolved and checked by `gen` and
`vet` like a parameter's type.

## Consequences

- A permission is the same Go value in the route table, in the code that
  grants it and in the code that checks it: renaming or deleting it breaks
  the build, not a request.
- The default stays: every handler gets its own permission, generated in
  its routes package. The Go form is for a permission the app already
  declares; key sharing and `from` stay for permissions declared by routes.
- A routes package imports the routes packages it takes permissions from,
  so `routes/v1` carries `package.path`, and routes packages that take from
  each other in a circle are an error (they would import each other).
- `Route.Permission` changes type: v0.7.0. `handlerstest.Guard.Granted` is
  keyed by the value; `handlerstest.Perm(key)` makes one for tests.
- `authguard` refuses a permission that isn't an `*access.Perm` that access
  declares, at registration.
- The Go form is refused in OpenAPI's `x-permission`: a spec is not Go.
- A handler file must import the package it names, as Go code would. A file
  that names it only in the directive needs a use of it (Go refuses an
  unused import).
