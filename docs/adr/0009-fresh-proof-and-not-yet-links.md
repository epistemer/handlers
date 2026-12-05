# ADR 0009: a route's fresh-proof window, and links that aren't errors yet

| | |
|---|---|
| Status | Decided by epistemer on 2026-12-02 (neozp D13: Confab's F52 and F37 on their defaults). Amendments A11 and A12, for v0.6.0 |
| Date | 2026-12-02 |
| Roadmap item | W1 (the second wave of neozp D13) |
| Deciders | epistemer decided; Claude chose the forms below |

## Context

**F52.** `auth.Within(d)` is a requirement for `Require`, but a route's
directives named a permission and a level, not a window, so a handler called
`h.Auth.Check(ctx, auth.Within(...))` itself and turned `ErrStale` into a
redirect to its step-up: the same lines at every dangerous action, and the one
that gets forgotten.

**F37.** A6 made `handlers gen` refuse a handler package that links to a
builder its routes package doesn't have yet. Writing a route and linking to it
in one edit, which is what a person does, therefore stopped `make generate`;
every new route cost the same dance (take the links out, generate, put them
back, or a ten-line stub file). It recurred about a dozen times in Confab's
third iteration.

## Decision

**F52: the window belongs to the route.** `//h:within <duration>` beside
`//h:body`, and `x-within` on the API, as `//h:body` and `x-max-body` are. The
alternative, a window in the permission's declaration, would make every route
that shares a permission share a window; a permission is shared on purpose
(D6) and its routes' risks differ (reading an order and cancelling it), so
the window sits on the route and the permission stays what it is.

- The value is a Go duration that is a whole number of seconds, 1s to 24h.
  A window is a freshness requirement, not a timer; sub-second is noise and
  a day is the longest a proof stays meaningful. Not on a public route, which
  has no session to prove.
- `routes/v1` carries `withinSeconds` (an integer), so the schema has no
  duration syntax to parse; the routes template writes `Within: N * time.Second`.
- `vet` and the language server check it with the one rule engine; `gen` and
  `openapi` write it.
- `authguard` turns it into `auth.Within(d)` beside the route's other
  requirement, and `Admit` reports a route whose proof is stale as not
  admitted, so ui's actions can hide it or ask the person to confirm; the
  refusal is `auth.ErrStale`, which the app's error page redirects to its
  step-up as it does `ErrNoSession`. `handlerstest.Guard` fakes it: `ProofAge`
  and `ErrStale`.

**F37: `gen` doesn't refuse, `vet` checks.** The decision's wording was "gen
generates, then fails if the package still doesn't type-check". `handlers gen`
writes only `zz_<package>.routes.json`; the Go builders are written afterwards
by the routes generator in genx, so `gen` cannot re-check the link after it
writes its own output. The check afterwards is `handlers vet` (which `make
check` runs after `make generate`) and the compiler, which refuse an
unresolved link with A6's messages as before. So: `gen` treats an undefined
name of the routes package, and the import of a routes package that doesn't
exist yet, as not yet an error; any other type error stops `gen` as before.
This is the original ask of F4.

## Consequences

- A new route and its link are one edit and one `make generate`.
- A mistyped builder name in a link isn't caught by `gen` any more; it is
  caught by `vet` and `go build`, in the same `make check` that already
  follows generation.
- A route with a `within` window refuses an old proof with `ErrStale` (403)
  and lists as not admitted.
