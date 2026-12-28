---
name: handlers
description: How to use handlers (github.com/epistemer/handlers), neozp's route package, with //h: directives for admin pages, OpenAPI 3.0.x specs for JSON APIs, genx generators (routes, labels, permissions), typed URL builders and Perm*/L10n* values, authguard (sessions, with fresh-proof windows), keyguard (API keys), the openapi adapter, Table.Search, handlerstest, and editor/agent tools. Use it when writing or checking //h: route directives, setting up genx.yaml with handlers gen/openapi/vet, wiring adminroutes.Register or apiroutes.Mount with authguard and oapi-codegen, linking to a route through its generated builder instead of a path or key string, handling handlers errors (ErrBadParam, ErrNotFound, ErrTooLarge, ErrInvalidRequest, ErrInvalidField, ErrPanic), recovering panics, redirecting with or without htmx, rendering error pages or carrying a flash message across a redirect (handlers/middleware: Recover, Redirect, HTMX, Boosted, ErrorPage, Flash), importing a permission declared in another routes package or in business code (//h:perm <Name> from <package>) or giving one its text, asking a dangerous route for a fresh proof (//h:within, x-within, auth.ErrStale), admitting API keys on the JSON surface (v0.9.0: keyguard.New, KeyFrom, ErrNoKey, ErrTooManyKeys, ErrUnavailable; v0.8.0: authguard.WithAPIKeys), implementing route search with Table.Search (Hit.Link) or reaching a route with parameters through Table.Link and a parameter's source (//h:param <name> from <key>, Param.Kind), testing routes with handlerstest (Guard, ProofAge, AssertPublic) and authtest, or configuring handlers lsp and hooks.
---

# Using handlers

Written for **handlers v0.10.0** (2026-12-27: constants for a request's fields,
A19), with `cmd/v0.10.0`, `authguard/v0.9.0`, `openapi/v0.10.0` and
`keyguard/v0.1.1`, on `genx v0.2.0`,
`i18n v0.3.1`, `errors v0.1.0`, and (for `authguard` and `keyguard`)
`auth v0.5.0` and `auth/apikey v0.2.0`. v0.9.0 is breaking: the route table
carries the permission itself (A15, one import form
`//h:perm <Name> from <package>`, v0.8.0's `from -` retired) and each kind of
caller has its own guard (A18, API keys through `keyguard`). Lines marked
v0.8.0 describe what it removed. Look at `go.mod`; if newer, read
`CHANGELOG.md` in https://github.com/epistemer/handlers. `docs/interface.md`
is the locked contract and `examples/shop` is a complete app with end-to-end
tests. For how a page is written, copy its `internal/admin` or Confab's talks
page (`internal/admin/talks.go` in https://github.com/epistemer/example): a page
declares tables, forms and actions, ui renders them, and the app holds no HTML.
**the contract is `docs/interface.md`; when this skill and that file
disagree, the file wins**. Load the `genx`, `i18n`, `errors`, and `auth`
skills too.

Release tags this skill is written for: `v0.9.0`, `v0.10.0`, `authguard/v0.9.0`, `cmd/v0.9.0`, `cmd/v0.10.0`, `keyguard/v0.1.1`, `openapi/v0.9.0`, `openapi/v0.10.0`.

## The model

- **Two producers, one domain, three generators.** `handlers gen` reads
  `//h:` doc-comment directives on Go handler methods; `handlers openapi`
  reads an OpenAPI 3.0.x spec. Both emit `zz_<pkg>.routes.json` (`routes/v1`).
  From it, `genx` runs `handlers: routes` (`zz_<pkg>_routes.go`),
  `handlers: labels` (`zz_<pkg>.labels.json` -> `i18n: labels` ->
  `zz_<pkg>_i18n.go`), and `handlers: permissions` (`zz_<pkg>_permissions.go`).
- **Declare once, reference by identifier.** A route's key, path, method,
  permission and label are declared once, in its directives (or the spec),
  and checked at `gen`. Go code then uses what is generated from them: the
  URL builder (`adminroutes.Order(id)`), the permission (`adminroutes.PermOrdersManage`),
  the label (`adminroutes.L10nOrder`). A typo or a removed route is then a
  compile error, not a 404 found in review. See *Typed values, not strings*.
- **`net/http` `ServeMux` only.** No third-party router. Every registered
  route runs in fixed order: panic recovery (always on) -> body limit
  (`//h:body`, else `WithMaxBody`) -> `Route` into context (`handlers.From`)
  -> `Guard.Check` (unless `public`) -> `WithMiddleware` -> API request
  validation (JSON surface) -> path parameter binding (HTML surface) -> handler.
- **Fail closed.** `Route` enters `r.Context()` before `Guard.Check`.
  `Register` and `Mount` panic on a nil mux/handler, a nil guard when any
  route is not `public`, a `Guard.Prepare` error, or an unhandled route.
  Under a prefix, `Done` registers `<prefix>/` answering `ErrNotFound`
  (404, no `Allow`).

## Directives (admin HTML surface)

A directive is a doc-comment line `//h:<name>` or `//h:<name> <value>`: no
space after `//`, lower-case name, one space before value, trimmed to end of
line. Handlers are exported methods on **one** receiver type per package:

```go
//h:key orders.detail
//h:method GET
//h:path /orders/{id}
//h:desc Order detail
//h:perm orders.manage
//h:view
//h:search
//h:param id from orders.search label Order ID
func (h *H) Order(w http.ResponseWriter, r *http.Request, id ids.OrderID) error

//h:key orders.refund
//h:method POST
//h:path /orders/{id}/refund
//h:desc Refund order
//h:perm orders.refund Refund orders
//h:within 5m
func (h *H) Refund(w http.ResponseWriter, r *http.Request, id ids.OrderID) error
```

| Directive | Value | Default |
|---|---|---|
| `key` | dot-separated `[a-z0-9][A-Za-z0-9_]*` | required |
| `method` | `GET`, `POST`, `PUT`, `PATCH`, `DELETE` (any case) | required |
| `path` | starts `/`, no trailing `/` (unless `/`), `{name}` and trailing `{name...}`, no `{$}` | required |
| `desc` | non-empty text | readable `key`, with warning |
| `auth` | `public`, `session`, `unverified` | route's permission at `Verified` |
| `perm` | `<key>`, `<key> <text>` (the permission's text), or `<Name> from <package>` (v0.9.0: imports an exported `*access.Perm` declared elsewhere); only when `auth` is default, or `unverified` for a permission declared here (an import's level is set where it is declared) | route's `key` |
| `view` | none, or `true`; GET only | off (`false`) |
| `search` | none, or `true`; GET only | off (`false`) |
| `body` | `^[1-9][0-9]*(B\|KiB\|MiB\|GiB)$` (`512KiB`, `20MiB`, fits in `int64`, not on `GET`) | registration's `WithMaxBody` |
| `within` | a Go duration of whole seconds, 1s to 24h (`5m`, `90s`); not on `auth public` | none: any proof the session has |
| `param` | `<name> [from <key>] [label <text>]`, at least one (`<name>` is a path parameter, once each). `from` names the parameter's **source**: a GET route of the same package without parameters that suggests its values (ui's suggestions protocol), which ui's palette turns into a remote select | readable parameter name; no source |

handlers honours no `_method` (neozp D11): a form POST never reaches a
`DELETE`, `PATCH` or `PUT` route. An action that must work without script
declares its route `POST`; the others need script.

`//h:entity` is retired (v0.5.0): write `from` on the parameter. An *entity
route* is derived: a searchable route that isn't a view and whose single
parameter has a source.

- **Parameter types** (bound in signature order after `w` and `r`): `string`,
  `bool`, signed/unsigned integers except `uintptr`, named types over those,
  or `T` with `T` implementing `encoding.TextMarshaler` and `*T` implementing
  `encoding.TextUnmarshaler` (text wins if both). `{name...}` must be a
  string type. Types declared in the handler package itself are refused.
  Prefer a named ID type (`ids.OrderID`) over a bare `int64`: the builder
  then takes that type, so an order link can't be built from a customer ID.
- **Errors** (`<file>:<line>:<col>: <message>`, exit 1, writes nothing):
  - Unknown directive: `unknown directive h:<name>`.
  - Near-miss (`// h:...`, `//H:...`, `//p[id]:label X`): `not a directive: write "<fixed>"`.
  - Duplicate directive: `h:<name> given twice` / `h:param <name> given twice`.
  - Bad values: `h:method: "<v>" is not GET, POST, PUT, PATCH or DELETE`,
    `h:auth: "<v>" is not public, session or unverified`,
    `h:<view|search> takes no value or true, not "<v>"`,
    `h:desc is empty`, `h:<key|perm>: "<v>" is not a key`,
    `h:path: "<v>" must start with "/"`, `must not end with "/"`, `must not contain "{$}"` / `ServeMux` reason,
    `h:body: "<v>" is not a size: write a positive whole number and B, KiB, MiB or GiB, as 20MiB`,
    `h:body: "<v>" is larger than a body can be`,
    `h:body on a GET route, which has no body`,
    `h:within: "<v>" is not a window: write a whole number of seconds with a unit, as 5m`,
    `h:within: "<v>" is outside 1s to 24h`,
    `h:within on a public route, which has no session to prove`,
    `h:param: write "h:param <name> [from <key>] [label <text>]"`, `h:param: no parameter <name>`,
    `h:<view|search> on a <METHOD> route: only GET pages are searched`,
    `h:entity is retired: write "h:param <name> from <key>" on the parameter`.
  - Auth/perm/source rules: `h:perm needs a permission route, not auth <auth>`,
    `permission "<k>": <key a> is unverified and <key b> isn't`,
    `permission "<k>": text "<b>" differs from "<a>" at <file>:<line>`.
  - Importing a permission (v0.9.0, A15):
    `h:perm <key> from <package>: import the permission by its Go variable: write "h:perm Perm<Key> from <package>"`,
    `h:perm <package>.<Name>: write "h:perm <Name> from <package>"`,
    `h:perm <Name>: write "h:perm <Name> from <package>", with nothing after`,
    `h:perm <Name> from <package>: its level is set where it is declared, not by h:auth unverified`,
    `h:perm <Name> from <package>: <package> isn't imported by <file>`,
    `h:perm <Name> from <package>: <package> is this package's routes package: write the permission's key`,
    `h:perm <Name> from <package>: <path> can't be loaded` / `<path> declares no <Name>`,
    `h:perm <Name> from <package>: <package>.<Name> is <declaration>, not a variable of type *access.Perm`,
    `h:param <name>: "<v>" is not a key`, `h:param <name>: from names the route itself`,
    `h:param <name>: no route with key "<k>"`,
    `h:param <name>: <k> is <METHOD>, and a source must be GET`,
    `h:param <name>: <k> has parameters, and a source can't`.
  - Signatures/types: `directives on <A> and <B>: one handler type per package`,
    `missing h:<key|method|path>`,
    `directives must be the doc comment of a handler method`,
    `<Name> isn't a handler: <not a method|not exported|the first parameters must be http.ResponseWriter and *http.Request|it must return error>`,
    `wildcard {<name>} has no parameter`, `parameter <name> has no wildcard in <path>`,
    `parameter <name>: a {<name>...} wildcard needs a string type`,
    `parameter <name>: type <T> can't be read from a path`,
    `parameter <name>: type <T> is declared in this package; declare it in another so the generated package can import it`,
    `the package doesn't type-check: <first error>`. A link to a builder
    the routes package doesn't have yet is not an error for `gen` (v0.6.0);
    `vet` and the language server name it:
    `<pkg>.<Name> doesn't exist yet: generate the route before linking to it`
    and `<import path> doesn't exist yet: generate the routes before linking to them`.
  - Duplicates/collisions: `key "<k>" also at <file>:<line>`,
    `<METHOD> <prefix><path> also at <file>:<line>`,
    `<METHOD> <prefix><path> conflicts with <METHOD> <prefix><path> at <file>:<line>`,
    `keys "<a>" and "<b>" both give the Go name <Name>`,
    `<Name> is a name the generated package declares`,
    `<Name> is also the label variable of <key>`,
    `<Name> is also the variable of permission <key>`.
- **Warnings** (append ` (warning)`; fail only with `-strict`):
  - `missing h:desc; the label is "<text>"`
  - `h:perm "<k>" is used by this route only` (`gen` and `vet` also count
    committed routes of other packages that take `<k>` from this one; the
    language server reads the same committed files, so it agrees with `vet`
    once they are generated). This is the warning a **mistyped shared
    permission** gives (`//h:perm orders.mange` declares a new permission):
    run `vet -strict` in CI so it fails the build.
  - Against baseline (`the committed file` or `-baseline <git ref>`):
    `key "<k>" is gone since <baseline>: its translations and permission grants are orphaned`,
    `permission "<k>" is gone since <baseline>: its grants are orphaned`,
    `parameter label "route_param.<key>.<p>" is gone since <baseline>: its translations are orphaned`.

## Commands and flags

Install as a Go tool: `go get -tool github.com/epistemer/handlers/cmd/handlers`.
Invoke `go tool handlers <command>`. Exit status: `0` clean, `1` diagnostics
(or warnings with `-strict`), `2` usage.

| Command | Flags | Behavior |
|---|---|---|
| `gen <pkg dir>` | `-out <dir>` (req), `-package <name>`, `-prefix <path>`, `-check`, `-strict`, `-baseline <ref>` | Checks directives and writes `<out>/zz_<pkg>.routes.json`. `-check` fails with `<file> is missing` or `<file> is stale` |
| `openapi <spec>` | `-out <dir>` (req), `-package <name>`, `-key-prefix <key>`, `-check`, `-strict`, `-baseline <ref>` | Checks OpenAPI 3.0.x spec and writes routes JSON |
| `vet <pkgs>` | `-strict`, `-baseline <ref>`, `-hook` | Checks handler packages + all committed `zz_*.routes.json` (each vetted package replaces its matching `source` file) for cross-package key, permission and `ServeMux` collisions, and that links to builders resolve. Writes nothing |
| `lsp` | none | JSON-RPC language server over stdin/stdout |

- `vet -hook` reads Claude Code / Gemini CLI JSON (`tool_input.file_path`),
  checks `.go` files inside cwd, prints `{"decision":"block","reason":"handlers vet found faults in the route directives:\n<diagnostics>"}` on errors, and always exits `0`.

## Manifest and generated files

`genx.yaml` (interface §3.1) and a `//go:build genx` `tools.go` importing
`_ "github.com/epistemer/handlers"` and `_ "github.com/epistemer/i18n"`:

```yaml
version: 1
producers:
  - name: admin-routes
    run:   [go, tool, handlers, gen, -prefix, /admin, -out, internal/admin/adminroutes, ./internal/admin]
    check: [go, tool, handlers, gen, -check, -prefix, /admin, -out, internal/admin/adminroutes, ./internal/admin]
    emits: [internal/admin/adminroutes/zz_adminroutes.routes.json]
  - name: api-routes
    run:   [go, tool, handlers, openapi, -key-prefix, api, -out, internal/api/apiroutes, api/openapi.yaml]
    check: [go, tool, handlers, openapi, -check, -key-prefix, api, -out, internal/api/apiroutes, api/openapi.yaml]
    emits: [internal/api/apiroutes/zz_apiroutes.routes.json]
use:
  - github.com/epistemer/handlers: [routes, labels, permissions]
  - github.com/epistemer/i18n: [labels]
```

Five committed files per surface in `<out>`:
`zz_<pkg>.routes.json`, `zz_<pkg>_routes.go`, `zz_<pkg>.labels.json`,
`zz_<pkg>_i18n.go`, `zz_<pkg>_permissions.go` (omitted when 0 permissions).
`routes` requires `handlers: labels` and `i18n: labels` (for `L10n*` vars).
`permissions` needs auth in the module graph.

## Generated Go and runtime API

Every generated routes package exports:
- `const Prefix` (`""` or `"/..."`)
- `var Routes []handlers.Route` (declaration order; do not mutate)
- `func ByKey(key string) (handlers.Route, bool)`
- One typed URL builder per route: `func Order(p0 ids.OrderID) handlers.Link`
  (escapes segments with `handlers.Segment`, `{name...}` with
  `handlers.Rest`, text types with `handlers.Text`, ints/bools with
  `strconv`). Use as a string: `.URL()`
  (`http.Redirect(w, r, adminroutes.Order(id).URL(), …)`); `%s` works via
  `String()`. Pass it as it is to ui's elements and actions (`ui.Link`) and
  to `middleware.Redirect`.
- Admin (`html`): `type Handler interface` and `func Register(mux *http.ServeMux, h Handler, g handlers.Guard, opts ...handlers.Option)`
- API (`json`): `func Mount(mux *http.ServeMux, g handlers.<SessionGuard|KeyGuard>, spec *openapi3.T, register func(rt *openapi.Router), opts ...handlers.Option)`
- Labels (`i18n`): `L10n<RouteName>`, `L10n<RouteName><Param>`, `L10n(path string) i18n.TKer`
- Permissions (`auth/access`): `Perm<Key>` (`*access.Perm`, from
  `access.Permission(key, text[, auth.Unverified])`); `priceLists.items`
  -> `PermPriceListsItems`. No key constants are generated: a route's key
  is `adminroutes.Order(id).Route().Key`, a permission's
  `adminroutes.PermOrdersManage.Key()`.

Runtime (`github.com/epistemer/handlers`):
- `Link`: `URL()`, `String()`, `Method()`, `Route()` (a copy),
  `With(url.Values)` (replaces the query, keeps a fragment). Comparable.
- `Gate(admit func(Route) bool) func(interface{ URL() string }) bool`: a
  guard's `Admit` check as ui's actions gate. A route link (or a type
  embedding `Link`) asks admit; any other link is admitted. Set it per
  request: `admit, err := guard.Admit(r)`, then
  `actions.Gate.With(ctx, handlers.Gate(admit))`. Gate(nil) panics. The gate
  decides what a page shows; the route's guard still runs on every request.
- `Route` (`Key`, `Method`, `Prefix`, `Pattern`, `Surface` (`HTML`/`JSON`),
  `Auth` (`Public`/`Session`/`Permission`), `Permission`, `Label`, `View`,
  `Searchable`, `MaxBody` (bytes; `0` uses the registration's limit,
  else replaces `WithMaxBody`), `Within` (`time.Duration`; `0`: any proof),
  `Operation`, `Params []Param`).
- `Param{Name, Rest, Label, Kind, Bits, From, Canon}`: `Kind` is a
  `ParamKind` (`KindString`, `KindBool`, `KindInt`, `KindUint`, `KindText`),
  `Bits` the width of an integer (`strconv.IntSize` for `int`/`uint`),
  `From` the source's key, `Canon` (text kinds only, generated) the value as
  `UnmarshalText` then `MarshalText` leave it.
- `From(ctx) (Route, bool)`, `WithRoute(ctx, rt)`.
- `Guard` (`Prepare`, `Check`, `Admit`); `SessionGuard` (authguard) and
  `KeyGuard` (keyguard) mark the kind of caller one admits, so a spec's
  `Mount` takes only the kind its document serves (A18): mounting the other
  doesn't compile. From v0.6.0 `Check(r, rt)` may
  replace `*r` with a copy whose context carries what the handler needs
  (keyguard does, for an API key); a custom guard may do the same.
- Options: `WithErrors(ErrorWriter)` (defaults: `WriteText` for HTML,
  `WriteJSON` `{"code": key, "message": text}` for JSON), `WithMaxBody(n)`
  (default 1 MiB; `0` disables), `WithMiddleware(mw...)`.
- `Status(err)` returns `413` for `ErrTooLarge` or `*http.MaxBytesError`,
  else `errors.KindOf(err).Status()`. Writers log statuses `>= 500` via
  `slog.Default()` and never leak `err.Error()`.
- Sentinel errors: `ErrBadParam` (`%s is not valid`, 400), `ErrNotFound`
  (404), `ErrTooLarge` (413), `ErrInvalidRequest` (400), `ErrInvalidField`
  (400), `ErrPanic` (500, "the server failed to answer"; its cause is a
  `*handlers.Panic{Value, Stack}`, for `errors.As`). Test with `errors.Is`
  against these, never against message text.
- **Recovery**: every route and catch-all recovers a panic. It is
  logged once (`handlers: panic`, with `route`, `panic`, `stack`), then
  `ErrPanic` goes to the error writer (the default writers don't log it
  again); after a started response the connection is aborted. Headers the
  handler set are dropped, those from before it (outer middleware) kept.
  No opt-out: report panics from the error writer via `*Panic`. Remove an
  app's own recovering wrapper.
- Without a prefix, `Done` registers no catch-all (so `ServeMux` 405 with
  `Allow` remains). `HEAD` hits `GET` routes; `/` registers `<prefix>/{$}`.
- `Mount`, `NewMount`, `Handle`, `HandleHTTP`, `Writer`, `Done`, `Param*`,
  `Segment`, `Rest`, `Text`, `NewLink` are for generated code and `openapi`;
  apps don't call them directly.

## Typed values, not strings

neozp's rule: names are declared once and referenced by Go identifier, so a
wrong name fails the build, not code review. With handlers:

| Need | Write | Never |
|---|---|---|
| A link, redirect, `hx-get`, form action | `adminroutes.Order(id)` (a `handlers.Link`) | `"/admin/orders/" + id`, `fmt.Sprintf` of a path |
| A permission check in app code | `a.Check(ctx, ac.Can(adminroutes.PermOrdersRefund))` | `access.Lookup("orders.refund")` |
| The field that an API's refusal names | `string(apiroutes.FieldPhone)` | `"phone"` |
| A grant, an API key's scopes | `ac.Grant(ctx, g, adminroutes.PermOrdersManage)`, `[]string{apiroutes.PermOrdersRead.Key()}` | `"orders.manage"` |
| A route's or parameter's label | `adminroutes.L10nOrder`, `adminroutes.L10nOrderId` | `i18n.Key("route.orders.detail", …)` |
| "Is this the orders page?" | `rt.Key == adminroutes.Orders().Route().Key` | `rt.Key == "orders.list"` |
| A flash level | `middleware.LevelSuccess` | `"success"` |
| An error's identity | `errors.Is(err, handlers.ErrNotFound)`, `auth.ErrStale` | `err.Error() == …` |

Where handlers' API still takes a plain string, keep the literal in one
place:

- `ByKey(key)`, `Table.Link(key, values)`: for keys that arrive as data (a
  search hit's `Route.Key`, a palette's submit, `Param.Name`). From Go code,
  call the builder instead.
- `AssertPublic(t, routes, keys ...string)`: pass `Builder().Route().Key`,
  so a renamed or removed route stops the test from compiling.
  (`handlerstest.Guard.Granted` took `PermX.Key()` strings in v0.8.0; in
  v0.9.0 it is `map[handlers.Perm]bool`, keyed by `adminroutes.PermX`.)
- `authguard.WithAPIKeys(keys, header)` (v0.8.0; `keyguard.New(keys, perms, header)` in v0.9.0): declare the header once,
  `const apiKeyHeader = "X-API-Key"`, and use it in wiring, docs and tests.
- Your own route-adjacent names (a route group, a query parameter your
  handler reads) go in a package-level `const` of a named type:
  `type orderQuery string; const qStatus orderQuery = "status"`.

Directives are the declaration: `//h:param id from orders.search` and
`//h:perm PermOrdersRead from apiroutes` (the exported Go variable, not
the key) refer to declared things, and `gen`, the `routes` generator and
`vet` check every such reference.

## `handlers/middleware`

The request's lifecycle around handlers, in the root module (errors and
i18n only).

```go
import "github.com/epistemer/handlers/middleware"

fl := middleware.NewFlash() // dev over plain HTTP: middleware.NewFlash(middleware.FlashInsecure())
root.Handle(adminroutes.Prefix+"/", a.Load(auth.Cookie())(fl.Middleware(adminMux)))
srv := &http.Server{Handler: tr.Middleware()(root)} // i18n outside the flash

// A handler that saved:
fl.Add(r.Context(), middleware.LevelSuccess, L10nEventSaved, ev.Name)
return middleware.Redirect(w, r, adminroutes.Event(ev.ID))

// The shell shows the messages that came with this request:
for level, msg := range fl.Messages(ctx) { /* toast(level, msg.T(ctx)) */ }
```

- `Redirect(w, r, to interface{ URL() string })`: htmx → 204 +
  `HX-Redirect`; else 303. Another site's address returns `ErrNotLocal`
  (400, `errors.handlers.not_local`), writing nothing: safe for a return
  address from a query. A nil `to` panics. `HTMX(r)`, `Boosted(r)` read
  `HX-Request`, `HX-Boosted`.
- `ErrorPage(page func(w, r, status int, err error) error)` is an
  `ErrorWriter` for `handlers.WithErrors`: it logs like `WriteText`, calls
  `page` with `handlers.Status(err)`, and falls back to text if `page`
  fails before writing. A 404/500 page is still a returned error
  (`handlers.ErrNotFound`, any error's kind); `page` branches on `HTMX(r)`.
  It is also where `auth.ErrNoSession` and `auth.ErrStale` redirect to
  sign-in and step-up.
- `Recover(ew)` gives an app's own handlers (outside routes packages) the
  same recovery as routes.
- **The flash.** `Add(ctx, level, msg i18n.Ter, args...)` with `level` one
  of `LevelInfo`, `LevelSuccess`, `LevelWarning`, `LevelError` (untyped
  string constants: use them, not the words). A key travels as key and args
  and renders in the reader's locale; an error or other `Ter` (a `Static`)
  is rendered when added, as text. Args keep their kind (strings, bools,
  integers including defined types, floats, keys). `Add` panics outside
  `fl.Middleware` (wrap a test handler with it) and on another level.
- **When it shows.** `Messages(ctx)` returns the messages the request
  arrived with, never this request's own adds. The first `text/html` page
  (status < 300 or 400–599; content type set, or sniffed) to a request that
  isn't `HEAD` or a non-boosted htmx request delivers them; redirects, 204s,
  JSON, text/plain and downloads carry them on; a 5xx drops what its own
  request added. A page that renders no toast region still uses them up:
  show them in the shell of every page. Wrap the HTML surfaces only.
- The cookie: `__Host-flash` (`FlashName` changes the base), Secure,
  HttpOnly, SameSite=Lax, Path=/, 5 minutes, unsigned base64url JSON;
  `FlashInsecure()` drops Secure and the prefix (tie it to auth's
  `cookie.insecure`). It is written only when a response delivers messages
  or adds some; a response that does neither leaves the cookie alone,
  unreadable parts and all. Delivering a message clears the cookie on the
  GET that shows it; that isn't a change of state (neozp D10).
- **ui** shows flashes as toasts through its own interface,
  `Add(ctx, level string, msg i18n.Ter, args ...any)` and
  `Messages(ctx) iter.Seq2[string, i18n.Ter]`, which `*middleware.Flash`
  satisfies; see the ui skill for how its `Reply` and toasts use it.

## Permissions and `authguard`

```go
guard := authguard.New(a, ac) // github.com/epistemer/handlers/authguard: sessions only (v0.9.0, A18)
// API keys have their own guard and their own document (v0.9.0, A18):
// keyGuard := keyguard.New(keys, perms, "X-API-Key") // github.com/epistemer/handlers/keyguard
adminMux := http.NewServeMux()
adminroutes.Register(adminMux, adminH, guard, handlers.WithErrors(admin.ErrorPage))
root.Handle(adminroutes.Prefix+"/", a.Load(auth.Cookie())(adminMux))
```

- Every route is `Permission` (`Verified`) by default, keyed by `//h:perm` or
  its own `//h:key`. Routes sharing `//h:perm` must agree on `unverified`.
- **A permission's text**: `//h:perm talks.review Review talks`
  (`x-permission: talks.review Review talks`). Routes that give one give
  the same. Without it: the route's text when one route of the declaring
  package uses it, else the readable key. Give shared permissions a text:
  it's what an admin sees when granting.
- **Importing a permission declared elsewhere** (v0.9.0, A15): one form,
  `//h:perm <Name> from <package>`. `<Name>` is an exported `*access.Perm`
  variable and `<package>` the name the handler's file imports its package
  by: another routes package (`//h:perm PermOrdersRead from apiroutes`) or
  business code (`//h:perm CancelOrders from shop`, where the shop declares
  `var CancelOrders = access.Permission("orders.cancel", "Cancel orders")`).
  A file whose only use of the package is the permission imports it blank
  (`_ "example.com/shop/apiroutes"`). In OpenAPI there are no imports, so
  `x-permission: PermOrdersRead from example.com/shop/apiroutes`. `gen`,
  `vet` and the language server check that the variable exists (from the
  package's types, or a routes package's committed routes file before its
  Go is generated), so a missing or renamed one fails the build of the
  routes, and `vet` on the declaring package fails when it drops one that
  committed routes elsewhere import. Its key, text and level are the
  declaration's: nothing may follow it, and no `//h:auth unverified`.
  Nothing is generated for it; the route table carries that variable. The
  v0.4.0 `<key> from <package>` and the `<package>.<Name>` forms are
  retired, and their errors give the line to write
  (`write "h:perm PermOrdersRead from apiroutes"`).
- **The route table carries the permission itself** (v0.9.0, A15):
  `Route.Permission` is a `handlers.Perm` (`Key() string`), the generated
  `Perm<Key>` variable or the imported one (`apiroutes.PermOrdersRead`,
  `shop.CancelOrders`), so grants, checks and routes meet at one Go value.
  Compare it with `==`, never by key. Routes packages that import
  permissions from each other in a circle are an error.
- `authguard.New(a, ac, opts...)` panics if `a` or `ac` is nil, a typed nil included. `Prepare` fails if
  any `Permission` route's permission isn't an `*access.Perm` that
  `access.Permissions()` holds.
- **`ac` is any `authguard.Permissions`** (`Can`; authguard v0.7.0, A14;
  `Check` dropped in v0.9.0, A18): `auth/access`'s `*Access`, or, when the
  groups live in PostgreSQL, `auth/accesspg`'s `ac.Pooled()` (accesspg
  v0.2.0). API keys are not judged here: they go through `keyguard` and the
  key owner's own record.
- **An API's keys in the spec** (cmd v0.7.0, A14): declare
  `apiKey: {type: apiKey, in: header, name: X-API-Key}` under
  `securitySchemes` and name it in `security`, on permission operations only.
  `handlers openapi` refuses an API key in a query or cookie, one on an
  `x-auth: session` operation or with `x-within`, a requirement naming two
  schemes together, a header named `Authorization`, `Cookie` or empty, and
  two key header names. (v0.9.0, A18) It also refuses an operation that
  lists a key and a bearer scheme, and a document whose operations don't
  all list the same kind; the routes file says `callers: keys` or
  `callers: sessions`, and `Mount` asks for a `handlers.KeyGuard` or a
  `handlers.SessionGuard` to match, so a key document on `authguard` fails
  to compile.
- `Check` calls `a.Check(ctx)` for `Session`, `a.Check(ctx, ac.Can(p))` for
  `Permission`, adds `auth.Within(rt.Within)` when the route has a window,
  and refuses `Public`. Refusals (`ErrNoSession` 401,
  `ErrNotVerified`/`ErrStale`/`ErrForbidden` 403) flow to the error writer.
- `Admit(r)` reads `auth.From(ctx)` once, memoizes session, per-permission
  and per-window checks lazily under a mutex, logs non-refusal errors once
  at warn level, and returns nil error. A route whose window the proof is
  too old for isn't admitted, so ui's actions hide it.
- **A fresh proof** (`//h:within 5m`, `x-within: 5m`): for a dangerous
  route (refund, delete, change a role). An older proof is `auth.ErrStale`
  (403); the app's error page redirects it to its step-up as it does
  `ErrNoSession`. The window is the route's, not the permission's: routes
  sharing a permission may differ.
- **API keys through authguard** (v0.8.0 only; v0.9.0 removes this for
  `keyguard`, below) (`WithAPIKeys(keys *apikey.Store, header, opts...)`, `keys`
  from `auth/apikey`). A request to a *permission* route of the *JSON*
  surface carrying the header is judged as the key's, and no other: a
  wrong, unknown or revoked key is `apikey.ErrInvalid` (401); a store that
  can't answer is `authguard.ErrKeyUnavailable` (503); then `key.Can` (the
  scopes name the permission and the owner holds it now, else
  `auth.ErrForbidden`, 403); a route with a window is
  `authguard.ErrNeedsPerson` (403); then `keys.Used`. The handler reads
  `authguard.KeyFrom(r.Context())`. A key never reaches a session route or a
  page (the header is ignored and the route answers as with no session), and
  is ignored on a public route. `KeyLimit(n, per)` (default 10 wrong keys a
  minute per client, `ErrTooManyKeys` 429), `KeyClient(f)` (who a client is;
  default `RemoteAddr`'s host, so set it behind a proxy), `KeyClock` (tests).
  `WithAPIKeys` panics on a nil store or a header that isn't a header name.
  Create keys with scopes from the generated values:
  `keys.Create(ctx, owner, "ci", []string{apiroutes.PermOrdersRead.Key()})`.

## The API side (`handlers openapi` and `openapi.Mount`)

OpenAPI 3.0.x only (`GET`, `POST`, `PUT`, `PATCH`, `DELETE`). Mount prefix
comes from `servers[0].url` path (`""` if no `servers`; trailing `/` or path
variables refused). Path params map to `string`, `int32` (`integer` +
`format: int32`), `int64` (`integer`), `bool` (`boolean`); `x-go-type` on
path parameters is refused.

- **Security:** every operation requires `security: []` (`public`), an HTTP
  `bearer` requirement (permission at `Verified`, or `x-auth: session` for
  `session`), or a `type: apiKey, in: header` one. A document serves one
  kind of caller (A18): all bearer (`callers: sessions`) or all API key
  (`callers: keys`); mixing them is an error. Optional security (`{}` beside schemes) is refused.
- **Extensions:** `x-route-key` (overrides derived `<key-prefix>.<op_id>`),
  `x-permission` (a key, `<key> <text>`, or `<Name> from <import path>`, the
  full import path where `perm` names the package), `x-auth: session`, `x-label` (falls
  back to `summary`, then readable `operationId`), `x-max-body` (string size
  with `body`'s syntax, e.g. `"20MiB"`, not on `GET`; errors: `x-max-body must be a string, as "20MiB"`,
  `x-max-body: "<v>" is not a size: …`, `x-max-body: "<v>" is larger than a body can be`,
  `x-max-body on a GET route, which has no body`), `x-within` (as
  `within`'s value, `"5m"`; errors: `x-within must be a string, as "5m"`,
  `x-within: "<v>" is not a window: …`, `x-within: "<v>" is outside 1s to 24h`,
  `x-within on a public operation, which has no session to prove`, and on a
  path or the document `x-within on a path: put it on each operation` /
  `x-within on the document: put it on each operation`).
- **Errors:** `#/components/schemas/Error` must have string `code` and
  `message`, and every `4XX`/`5XX`/`default` JSON response must use it.
- **Field names (A19):** the routes package has a constant of type `openapi.Field` for each
  name that a request sends a value under: `Field…` (path, query, a body's property),
  `Header…`, `Cookie…`. A nested property is `FieldDevice_Id` for `device.id`; an array's
  elements are under the array's name. Name a refusal's field by its constant, never by a
  string. `x-go-name` on a parameter or property sets the name, which two fields of one Go
  name need (`fields "<a>" and "<b>" (at …) both give the Go name …: set x-go-name on one`).
  On a schema of `components` it names the type and no property. From the releases after
  `v0.9.0`: raise `handlers`, `cmd` and `openapi` together.
- Run `oapi-codegen` (e.g. via `go:generate`) with `std-http-server: true`,
  `strict-server: true`, `models: true`, `embedded-spec: true` (`GetSpec()`):

```go
spec, err := apigen.GetSpec() // GetSwagger before oapi-codegen v2.8
apiroutes.Mount(apiMux, guard, spec, func(rt *openapi.Router) {
	apigen.HandlerWithOptions(
		apigen.NewStrictHandlerWithOptions(apiSrv, nil, apigen.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  rt.RequestError,
			ResponseErrorHandlerFunc: rt.WriteError,
		}),
		apigen.StdHTTPServerOptions{
			BaseURL: apiroutes.Prefix, BaseRouter: rt, ErrorHandlerFunc: rt.RequestError,
		})
})
root.Handle(apiroutes.Prefix+"/", a.Load(auth.Bearer())(apiMux))
```

- `openapi.Router` validates requests against the operation via
  `kin-openapi` (`AuthenticationFunc: NoopAuthenticationFunc`, JSON body put
  back for handler, `multipart/form-data` streamed via `ExcludeRequestBody`),
  strips rejected input values from causes, and maps failures to
  `ErrTooLarge`, `ErrInvalidField` (parameter name or JSON pointer), or
  `ErrInvalidRequest`. `Mount` panics at registration on an invalid window.

## Search

```go
table := handlers.NewTable(adminroutes.Routes, apiroutes.Routes) // panics on duplicate key
hits, err := table.Search(r, guard, tr, handlers.Query{
	Text:  q,
	Only:  func(rt handlers.Route) bool { return rt.Searchable },
	Limit: 20,
})
```

`Table.Search` calls `g.Admit(r)` once (or admits `Public` only if `g == nil`),
then runs one `tr.Search` over prefix `route.` in `i18n.Code(r.Context())`
(falling back to `tr.Default()`), matching `Text` case-insensitively against
either translated or source text, returning `Hit{Route, Text, Link}` in key order.
`Hit.Link` is the route's link when it has no parameters, else the zero
`Link`.

A route with parameters is reached through its values, when the key and
values arrive as data (a hit's `Route.Key`, its `Params[i].Name`):

```go
l, err := table.Link(hit.Route.Key, url.Values{hit.Route.Params[0].Name: {v}})
// equals the builder's URL() and Route(); ErrNotFound for an unknown key,
// ErrBadParam (with the label) for a missing, repeated, empty or bad value
```

`Table.Link` parses each value by its kind as the binder does and consults
no guard: check the target route yourself before showing or following the
link. ui's `ui/palette` does all of this for a command palette.

## Testing

- `handlerstest.Guard{Session: true, Granted: map[handlers.Perm]bool{adminroutes.PermOrdersManage: true}}`
  (v0.9.0: keyed by the permission value; `handlerstest.Perm("k")` makes one
  for a table without auth)
  is a fake `handlers.Guard` returning `handlerstest.ErrNoSession` (401) or
  `handlerstest.ErrForbidden` (403). Set `ProofAge: 10 * time.Minute` to
  test a window: a route whose `Within` is shorter is refused with
  `handlerstest.ErrStale` (403).
- `handlerstest.AssertPublic(t, adminroutes.Routes, adminroutes.SignIn().Route().Key, ...)`
  fails if public routes drift (a new public route, or one that stops being).
- `genxtest.AssertGenerated(t)` (plus a test running `go tool handlers vet -strict ./...`)
  ensures generated files stay current and links resolve.
- For end-to-end tests, combine `authtest.New(t)`, `i18ntest.New(t, ...)`,
  `access.New(db)`, `authguard.New(kit.Auth, ac)`, and `httptest.NewTLSServer`
  with a cookie jar (align `kit.Clock` to wall time for cookie jars; see
  `examples/shop/main_test.go`). Request pages through builders
  (`srv.URL + adminroutes.Order(id).URL()`), not path literals.

## Editor and agent tools

- `go tool handlers lsp`: syntax diagnostics on open/change, syntax + type
  pass on save (with vet's context: the routes package and the other
  packages' taking routes, read on open and save), completion (`//h:`,
  values, `body` sizes, handler params, `from`/`label` and route keys after
  `from`), hover (`body` as bytes, `within`), go-to-definition on `from`'s
  key, UTF-8/UTF-16 position negotiation. Advisory: `vet`, the hook and
  `gen` are the checks that count.
- `dev/vscode`: VS Code client for `handlers lsp` + TextMate grammar (`from`
  and `label` as keywords). It starts the server for a Go file's own module:
  `go tool handlers lsp` when that `go.mod` declares the tool, else `handlers`
  on PATH, else it stays off with one line in its output channel.
- `dev/claude-plugin`: `PostToolUse` hook (`handlers vet -hook`) + this skill
  (`handlers@epistemer-handlers`).
- `dev/gemini-extension`: `AfterTool` hook (`handlers vet -hook`) + `GEMINI.md`.

## Gotchas

- **Reserved names:** handler methods / `operationId`s cannot be `Handler`,
  `Register`, `Mount`, `Routes`, `ByKey`, `Prefix`, `L10n`, or collide with
  any generated `L10n*` or `Perm*` variable.
- **One handler type per package:** all `//h:` methods in a Go package must
  be on the same receiver type.
- **Declare a permission in one routes package:** declaring the same key in
  two `routes/v1` files fails `permissions` generation and `handlers vet`
  (`...; declare it in one and import it from there with "h:perm Perm<Key> from <package>"`).
  Import it elsewhere by its variable.
- **Generated code is a separate package:** never pass `-out` to the handler
  package itself, and put custom path-parameter types in a separate package
  (e.g. `internal/ids`) so both packages can import them without a cycle.
- **Keys and parameter names are permanent:** translations (`route.<key>`,
  `route_param.<key>.<param>`) and `auth/access` grants are keyed by them.
  Keep `-baseline origin/main` in CI so removals warn before merge.
- **Upgrading from v0.5.x:** a custom `Guard` gets requests `Mount` owns and
  may replace `*r` in `Check`; `authguard` needs auth v0.5.0 (in v0.9.0
  it no longer reads keys; `keyguard` needs auth v0.5.0 and `auth/apikey`
  v0.2.0). From v0.1.0: require v0.2.0+, run `go tool genx`
  first, then add `.URL()` where the compiler asks.
- **Write the handler and its link, then generate** (v0.6.0, A12). A route
  and the link to its builder can be one edit and one `go tool genx`:
  `handlers gen` writes the table and the builders come after it, so a link
  to a builder the package is about to get isn't an error for `gen`. `handlers
  vet` (run it after generating, as `make check` does) and the compiler are
  the check that the links resolve, and `vet` names a missing builder
  (`adminroutes.EventsDelete doesn't exist yet: generate the route before
  linking to it`). Renaming or removing a handler, or giving its path another
  parameter, is the same one edit: what the older routes package doesn't fit
  isn't an error for `gen` either (after `cmd/v0.10.0`, which refuses it; there,
  delete the generated `zz_*_routes.go` and run it again). Any other type error
  still stops `gen`.
- **A dangerous route asks for a fresh proof with `//h:within 5m`** (v0.6.0,
  A11; `x-within: 5m` on the API). The guard turns it into `auth.Within`: an
  older proof is `auth.ErrStale` (403) and `Admit` doesn't admit the route,
  so ui's actions hide it. The app's error page redirects `ErrStale` to its
  step-up as it does `ErrNoSession`. The window is the route's, not the
  permission's. A key can't satisfy a window: `keyguard` refuses such a
  route when it is mounted, and `handlers openapi` refuses `x-within` with
  an API key.
- **One guard per kind of caller** (v0.9.0, A18, breaking): people sign in
  and come in through `authguard`, a `handlers.SessionGuard`; programs call
  with an API key and come in through `keyguard`, a `handlers.KeyGuard`.
  Never one guard for both: a key must never reach permissions that people
  hold through groups. `authguard` ignores an API key header (a key alone is
  `ErrNoSession`); its `Permissions` is `Can` alone.
- **API keys** (v0.9.0, A18): their own OpenAPI document whose operations
  all list `type: apiKey, in: header` (a document that mixes bearer and key
  is a `handlers openapi` error), so its generated `Mount` asks for a
  `handlers.KeyGuard`. Mount it on its own mux with no `a.Load`, behind
  `keyguard.New(keys, perms, "X-API-Key")`: `keys` an `auth/apikey` store,
  `perms` a `keyguard.Permissions` whose `Check(ctx, owner, p)` answers from
  the key owner's own record (a script's rights, a supplier's grants), not
  from staff groups. Run `keyguardtest.Run` on that store. A permission
  route with no key is 401 (`keyguard.ErrNoKey`), a wrong or revoked key
  401, no scope or no right 403, ten wrong keys a minute from one client 429
  (`keyguard.Limit`, `keyguard.Client` behind a proxy; since keyguard/v0.1.1
  a key still being checked when a minute ends stays counted, and a wrong
  one then counts in the new minute), a store that is down
  503 (`keyguard.ErrUnavailable`); the handler reads
  `keyguard.KeyFrom(r.Context())`. `keyguard` refuses, at mount, a session
  route, a page and a route with a window. In tests, wrap the fake as
  `handlerstest.KeyGuard{Guard: g}` or `handlerstest.SessionGuard{Guard: g}`;
  `handlerstest.Guard` has `ProofAge` and `ErrStale` to test a window.
- **A second surface in one app** (Confab's speaker portal, findings F48):
  a second routes package (`-prefix /portal`, its own handler type and
  `genx.yaml` producer, its own `Register` on its own mux behind the same
  `a.Load(auth.Cookie())`). Share one auth, one guard and one flash; keep per
  surface the error writer, the middleware that puts the actions gate, label
  cache, theme and flash into the context, and the shell. A permission can
  belong to the new surface (`portal.talks`) and a group of the same
  `auth/access` holds it. `gen` tolerates links to a package's *own* routes
  package before it exists, not to another surface's: when two handler
  packages link to each other's builders, stage the first `genx` run with
  directive-only stubs, then add the real handlers. A permission opens a surface; a rule about *one*
  thing (this speaker's talks) is the app's check, in the store (auth's
  `access.ScopedPermission` and `CanOn` where they fit).
- **Surface isolation:** mount admin (`auth.Cookie()`) and API
  (`auth.Bearer()`) on separate `http.ServeMux` instances so cookies cannot
  reach API routes or bearer tokens reach admin routes.

## Working with Gemini (agy)

agy reads workspace skills from `.agents/skills/`, so this file has an
identical copy at `.agents/skills/handlers/SKILL.md`, and the repository's
`GEMINI.md` tells Gemini to read it. When you brief Gemini on handlers code, name
that path and ask it to read the file first; don't paste the file into the
brief.

## Keeping this skill current

This file lives in handlers's repository at `.claude/skills/handlers/SKILL.md`
(https://github.com/epistemer/handlers), with an identical copy for agy at
`.agents/skills/handlers/SKILL.md` and one for the dev plugin at
`dev/claude-plugin/skills/handlers/SKILL.md`. When the exported API changes,
update this file in the same pull request and copy it over the other two. When you
prepare a release, bump the "Written for" line and add the new tag to the
line "Release tags this skill is written for:". CI (neozp's
`tools/agents/check`) fails when the copies differ, when the API changed but
this file didn't, and when a release or a pushed tag isn't on that line;
the Skills job also fails when the dev plugin's copy differs. Apps vendor
it with neozp's `tools/skills/sync`.
