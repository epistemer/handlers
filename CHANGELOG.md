# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [v0.10.0] - 2026-12-27

`openapi/v0.10.0` and `cmd/v0.10.0` go with it. `authguard` and `keyguard` have no
change and stay at `v0.9.0` and `v0.1.1`.

### Added
- **A19:** `handlers openapi` writes a constant for each name that a request
  of the document sends a value under, of the new type `openapi.Field`:
  `FieldPhone`, `FieldDevice_Id` for the nested `device.id`,
  `HeaderIdempotencyKey`. A refusal that names a field by its constant can't
  name one that the document hasn't. `x-go-name` on a parameter or a body's
  property sets the name; on a schema of `components` it names that schema's
  type and no property. A document where two fields give one Go name is
  refused with both places. Raise `handlers`, `cmd` and `openapi`
  together: the root module's `routes` generator writes the constants.

### Changed

- `examples/shop` declares its admin pages on ui (tables over models'
  generated columns, forms and actions) and holds no HTML. It was written with
  `html/template` strings, which readers copied. The README and the skill say
  what to copy for a page. No package changes.

### Fixed

- The VS Code extension (`dev/vscode`, 0.2.0) no longer crash-loops in a Go
  workspace whose module doesn't declare the handlers tool. It starts the
  server for a Go file's own module: `go tool handlers lsp` there when its
  `go.mod` declares the tool, else `handlers` on PATH, else it stays off with
  one line in its output channel. `from` and `label` stay highlighted as
  keywords while a directive line is still being typed.

## [keyguard/v0.1.1] - 2026-12-21
- **Fixed:** the wrong-key limiter keeps a client's keys in flight across
  windows: a new window let a second burst in beside the first and lost its
  wrong keys.

## [v0.9.0] - 2026-12-21

Decided by epistemer on 2026-12-16. The design is
[ADR 0010](docs/adr/0010-typed-route-permissions.md).

A18, one guard per kind of caller, decided by epistemer on 2026-12-20, is
in the same release: `authguard/v0.9.0`, `cmd/v0.9.0` and the new
`keyguard/v0.1.0` (see "A18" below).

### A18: one guard per kind of caller (breaking)
- **Breaking:** a guard admits one kind of caller and says which:
  `Callers() handlers.Sessions` (`handlers.SessionGuard`) or
  `Callers() handlers.Keys` (`handlers.KeyGuard`).
- **Breaking:** `authguard.New` returns a `handlers.SessionGuard` and admits
  sessions only. `authguard.Permissions` is `Can` alone. `WithAPIKeys`,
  `KeyOption`, `KeyLimit`, `KeyClient`, `KeyClock`, `KeyFrom`,
  `ErrTooManyKeys`, `ErrKeyUnavailable`, `ErrBothCredentials` and
  `ErrNeedsPerson` are removed; an API key header is ignored.
- **Added:** the module `github.com/epistemer/handlers/keyguard`: `New(keys,
  perms, header, …)` returns a `handlers.KeyGuard` that admits API keys
  only, judged by the key's scopes and `keyguard.Permissions.Check`, the
  owner's own record; `Limit`, `Client`, `Clock`, `KeyFrom`, `ErrNoKey`
  (401), `ErrBothCredentials` (400: a session and a key together),
  `ErrTooManyKeys` (429), `ErrUnavailable` (503). `Prepare` refuses
  a session route, a page and a fresh-proof window.
- **Added:** `keyguard/keyguardtest.Run`, the test every key permission
  store passes (in place of the draft A16 shared test).
- **Breaking:** `handlers openapi` refuses an operation that lists an API key
  and a bearer scheme, and a document whose operations list different
  kinds. `routes/v1` gains `callers` (`sessions` or `keys`), required on the
  json surface; the generated `Mount` takes a `handlers.SessionGuard` or a
  `handlers.KeyGuard` to match. Regenerate the API routes packages.
- **Added:** `handlerstest.SessionGuard` and `handlerstest.KeyGuard` wrap any
  guard as the kind a generated `Mount` asks for.

### Changed
- **Breaking:** `Route.Permission` is a `handlers.Perm` (`Key() string`),
  the permission itself, not its key (A15). `*access.Perm` implements it;
  the root module still doesn't require auth. The routes generator writes
  the permission's variable: the generated one, or the one it imports.
- **Breaking:** importing a permission has one form,
  `//h:perm <Name> from <package>` (`x-permission: <Name> from <import path>`):
  `<Name>` is an exported `*access.Perm` of a package the handler's file
  imports, a routes package or business code. A7's
  `//h:perm <key> from <package>` and `x-permission: <key> from <package>`
  are retired; each fails with the line to write instead
  (`write "h:perm PermOrdersRead from apiroutes"`).
- **Breaking:** v0.8.0's `//h:perm <key> from -` and
  `x-permission: <key> from -` (A17) are retired by the same import: a
  permission business code declares is imported by its variable,
  `//h:perm PermOrdersRead from <package>`, so the route carries the
  business package's own `*access.Perm` and the generator declares nothing
  for it. `from -` fails with that line.
- **Breaking:** `routes/v1` permissions lose `from` and `alias`, and always
  carry `var` and `text`; a route that imports a permission carries
  `permissionGo`. Regenerate the routes files; the baseline check doesn't
  count the removed entries as orphaned grants.
- **Breaking:** `handlerstest.Guard.Granted` is a `map[handlers.Perm]bool`;
  `handlerstest.Perm(key)` makes a permission for tests without auth.
- `authguard` checks the route's `*access.Perm` by identity and refuses, at
  registration, any other value or one `access` doesn't declare.

### Added
- An imported permission is checked by `gen`, `vet` and the language server
  against the package's type information, or, for a routes package whose Go
  isn't generated yet, its committed routes file. `vet` also fails when a
  vetted package drops a permission another package's committed routes
  import.
- `routes/v1`: `package.path` and a route's `permissionGo`, in the schema,
  the rules and the conformance files.
- `Mount` panics when a route's `Auth` and `Permission` disagree.
- The routes generator refuses routes packages that import permissions from
  each other in a circle (they would import each other).
- The toy shop's cancel route imports a permission the shop declares
  (`CancelOrders from shop`), its orders page imports the API's
  (`PermOrdersRead from apiroutes`), and its order page has its own
  permission by default.

## [v0.8.0] - 2026-12-20

The root module changes in the schema and the `permissions` generator;
`cmd` carries the rest. `authguard` and `openapi` are released with it and
require it.

### Added
- `//h:perm <key> from -` and `x-permission: <key> from -` (A17): the
  permission is declared by Go code outside every routes package, so the
  `permissions` generator declares nothing for it and a route can share a
  permission a business package declares, instead of panicking at start with
  `access: permission "<k>" declared twice`. The routes file records
  `from: "-"` (schema: `permissions[].from` also accepts `-`). The Go
  declaration is the one that decides the permission's level. `gen`, `vet`
  and the generator refuse `from -` for a key a routes package declares.

## [v0.7.0] - 2026-12-20

The root module has no change; `authguard`, `openapi` and `cmd` are released
with it and require it.

### Changed
- `authguard`: `New` takes a `Permissions` interface (`Can`, `Check`)
  instead of `*access.Access`, which still satisfies it, so an app can check
  permissions held in PostgreSQL through `auth/accesspg`'s `Pooled` (A14).
  `authguard` requires `auth/apikey` v0.2.0. For `authguard/v0.7.0`.
- `handlers openapi` accepts an API key in a header (`type: apiKey, in:
  header`) as a security scheme beside HTTP bearer, the scheme `WithAPIKeys`
  reads; the refusal for other schemes says so, and an API key on an
  `x-auth: session` operation is an error (A14). For `cmd/v0.7.0`.

### Fixed
- `handlers openapi` refuses a requirement that names two schemes together,
  an API key header named `Authorization` or `Cookie` or empty, two key
  header names, and an API key on an operation with `x-within`. `authguard.New`
  refuses a typed nil `Permissions` (the review of PR 44).

## [v0.6.0] - 2026-12-02

Decided by epistemer on 2026-12-02 (neozp D13): Confab's F52, F37 and the
handlers half of F56. The design is [ADR 0009](docs/adr/0009-fresh-proof-and-not-yet-links.md).

### Added
- `//h:within <duration>` and `x-within`: how recent a proof the route needs,
  1s to 24h in whole seconds, not on a public route (A11). `routes/v1`
  `withinSeconds`, `Route.Within`, `vet` and the language server check it,
  the routes template writes it. `handlerstest.Guard` has `ProofAge` and
  `ErrStale` to fake it.

- `authguard` (A11, A13): a route's `Within` becomes `auth.Within`, and
  `Admit` doesn't admit a stale route. `authguard.WithAPIKeys(keys, header)`
  admits an `auth/apikey` key on a permission route of the JSON surface, with
  a per-client limit on wrong keys, `KeyFrom`, and the errors `ErrTooManyKeys`
  (429), `ErrKeyUnavailable` (503) and `ErrNeedsPerson` (403). A key never
  reaches a session route, a page, or a route with a window. `authguard`
  requires auth v0.5.0 and `auth/apikey` v0.1.0.
- `x-within` on a path or the document is an error (it would be ignored), and
  `Mount` panics at registration for a window that is negative, over 24h, not
  whole seconds, or on a public route.

### Changed
- `Guard.Check` may replace `*r` with a copy whose context carries what the
  handler needs (authguard's key); `Mount` owns the request it passes.
- `handlers gen` no longer refuses a link to a builder of the routes package
  it is about to write, or an import of that package before it exists (A12,
  F37). `gen` writes the table and the builders come after it, so `vet` and
  the compiler are the check that the links resolve; every other type error
  still stops `gen`. `vet` and the language server keep A6's messages.

## [v0.5.3] - 2026-12-01

The nested modules require the root at v0.5.2, as #30 did for v0.5.0. No
root change: the root stays at v0.5.2.

### Changed
- `cmd`, `authguard` and `openapi` require `github.com/epistemer/handlers`
  v0.5.2 (they required v0.5.0). A standalone
  `go install github.com/epistemer/handlers/cmd/handlers@v0.5.3` now builds
  against the root that has v0.5.1's flash and recovery fixes, not v0.5.0's.
  `examples/shop` and the test apps pin v0.5.2 too.

## [v0.5.2] - 2026-12-01

The language server (`cmd`) gets vet's context; review 0011's C1. The root
module is unchanged.

### Fixed
- `handlers lsp` runs the directive pass with what `vet` and the hook know
  from the module's committed `zz_*.routes.json` files: the routes package's
  name (so `h:perm: <P> is this routes package` shows in the editor, and a
  package that hasn't been generated yet takes `<package>routes`, A8) and
  the committed routes of other packages that take its permissions (so the
  `used by this route only` warning agrees with `vet` and `gen`). It reads
  them when a file of a handler package is opened or saved, and a change
  reuses what was read; a package with no `//h:` directive reads nothing.
  After `gen` writes a routes file, the next save shows it. `vet`, the hook
  and `gen` are still the checks that count.

## [v0.5.1] - 2026-11-29

Fixes from [review 0011](docs/reviews/0011-a7-build.md), the review that
v0.4.0's fix commits and #26 were waiting for. The root module and `cmd`;
`authguard` and `openapi` are unchanged and stay at v0.5.0.

### Fixed
- `middleware.Flash`: a response that delivers nothing and adds nothing no
  longer rewrites a cookie the middleware couldn't fully read (amendment
  A10, withdrawing that part of A8). A fragment that arrived with such a
  cookie could write back messages another page had delivered, or delete
  messages a later request had added, and on a GET it changed state. What
  can't be read is still dropped whenever a delivery or an add writes the
  cookie.
- `middleware.Flash`: an add dropped as too large on its own no longer makes
  a response that delivers nothing rewrite the cookie.
- Recovery: when the error writer edits a header value in place and then
  panics, `WriteText` answers with the headers from before the route, not
  the edited ones.
- `handlers vet`, `gen` and `openapi`: the warnings `h:perm "<k>" is used by
  this route only` and `x-permission "<k>" is used by this operation only`
  count only committed routes that take `<k>` from this routes package.
  Before a package's first `gen`, `vet` takes its routes package to be
  `<package>routes` (A8) for its own-package check too, so it gives `gen`'s
  message; its count then takes routes from any package.
- `handlers lsp`: exit stops a type pass in flight and its `go list`, so the
  server no longer waits for it to finish.
- The language server's stale-result test no longer depends on how fast
  `go list` is; it had failed twice on Windows.

## [v0.5.0] - 2026-11-28

Searching routes that have parameters (neozp H5, neozp ADR 0002). Amendment
A9 (ADR 0008), locked by epistemer with the defaults of P1–P3, P9, P11 and
A9.1–A9.4. All four modules: `handlers`, `authguard`, `openapi`, `cmd`.

### Added
- `//h:param <name> [from <key>] [label <text>]`: a parameter's source, a
  GET route of the same package without parameters that suggests its
  values; `routes/v1` parameter `from` (schema, `Check`, conformance files).
- `ParamKind` (`KindString`, `KindBool`, `KindInt`, `KindUint`, `KindText`)
  and `Param.Kind`, `Param.Bits`, `Param.From` and `Param.Canon`, which the
  generated table fills (`Canon` for text types only).
- `(*Table).Link(key, url.Values)`: a route's link from string values,
  parsed as the binder parses them (`ErrNotFound`, `ErrBadParam`).
- `Hit.Link`: a search hit's link when its route has no parameters.
- `handlers lsp` completes `from` and `label` after a parameter's name and
  route keys after `from`, and goes to the source's handler from its key.

### Changed
- `search` and `view` on a route that isn't GET are errors: `h:<name> on a
  <METHOD> route: only GET pages are searched`.

### Removed
- `//h:entity`, now the error `h:entity is retired: write "h:param <name>
  from <key>" on the parameter`, and `Route.Entity`. `gen` no longer writes
  a route's `entity`; `routes/v1` files that have one stay valid.

## [v0.4.0] - 2026-11-24

Confab's first iteration (neozp decisions D4 and D6). Amendment A7 (ADR
0007), locked by epistemer with the defaults of N1–N11, and A6, a
clarification. All four modules: `handlers`, `authguard`, `openapi`, `cmd`.

### Added
- `handlers/middleware`: `Recover`, `HTMX`, `Boosted`, `Redirect`,
  `ErrNotLocal` (400, `errors.handlers.not_local`), `ErrorPage`, and the
  flash: `Flash`, `NewFlash`, `FlashName`, `FlashInsecure`,
  `Flash.Middleware`, `Flash.Add`, `Flash.Messages`, `LevelInfo`,
  `LevelSuccess`, `LevelWarning`, `LevelError` (interface §11.8).
- `ErrPanic` (`errors.handlers.panic`, 500) and `Panic{Value, Stack}`.
- `//h:perm <key> <text>` and `x-permission: <key> <text>`: a permission's
  text (§13.2).
- `//h:perm <key> from <package>` and `x-permission: <key> from <package>`:
  a permission another routes package of the app declares; `routes/v1`
  permission `from` (schema, `Check`, conformance files). The `permissions`
  generator and `vet` check references.

### Changed
- `Register` and `Mount` recover a panic in every route and catch-all
  (§12.1, step 0): logged once with its stack, written as `ErrPanic`, or
  the connection aborted after a started response. No opt-out. The default
  writers don't log `ErrPanic` a second time.
- A permission key declared in two routes packages stops the `permissions`
  generator with `...; declare it in one and take it from there with "from
  <package>"`.
- `handlers gen`, `vet` and the language server name a missing URL builder
  when a handler package links to it before it was generated:
  `<pkg>.<Name> doesn't exist yet: generate the route before linking to it`,
  and `<import path> doesn't exist yet: generate the routes before linking
  to them` from `gen` when the routes package doesn't exist yet (amendment A6, a
  clarification; Confab's F4). The refusal itself is unchanged.

## [v0.3.0] - 2026-11-22

Amendment A5 (ADR 0006), accepted by epistemer: a route can set its own body
limit in place of `WithMaxBody`'s.

### Added
- `//h:body <size>` directive on admin handlers and `x-max-body: <size>`
  extension on OpenAPI operations (`^[1-9][0-9]*(B|KiB|MiB|GiB)$`, fitting in
  `int64`, refused on `GET` routes).
- Optional `maxBody` integer field (minimum 1, absent on `GET`) on a route in
  `routes/v1` (`schema/routes.v1.json` and `internal/routesv1.Check`).
- `Route.MaxBody int64` (bytes; `0` uses the registration's `WithMaxBody`
  limit). When `Route.MaxBody > 0`, registration limits the request body to it
  in place of `WithMaxBody` (larger or smaller, and even when `WithMaxBody(0)`
  was given).
- `handlers lsp`: `body` completion (directive name, example sizes, and units
  after a number) and byte-count hover (`20MiB = 20 971 520 bytes`).

## [v0.2.0] - 2026-11-22

Amendment A4 (ADR 0005), accepted by epistemer: URL builders return links,
for ui's actions and tables. The root module and `authguard`, `openapi` and
`cmd` are released together.

### Added
- `handlers.Link`: `URL`, `String`, `Method`, `Route`, `With(url.Values)`.
  It satisfies ui's `ui.Link`, `interface{ URL() string }`.
- `handlers.Gate(admit)`: a guard's `Admit` check as ui's actions gate. A
  route link asks the check about its route; any other link is admitted.
- `handlers.NewLink`, for generated code.

### Changed
- **Breaking:** every generated URL builder returns `handlers.Link`
  instead of `string`. A use as a string writes `.URL()`:
  `http.Redirect(w, r, adminroutes.Category(id).URL(), …)`; `%s` keeps
  working through `String()`. To upgrade: require v0.2.0, run
  `go tool genx` (the handler package still type-checks against the old
  builders), then add `.URL()` where the compiler asks.

## [v0.1.0] - 2026-11-18

Initial release of the root module (`github.com/epistemer/handlers`) and its
nested modules (`github.com/epistemer/handlers/authguard`,
`github.com/epistemer/handlers/openapi`, `github.com/epistemer/handlers/cmd`).

### Added

- **Core runtime (`handlers`):** `Route`, `Param`, `Surface` (`HTML`, `JSON`),
  `Auth` (`Public`, `Session`, `Permission`), `From`, `WithRoute`, `Guard`,
  `Option` (`WithErrors`, `WithMaxBody`, `WithMiddleware`), `ErrorWriter`
  (`WriteText`, `WriteJSON`, `Status`), sentinel errors (`ErrBadParam`,
  `ErrNotFound`, `ErrTooLarge`, `ErrInvalidRequest`, `ErrInvalidField`),
  `Mount` plumbing (`NewMount`, `Handle`, `HandleHTTP`, `Writer`, `Done`,
  `Param*`, `Segment`, `Rest`, `Text`), and route lookup/search (`Table`,
  `NewTable`, `ByKey`, `Routes`, `Query`, `Hit`, `Search`).
- **genx generators (`genx.meta.yaml`) and `routes/v1` schema:** `routes`
  (`Prefix`, `Routes`, `ByKey`, URL builders, admin `Handler`/`Register`, API
  `Mount`), `labels` (`labels/v1` for `i18n`), and `permissions`
  (`auth/access` `Perm*` variables, enforcing single-package ownership).
- **Test helpers (`handlers/handlerstest`):** `Guard`, `ErrNoSession`,
  `ErrForbidden`, and `AssertPublic`.
- **Auth guard (`handlers/authguard`):** `New(a, ac)` adapting `auth` and
  `auth/access` to `handlers.Guard` with `Prepare` declaration checks,
  `Check` enforcement, and lazy memoizing `Admit`.
- **OpenAPI adapter (`handlers/openapi`):** `Mount` and `Router` adapting
  `oapi-codegen`'s strict `std-http` server to `handlers.Mount` with
  `kin-openapi` request validation, value stripping on error causes, and
  multipart streaming.
- **CLI (`github.com/epistemer/handlers/cmd/handlers`):**
  - `gen`: parses and type-checks `//h:` directives, checks `routes/v1`,
    supports `-out`, `-package`, `-prefix`, `-check`, `-strict`, and `-baseline`.
  - `openapi`: validates OpenAPI 3.0.x documents, extensions (`x-route-key`,
    `x-permission`, `x-auth`, `x-label`), and `#/components/schemas/Error`
    responses, supporting `-out`, `-package`, `-key-prefix`, `-check`,
    `-strict`, and `-baseline`.
  - `vet`: validates handler packages and cross-checks keys, permissions, and
    `ServeMux` patterns across committed `zz_*.routes.json` files, with
    `-strict`, `-baseline`, and `-hook` (`PostToolUse` / `AfterTool`).
  - `lsp`: JSON-RPC language server with syntax diagnostics on edit, type
    checks on save, completion, hover, and `h:entity` go-to-definition.
- **Editor and agent tools (`dev/`):** VS Code extension (`dev/vscode`),
  Claude Code plugin with `vet -hook` and `handlers` skill (`dev/claude-plugin`,
  `.claude-plugin/marketplace.json`), and Gemini CLI extension
  (`dev/gemini-extension`).
- **Documentation and example:** locked contract (`docs/interface.md`),
  API review (`docs/api-review.md`), runnable quickstart (`README.md`,
  `scripts/quickstart.sh`), and `examples/shop`.
