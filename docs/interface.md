# handlers — Interface

> Status: **locked on 2026-11-18**, by Claude on epistemer's instruction to
> freeze it. A change to anything here is an amendment (§17); one that
> changes what an app writes or gets back is epistemer's to decide. The
> choices Claude made in it were confirmed by epistemer the same day. Reviewed before the lock:
> [review 0005](reviews/0005-interface.md).
>
> Amendment A7 ([ADR 0007](adr/0007-request-lifecycle.md)) was locked by
> epistemer on 2026-11-24 with the defaults of N1–N11; the parts marked
> (A7) describe it.
>
> This document says what an app writes and what it gets back. The design
> and its reasons are [ADR 0001](adr/0001-routes-domain.md) and
> [brief.md](brief.md); the spikes are ADRs 0002–0004.

## 1. Modules and packages

| Module | Package | What | Depends on |
|---|---|---|---|
| `github.com/epistemer/handlers` | `handlers` | The runtime (§11) and `genx.meta.yaml` with the generators `routes`, `labels`, `permissions` (§9) | errors, i18n |
| | `handlers/handlerstest` | Test helpers (§11.6) | |
| | `handlers/middleware` | (A7) Recovery for the app's own handlers, redirects and htmx, the error page, the flash (§11.8) | |
| `github.com/epistemer/handlers/authguard` | `authguard` | (A18) A `SessionGuard` over auth, for people who sign in (§11.4) | auth |
| `github.com/epistemer/handlers/keyguard` | `keyguard`, `keyguard/keyguardtest` | (A18) A `KeyGuard` over `auth/apikey`, for programs that call with a key, and the test its stores pass (§11.9) | auth, auth/apikey |
| `github.com/epistemer/handlers/openapi` | `openapi` | The adapter for oapi-codegen's server (§11.5) | kin-openapi |
| `github.com/epistemer/handlers/cmd` | `cmd/handlers` | The command: `gen`, `openapi`, `vet`, `lsp` (§6) | golang.org/x/tools, kin-openapi |

An app with only admin pages needs the root module, `authguard` and the
command. The `openapi` module is for an API.

Tools in `dev/` (§15) are versioned with the repository, not as Go modules.

## 2. Decisions

The brief's table (D1–D19) and the spikes, as they stand at the freeze.

| # | Decision | Source |
|---|---|---|
| D1 | Module and package `handlers`; label keys `route.<key>`, `route_param.<key>.<param>` | epistemer |
| D2 | Admin routes are comment directives on handler methods, checked like code | epistemer |
| D3 | The API is spec-first: one OpenAPI 3.0 file | epistemer; ADR 0003 |
| D4 | handlers declares `auth/access` permissions for routes and guards them | epistemer |
| D5 | Editor and agent tools live in `dev/` | epistemer |
| D6 | Two producers write `routes/v1`; three trivial generators read it | ADR 0001 |
| D7 | `routes/v1` is owned here until a second package uses it | ADR 0001 |
| D8 | `net/http` `ServeMux` only | brief |
| D9 | A handler is `func (h *H) X(w http.ResponseWriter, r *http.Request, <path params>) error` | brief |
| D10 | No route meta in i18n: a generated route table instead | ADR 0001 |
| D11 | Auth: `public`, `session`, `unverified`, default the route's permission at `Verified` | epistemer |
| D12 | Fail closed: route in context before the guard; registration panics without a guard or with an undeclared permission | brief |
| D13 | The API's server is oapi-codegen's strict `std-http` server through handlers' adapter | ADR 0003 |
| D14 | Handlers return errors; handlers writes them from `errors.Public` and `errors.KindOf` | brief |
| D15 | The core depends on errors and i18n only; auth, kin-openapi and x/tools are in nested modules | brief; this document |
| D16 | Route keys are permanent; a removed key is a warning | epistemer |
| D17 | Rendering, menus and CRUD tables are out of scope. Recovery, redirects, htmx helpers and the flash are in (A7, `handlers/middleware`; neozp D4) | brief; epistemer |
| D18 | `//h:param <name> label <text>` replaces `//p[<name>]:label` | epistemer |
| D19 | The VS Code extension is a client of `handlers lsp`; the Claude Code plugin ships the hook, not a language server | epistemer; ADR 0004 |

## 3. What an app writes

### 3.1 The manifest

```yaml
# genx.yaml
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

- `routes` needs `labels` and i18n's `labels`: the generated code refers to
  the label variables they generate in the same package.
- `permissions` needs auth in the app's module graph. An app without auth
  leaves it out, and then can't mount routes other than `public` ones
  without its own `Guard`.
- The command is a `tool` in the app's `go.mod`
  (`go get -tool github.com/epistemer/handlers/cmd/handlers`).
- The app keeps a `//go:build genx` file that imports
  `github.com/epistemer/handlers` blank, as genx requires.

### 3.2 Files

| File | Written by | Committed |
|---|---|---|
| `<out>/zz_<package>.routes.json` | `handlers gen` or `handlers openapi` | yes |
| `<out>/zz_<package>_routes.go` | generator `routes` | yes |
| `<out>/zz_<package>.labels.json` | generator `labels` | yes |
| `<out>/zz_<package>_i18n.go` | i18n's generator `labels` | yes |
| `<out>/zz_<package>_permissions.go` | generator `permissions` | yes |

`<out>` is the producer's `-out`; `<package>` is `-package`, default the
last element of `-out`. The generated package is never the handler package
itself (§8).

### 3.3 Wiring

```go
guard := authguard.New(a, ac)

admin := http.NewServeMux()
adminroutes.Register(admin, &adminui.H{...}, guard, handlers.WithErrors(adminui.ErrorPage))

api := http.NewServeMux()
spec, _ := apigen.GetSpec() // oapi-codegen's embedded spec (GetSwagger before v2.8)
apiroutes.Mount(api, guard, spec, func(rt *openapi.Router) {
	apigen.HandlerWithOptions(
		apigen.NewStrictHandlerWithOptions(apiImpl, nil, apigen.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  rt.RequestError,
			ResponseErrorHandlerFunc: rt.WriteError,
		}),
		apigen.StdHTTPServerOptions{BaseURL: apiroutes.Prefix, BaseRouter: rt, ErrorHandlerFunc: rt.RequestError})
})

root := http.NewServeMux()
root.Handle(adminroutes.Prefix+"/", a.Load(auth.Cookie())(admin))
root.Handle(apiroutes.Prefix+"/", a.Load(auth.Bearer())(api))
srv := &http.Server{Handler: tr.Middleware()(root)}
```

- Each surface gets its own mux and its own `a.Load`, so the API accepts
  only bearer tokens and admin pages only the cookie. Both packages have a
  prefix here; a package without one is mounted at `/` on its own mux.
- The app wraps the muxes with i18n's middleware and auth's `Load`, as those
  packages require. handlers registers only its routes and, under a
  prefix, one catch-all (§12.4).

## 4. Directives

### 4.1 Form

A directive is a comment line `//h:<name>` or `//h:<name> <value>`: no space
after `//`, a lower-case name, one space before the value. The value runs
to the end of the line, without leading or trailing spaces. gofmt leaves
this form alone and godoc hides it.

A handler's directives are its doc comment (they may share it with ordinary
comment lines). A handler is an exported method whose first two parameters
are `http.ResponseWriter` and `*http.Request`, whose other parameters are
its path parameters, in any grouping, and which returns `error`. All the
handlers of a package are methods of one type.

```go
//h:key categories.profile
//h:method GET
//h:path /categories/{id}
//h:desc Category detail
//h:param id from categories.search label Category ID
func (h *H) Category(w http.ResponseWriter, r *http.Request, id int64) error {
```

### 4.2 Directives and values

| Directive | Value | Default |
|---|---|---|
| `key` | dot-separated segments, each `[a-z0-9][A-Za-z0-9_]*` | required |
| `method` | `GET`, `POST`, `PUT`, `PATCH`, `DELETE`, any case | required |
| `path` | starts with `/`; doesn't end with `/` unless it is `/`; `ServeMux` wildcards `{name}` and, last, `{name...}`; no `{$}` | required |
| `desc` | text, not empty | the key made readable (§13.3), with a warning |
| `auth` | `public`, `session`, `unverified` | the route's permission at `Verified` |
| `perm` | `<key>`; (A7) `<key> <text>`, the permission's text; (A15) `<Name> from <package>`, a permission declared elsewhere, imported by its exported Go variable. (A15, breaking) A7's `<key> from <package>`, A17's `<key> from -` (v0.8.0) and the draft `<package>.<Name>` are retired | the route's key |
| `view` | none, or `true`; (A9) GET routes only | off |
| `search` | none, or `true`; (A9) GET routes only | off |
| `entity` | another route's key, in the same package, not its own. (A9) Retired: an error naming `//h:param <name> from <key>` | none |
| `body` | `^[1-9][0-9]*(B\|KiB\|MiB\|GiB)$`: a positive whole number and a unit, no space, units as written (`512KiB`, `20MiB`); the bytes it names fit in an `int64` | the registration's `WithMaxBody` |
| `within` | (A11) `^[1-9][0-9]*(s\|m\|h)…`: a Go duration that is a whole number of seconds, 1s to 24h (`5m`, `90s`); not on `auth public` | none: any proof the session has |
| `param` | `<name> label <text>`, `<name>` a parameter of the handler; once per parameter. (A9) `<name> [from <key>] [label <text>]`, at least one of the two: `from` names the parameter's source, a GET route of the same package without parameters ([ADR 0008](adr/0008-param-sources.md)) | the parameter's name made readable; no source |

- (A11) `within` is how recently the user must have proved who they are
  for this route, as `auth.Within(d)`. It is the route's, not the
  permission's: routes sharing a permission may differ. A proof older than
  the window is `auth.ErrStale`, and the app's error page sends the person
  to its step-up, as it does for `ErrNoSession`.
- `unverified` declares the route's permission at `auth.Unverified`.
- `perm` is only for routes whose `auth` is the default or `unverified`.
- (A15) `perm`'s value imports a permission when it starts with an
  exported Go identifier: `<Name> from <package>`, with nothing after.
  `<package>` is the name the handler's file imports a package by, as Go
  code would write it (a blank import, for a file whose only use of the
  package is the permission, goes by the package's own name), and
  `<Name>` is an exported variable of type `*access.Perm` that package
  declares: a routes package's generated `Perm…` variable, or a permission
  business code declares with `access.Permission`. `gen`, `vet` and the
  language server check that it exists, from the package's type
  information, or, for a routes package whose Go isn't generated yet,
  from its committed routes file; a missing one fails the build of the
  routes. Its key, text and level are the declaration's, so the route
  can't be `unverified`. The routes package imports the package and its
  table carries the variable; nothing is declared for it.
- Otherwise `perm`'s value is `<key> <text>` when more follows the key,
  else `<key>`: a permission this package declares, shared by every route
  of the package that names the key.
- (A7) Routes of one package that give a permission a text give the same
  one. Routes that share one must agree on `unverified`.
- Parameter types: `string`, `bool`, the integer types other than `uintptr`, a type whose
  underlying type is one of those, or a type `T` with `*T` implementing
  `encoding.TextUnmarshaler` and `T` implementing `encoding.TextMarshaler`;
  when a type is both, the text methods win. A `{name...}` parameter is a
  string type. A parameter type declared in the
  handler's own package is refused (§8).

## 5. Diagnostics

### 5.1 Form

Every diagnostic is `<file>:<line>:<col>: <message>`, the position of the
directive line or of the handler's `func` keyword; on the command line,
warnings end with ` (warning)`. Messages are stable: tests compare them word
for word, except the part a message quotes from Go (`ServeMux`'s reason, a
type error), which tests match by its fixed prefix. A run with an error writes nothing; warnings don't stop it unless
`-strict` is given.

A handler package is written, generated, then linked. (A12) `handlers gen`
writes the route table and the routes generator writes the builders after
it, so a link to a builder of the package gen is about to write, or an import
of that package before it exists, is not yet an error for `gen`: write the
handler and its link in one edit, run `gen` (or `genx`). `handlers vet`,
which runs after generation, and the compiler are the checks that the links
resolve, and `vet` says which builder is missing with the two A6 rows below.
The same holds for a routes package that is there and older than the
handlers: `gen` doesn't stop at its `Handler` still having a method that was
renamed, removed or given another signature, nor at a call of a builder with
the arguments the route has now. Every other type error still stops `gen`. Of the type errors, the first of these two
kinds is reported; otherwise the first error, as `doesn't type-check`.

### 5.2 Errors

| Case | Message |
|---|---|
| A name that isn't a directive | `unknown directive h:<name>` |
| A near-miss: `//`, optional spaces, `h` or `H`, optional spaces and `:`; or `//`, optional spaces and `p[` (prose such as `// h key …` or `// Handler …` never matches) | `not a directive: write "<fixed>"` (the line as a directive, `//p[id]:label X` → `//h:param id label X`) |
| A directive twice on one handler | `h:<name> given twice`; for `param`, `h:param <name> given twice` |
| `method` | `h:method: "<v>" is not GET, POST, PUT, PATCH or DELETE` |
| `auth` | `h:auth: "<v>" is not public, session or unverified` |
| `view`, `search` | `h:<name> takes no value or true, not "<v>"` |
| `desc` empty | `h:desc is empty` |
| `key`, `perm` | `h:<name>: "<v>" is not a key` |
| (A9) `entity` | `h:entity is retired: write "h:param <name> from <key>" on the parameter` |
| (A9) `view`, `search` on a route that isn't GET | `h:<name> on a <METHOD> route: only GET pages are searched` |
| `path` | `h:path: "<v>" must start with "/"` · `h:path: "<v>" must not end with "/"` · `h:path: "<v>": <ServeMux's reason>` |
| `body` | `h:body: "<v>" is not a size: write a positive whole number and B, KiB, MiB or GiB, as 20MiB` · `h:body: "<v>" is larger than a body can be` · `h:body on a GET route, which has no body` |
| (A11) `within` | `h:within: "<v>" is not a window: write a whole number of seconds with a unit, as 5m` · `h:within: "<v>" is outside 1s to 24h` · `h:within on a public route, which has no session to prove` |
| `param` | `h:param: write "h:param <name> label <text>"` · `h:param: no parameter <name>`. (A9) the first becomes `h:param: write "h:param <name> [from <key>] [label <text>]"`; `from`'s diagnostics are in ADR 0008 §7 |
| `perm` with `public` or `session` | `h:perm needs a permission route, not auth <auth>` |
| Routes sharing a permission disagree on `unverified` | `permission "<k>": <key a> is unverified and <key b> isn't` |
| (A7) Two texts for one permission | `permission "<k>": text "<b>" differs from "<a>" at <file>:<line>` |
| (A15) A retired form: `<key> from <package>`, `<package>.<Name>` | `h:perm <key> from <package>: import the permission by its Go variable: write "h:perm Perm<Key> from <package>"` · `h:perm <package>.<Name>: write "h:perm <Name> from <package>"` |
| (A15) A Go name with no `from <package>` | `h:perm: "<Name>" is not a key; to import a permission, write "h:perm <Name> from <package>"` · `h:perm <Name>: write "h:perm <Name> from <package>", with nothing after` |
| (A15) `<package>` isn't a package name | `h:perm <Name> from <package>: "<package>" is not a package name` |
| (A15) An import with `auth unverified` | `h:perm <Name> from <package>: its level is set where it is declared, not by h:auth unverified` |
| (A15) `<package>` not an import of the handler's file | `h:perm <Name> from <package>: <package> isn't imported by <file>` |
| (A15) `<package>` is this routes package | `h:perm <Name> from <package>: <package> is this package's routes package: write the permission's key` |
| (A15) The package doesn't load, or doesn't declare `<Name>` | `h:perm <Name> from <package>: <path> can't be loaded` · `h:perm <Name> from <package>: <path> declares no <Name>` · `h:perm <Name> from <package>: <path> declares no permission <Name>` (a routes file) |
| (A15) `<Name>` isn't a `*access.Perm` variable | `h:perm <Name> from <package>: <package>.<Name> is <declaration>, not a variable of type *access.Perm` |
| Directives on two types | `directives on <A> and <B>: one handler type per package` |
| A missing directive | `missing h:<name>` (key, method, path) |
| Directives outside a doc comment | `directives must be the doc comment of a handler method` |
| Not a handler | `<Name> isn't a handler: <reason>`, reason one of `not a method`, `not exported`, `the first parameters must be http.ResponseWriter and *http.Request`, `it must return error` |
| A duplicate key | `key "<k>" also at <file>:<line>` |
| A duplicate method and pattern | `<METHOD> <prefix><path> also at <file>:<line>` |
| A conflict `ServeMux` refuses | `<METHOD> <prefix><path> conflicts with <METHOD> <prefix><path> at <file>:<line>` |
| A wildcard without a parameter | `wildcard {<name>} has no parameter` |
| A parameter without a wildcard | `parameter <name> has no wildcard in <path>` |
| `{name...}` with a non-string parameter | `parameter <name>: a {<name>...} wildcard needs a string type` |
| A type the binder can't parse | `parameter <name>: type <T> can't be read from a path` |
| A type from the handler's package | `parameter <name>: type <T> is declared in this package; declare it in another so the generated package can import it` |
| (A9) `param`'s `from` not a key | `h:param <name>: "<v>" is not a key` |
| (A9) `from` naming its own route | `h:param <name>: from names the route itself` |
| (A9) `from` unknown | `h:param <name>: no route with key "<k>"` |
| (A9) A source that isn't GET | `h:param <name>: <k> is <METHOD>, and a source must be GET` |
| (A9) A source with parameters | `h:param <name>: <k> has parameters, and a source can't` |
| Two keys, one Go name | `keys "<a>" and "<b>" both give the Go name <Name>` |
| A reserved or taken Go name | `<Name> is a name the generated package declares` · `<Name> is also the label variable of <key>` · `<Name> is also the variable of permission <key>` |
| The package doesn't type-check | `the package doesn't type-check: <first error>` |
| The package links to a builder its routes package doesn't have yet (A6; (A12) reported by `vet`, not by `gen`) | `<pkg>.<Name> doesn't exist yet: generate the route before linking to it`, at the use; `<pkg>` as the file imports it |
| The package imports its routes package before it exists (A6; (A12) `vet` and the language server, no longer `gen`) | `<import path> doesn't exist yet: generate the routes before linking to them`, at the import |

### 5.3 Warnings

| Case | Message |
|---|---|
| No `desc` | `missing h:desc; the label is "<text>"` |
| A route key gone since the baseline | `key "<k>" is gone since <baseline>: its translations and permission grants are orphaned` |
| A permission gone | `permission "<k>" is gone since <baseline>: its grants are orphaned` |
| A parameter gone | `parameter label "route_param.<key>.<p>" is gone since <baseline>: its translations are orphaned` |
| A `perm` only this route uses | `h:perm "<k>" is used by this route only` |

`<baseline>` is `the committed file`, or the git ref given with
`-baseline`. A routes file that doesn't exist at the baseline (a new
package) gives no warnings.

## 6. Commands

`go tool handlers <command>`. Exit status 0, 1 on diagnostics (errors, or
warnings under `-strict`), 2 on usage.

| Command | Flags | Does |
|---|---|---|
| `gen <package dir>` | `-out <dir>` (required), `-package <name>`, `-prefix <path>` (default `""`), `-check`, `-strict`, `-baseline <git ref>` | Checks the handler package (§5) and writes `<out>/zz_<package>.routes.json`. `-check` writes nothing, and fails with `<file> is missing` or `<file> is stale` |
| `openapi <spec>` | `-out`, `-package`, `-key-prefix <key>` (default none), `-check`, `-strict`, `-baseline` | Checks the spec (§7) and writes the routes file |
| `vet <package dirs or patterns>` | `-strict`, `-baseline`, `-hook` | Checks handler packages, and every committed `zz_*.routes.json` of the module with them: a package takes the prefix of the routes file whose `source` is its directory, and stands in for that file, so keys, permission keys and patterns are compared across packages without comparing a package with itself. Writes nothing |
| `lsp` | none | The language server (§15) on stdin and stdout |

- The baseline for removed keys is the routes file on disk before `gen`
  overwrites it; with `-baseline <ref>`, it is that file at the git ref (CI
  passes the base branch).
- `vet -hook` reads a Claude Code `PostToolUse` payload on stdin, checks the
  package of `tool_input.file_path` when it is a `.go` file inside the
  working directory, and, if it finds errors, prints
  `{"decision":"block","reason":"handlers vet found faults in the route directives:\n<diagnostics>"}`.
  It prints nothing otherwise and always exits 0.

## 7. The OpenAPI producer

### 7.1 What it reads

An OpenAPI 3.0.x document. The mount prefix is the path of `servers[0].url`
(`https://host/api/v1` and `/api/v1` give `/api/v1`; no `servers`, `""`).
Operations are `GET`, `POST`, `PUT`, `PATCH` and `DELETE`.

Path parameters map to Go as oapi-codegen maps them:

| Schema | `type` | `parse` |
|---|---|---|
| `string` (any `format`) | `string` | `string` |
| `integer` with `format: int32` | `int32` | `int32` |
| `integer`, other or no `format` | `int64` | `int64` |
| `boolean` | `bool` | `bool` |

Anything else on a path parameter, `x-go-type` included, is an error in
v0.1.

### 7.2 Errors

Messages are `<spec>: <location>: <message>`, the location as
`<METHOD> <path>` or a JSON pointer.

| Case | Message |
|---|---|
| Not 3.0.x | `openapi: "<v>" is not 3.0.x` |
| `servers[0].url` unusable | `servers[0].url: "<v>" is not a URL` · `servers[0].url: "<v>": the path must not end with "/"` · `servers[0].url: "<v>": the path must not hold a variable` |
| Another method | `<M> <p>: method <M> isn't supported` |
| No `operationId`, or a duplicate | `<M> <p>: no operationId` · `<M> <p>: operationId "<id>" also at <M> <p>` |
| An `operationId` that isn't a Go identifier | `<M> <p>: operationId "<id>" is not a Go identifier` |
| Two operations, one Go name; a reserved name | `<M> <p>: operationId "<id>" gives the Go name <Name>, also from <M> <p>` · `<M> <p>: <Name> is a name the generated package declares` |
| No security, own or top-level | `<M> <p>: no security; write security: [] for a public operation` |
| Optional security (an empty requirement beside others) | `<M> <p>: optional security isn't supported` |
| An unknown scheme | `<M> <p>: security names undeclared scheme "<s>"` |
| A scheme other than HTTP bearer or an API key in a header (A14) | `<M> <p>: scheme "<s>" is neither http bearer nor an API key in a header` · `<M> <p>: scheme "<s>": an API key goes in a header` |
| An API key on a session operation (A14) | `<M> <p>: x-auth: session takes no API key: a key reaches only a permission route` |
| (A18) An operation that lists an API key and a bearer scheme | `<M> <p>: security lists an API key and a session (HTTP bearer): a guard admits one kind of caller; give keys and sessions each their own document` |
| (A18) Operations of two kinds of caller in one document | `<M> <p>: security lists <an API key \| a session (HTTP bearer)>, but <M2> <p2> lists <the other>: a document serves one kind of caller; give keys and sessions each their own document` |
| A security requirement that names two schemes (A14) | `<M> <p>: a security requirement names more than one scheme (both would be needed); list each scheme as its own requirement` |
| An API key header named `Authorization` or `Cookie`, with no name, or two names in one operation (A14) | `<M> <p>: scheme "<s>": an API key can't use the <name> header, which a session uses` · `an API key header needs a name` · `API keys in two headers (<a> and <b>); a guard reads one` |
| An API key on an operation with `x-within` (A14) | `<M> <p>: x-within with an API key: a key can't prove a person was present; drop the key scheme from this operation` |
| `x-permission` or `x-auth` on a public operation | `<M> <p>: x-permission on a public operation` · `<M> <p>: x-auth on a public operation` |
| `x-auth` with `x-permission` | `<M> <p>: x-auth: session takes no x-permission` |
| `x-auth` other than `session` | `<M> <p>: x-auth must be session` |
| `x-permission`, `x-route-key` or `-key-prefix` not a key | `<M> <p>: x-permission "<v>" is not a key` · `<M> <p>: x-route-key "<v>" is not a key` · `-key-prefix "<v>" is not a key` |
| (A15) An import whose package doesn't load, is this routes package, or doesn't declare `<Name>` | `<M> <p>: x-permission <Name> from <path>: ` and §5.2's A15 message |
| Two operations, one key | `<M> <p>: key "<k>" also from operationId "<a>"` |
| An empty `x-label` | `<M> <p>: x-label is empty` |
| `x-max-body` | `<M> <p>: x-max-body must be a string, as "20MiB"` · `<M> <p>: x-max-body: "<v>" is not a size: write a positive whole number and B, KiB, MiB or GiB, as 20MiB` · `<M> <p>: x-max-body: "<v>" is larger than a body can be` · `<M> <p>: x-max-body on a GET route, which has no body` |
| An operation name equal to a label or permission variable | as §5.2 |
| (A7) `x-permission`: two texts; (A15) a retired form or a Go name with no `from` | `<M> <p>: ` and §5.2's messages, with `x-permission` for `h:perm`, `<import path>` for `<package>`, and `<M> <p>` in place of `<file>:<line>` |
| (A19) Two request fields, one Go name; a field with none; an operation named as a field's constant | `<M> <p>: fields "<a>" and "<b>" (at <M2> <p2>) both give the Go name <Name>: set x-go-name on one` · `<M> <p>: field "<n>" gives no Go name: set x-go-name on it` · `<M> <p>: <Name> is also the constant of field "<n>"` |
| An error response without the `Error` schema | `<M> <p>: response <code> doesn't use #/components/schemas/Error` (every `4XX`, `5XX` and `default` response with a JSON body) |
| `Error` missing or wrong | `components/schemas/Error: needs string properties code and message` |
| A path the mux can't route | `<M> <p>: path parameter "<n>" is not a Go identifier` · `<M> <p>: parameter {<n>} doesn't fill its segment` · `<M> <p>: parameter "<n>" sets allowReserved` |
| A path parameter's schema | `<M> <p>: path parameter "<n>": <schema> isn't supported` |

Warnings: removed keys and permissions, as §5.3, and
`<M> <p>: x-permission "<k>" is used by this operation only`.

Parameters declared on a path item apply to its operations, and `$ref`s
are resolved before any check. `openapi -check` fails as `gen -check` does.

### 7.3 Extensions

| Extension | On | Means |
|---|---|---|
| `x-route-key` | operation | The whole route key (no `-key-prefix`), pinned across an `operationId` rename |
| `x-permission` | operation | The permission's whole key; default the route key. As `perm`'s value (§4.2): `<key>`, (A7) `<key> <text>`, or (A15) `<Name> from <import path>`: an OpenAPI file has no imports, so it names the package by its whole import path (`PermOrdersRead from example.com/shop/internal/adminroutes`) |
| `x-auth: session` | operation | A signed-in session without a permission |
| `x-label` | operation, path parameter | The label text; default the operation's `summary`, else the `operationId` made readable; a parameter's name made readable |
| `x-within` | operation | (A11) As `within`'s value (`5m`): how fresh the proof must be; not on a public operation |
| `x-max-body` | operation | The route's own body limit, a string with `body`'s syntax (`20MiB`); replaces `WithMaxBody` |
| `x-go-name` | parameter, body property | (A19) The field's Go name after `Field`, `Header` or `Cookie`; oapi-codegen reads it too |

`x-go-type` and `x-go-type-import` are oapi-codegen's and pass through,
except on path parameters (§7.1).

### 7.4 Routes it writes

- Key: `x-route-key`, else the `operationId` split at case changes (a run of
  capitals is one word: `getUserID` → `get_user_id`) and at `-` and `_`,
  lower-cased and joined with `_`, then prefixed with `<key-prefix>.` when
  given.
- Auth: `security: []` is `public`; a bearer requirement is the route's
  permission (`x-permission` or the key), at `Verified`; with
  `x-auth: session`, `session`.
- (A18) Callers: a document serves one kind of caller. Its operations'
  schemes all name HTTP bearer (`callers: sessions`) or all name an API
  key in a header (`callers: keys`); a document with only public
  operations is `sessions`. One operation that lists both kinds, or two
  operations of different kinds, is an error (§7.2), so the routes package's
  `Mount` can ask for the one kind of guard (§10.3).
- Name: the `operationId` with its first letter upper-cased.
- (A19) Fields: each name that a request sends a value under, once for the
  document: path, query, header and cookie parameters, and the properties of
  every body, JSON or form. A nested property's path has a dot
  (`device.id`), an array's elements are under the array's name, a property
  that is `readOnly` isn't sent, and a schema that holds itself stops there.
- Pattern: the path, with `{param}` kept; `operation` is the `operationId`;
  `source` is the spec's path.

## 8. `routes/v1`

The domain file both producers write: shape `schema/routes.v1.json`, rules
`internal/routesv1/rules.md` (part of this contract), conformance files
`testdata/routes/`. Producers check every file they write with
`routesv1.Check` and fail rather than write one it refuses.

Go names, resolved by the producer:

| Name | Rule |
|---|---|
| Route `name` | The handler method's name; on the API, the `operationId` with its first letter upper-cased |
| Route `var` | `L10n` + name |
| Parameter `go` | The handler's parameter name; on the API, the wildcard's name |
| Parameter `var` | `L10n` + route name + parameter `go` with its first letter upper-cased |
| Permission `var` | `Perm` + the key split at `.`, `_` and `-`, each part's first letter upper-cased (`priceLists.items` → `PermPriceListsItems`) |
| `type`, `import`, `alias` | The parameter's type as the generated package spells it (`shop.OrderID`), its package's import path (`""` for predeclared types) and the qualifier it is imported as. Aliases are the package's name, numbered on a collision (`shop2`), and never a name under which the generated file imports its own packages (`handlers`, `http`, `strconv`, `url`, `access`, `auth`, `openapi`, `openapi3`) |
| `parse` | `text` for a text type; else the underlying type: `string`, `bool`, `int`, `int8` … `int64`, `uint`, `uint8` … `uint64` |
| Permission `from` | (A7) Retired in v0.9.0 (A15, breaking; A17's `from: "-"` with it): `permissions` lists only what the file's package declares, each with `key`, `var`, `text` and `level`; a route imports a permission declared elsewhere with `permissionGo` |
| Parameter `from` | (A9) Optional: the key of a GET route of the same file without parameters, never the parameter's own route. A route's `entity` is no longer written |
| `maxBody` | Optional integer of bytes (at least 1, absent on a `GET` route), from `//h:body` or `x-max-body` |
| `withinSeconds` | (A11) Optional integer from 1 to 86400 (not on a public route), from `//h:within` or `x-within` |
| `package.path` | (A15) Optional: the routes package's import path, so the routes generator can match a route's `permissionGo` to the routes file that declares it. Both producers write it |
| Route `permissionGo` | (A15) In place of `permission`, for `//h:perm <Name> from <package>` and `x-permission: <Name> from <import path>`: `import` (the package's path), `alias` (as for a parameter's) and `name` (the exported variable) |
| Permission `alias` | (A7) Retired with `from` (A15) |
| `source` | The handler package's directory, or the spec's path, relative to the module root |
| `callers` | (A18) On `surface: json` only, and required there: `sessions` or `keys`, the one kind of caller the API's guard admits. A `keys` document has no `session` route and no `withinSeconds`. `routesv1.Check` refuses it on `html`, missing on `json`, or any other value |
| `fields` | (A19) Optional, on `surface: json` only: the names that requests send values under, each with `path` and `var` |
| Field `var` | (A19) `Field` (path, query, body), `Header` or `Cookie`, then the name's words, each with its first letter upper-cased, or `x-go-name`; a nested property's names are joined with `_` (`device.id` → `FieldDevice_Id`, beside `deviceId` → `FieldDeviceId`) |

## 9. Generators

In `github.com/epistemer/handlers`'s `genx.meta.yaml`. No parameters.

| Generator | Needs | Writes |
|---|---|---|
| `routes` | `routes/v1` | `<dir>/zz_<package>_routes.go` per routes file (§10). (A15) A route's `Permission` is its permission's variable: the routes package's own, or `permissionGo`'s (`apiroutes.PermOrdersRead`, `shop.CancelOrders`). A `permissionGo` naming another routes file of the run is checked against it: `routes: <dir>: <key> imports <Name> from its own routes package: name the permission by its key` · `routes: <dir>: <key> imports <Name> from <dir b>, which declares no such permission`. Routes packages that import permissions from each other in a circle stop it with `routes: <dirs> imports a permission from a routes package that imports one back from it: declare the permissions they share in one of them, or in business code` |
| `labels` | `routes/v1` | emits `labels/v1`: `<dir>/zz_<package>.labels.json` (§13) |
| `permissions` | `routes/v1` | `<dir>/zz_<package>_permissions.go` per routes file that declares a permission. A key declared in two routes files stops it with `permission "<k>" is in <dir a> and <dir b>; declare it in one and import it from there by its variable`; `vet` says the same at the second, as `...; declare it in one and import it from there with "h:perm Perm<Key> from <package>"`, and checks every committed route that imports a permission from a vetted package: `h:perm <Name> from <package> in <dir>: <dir b> declares no permission <Name>` |

## 10. Generated Go

### 10.1 Every routes package

```go
// Code generated by handlers; DO NOT EDIT.
package adminroutes

const Prefix = "/admin"

// Routes is the package's route table, in declaration order.
var Routes = []handlers.Route{ /* one per route */ }

func ByKey(key string) (handlers.Route, bool)

// One URL builder per route, named as the route, taking its parameters in
// order: a link to the route at Prefix + the path with each parameter
// written in (A4).
func Category(id int64) handlers.Link // URL() "/admin/categories/42"
```

URL builders write strings with `handlers.Segment` (a `{name...}`
parameter with `handlers.Rest`), integers and booleans with `strconv`, and
a text type with `handlers.Text`.

Generated code names parameters `p0`, `p1`, … and imports every package
under an explicit alias, so no parameter or type name can shadow what it
uses. `Routes` is the table `Register` and `Mount` read: an app must not
change it.

### 10.2 Admin pages (`surface: html`)

```go
type Handler interface {
	Category(w http.ResponseWriter, r *http.Request, id int64) error
	// one method per route, as the handler declares it
}

// Register registers every route on mux (§12). It panics when a route
// isn't public and g is nil, or when g refuses a route.
func Register(mux *http.ServeMux, h Handler, g handlers.Guard, opts ...handlers.Option)
```

### 10.3 The API (`surface: json`)

```go
// Mount registers the API's routes on mux through the router it passes to
// register, which hands it to oapi-codegen's HandlerWithOptions. When
// register returns, Mount panics if a route of the table wasn't registered.
// (A18) g admits the one kind of caller the document's security lists:
// handlers.SessionGuard for callers: sessions (authguard), handlers.KeyGuard
// for callers: keys (keyguard). Mounting the other kind doesn't compile.
func Mount(mux *http.ServeMux, g handlers.<SessionGuard|KeyGuard>, spec *openapi3.T, register func(rt *openapi.Router), opts ...handlers.Option)
```

(A19) The package has a constant for each field of the document, so a refusal
that names a field can't name one that isn't there:

```go
const (
	FieldDevice_Id       openapi.Field = "device.id"
	FieldPhone           openapi.Field = "phone"
	HeaderIdempotencyKey openapi.Field = "Idempotency-Key"
)
```

Admin pages (§10.2) keep `handlers.Guard`: a page is only ever a
session's.

### 10.4 Permissions

```go
// Code generated by handlers; DO NOT EDIT.
package adminroutes

var (
	PermCategoriesManage = access.Permission("categories.manage", "Manage categories")
	PermOrdersRefund     = access.Permission("orders.refund", "Refund orders", auth.Unverified)
)
```

## 11. Runtime API

### 11.1 Routes

```go
package handlers // import "github.com/epistemer/handlers"

type Surface uint8

const (
	HTML Surface = iota + 1
	JSON
)

type Auth uint8

const (
	Public Auth = iota + 1
	Session
	Permission
)

func (s Surface) String() string // "html", "json"
func (a Auth) String() string    // "public", "session", "permission"

type Route struct {
	Key        string
	Method     string    // GET, POST, PUT, PATCH, DELETE
	Prefix     string    // the package's mount prefix
	Pattern    string    // the path as declared, without the prefix
	Surface    Surface
	Auth       Auth
	Permission Perm      // (A15) the permission itself when Auth is Permission; nil otherwise
	Label      i18n.TKer // route.<key>
	View       bool
	Searchable bool
	Entity     string    // a route key, or "". (A9) Removed
	MaxBody    int64     // bytes; 0: the registration's limit
	Within     time.Duration // (A11) how recent the proof must be, auth.Within; 0: any
	Operation  string    // the operationId on the JSON surface
	Params     []Param
}

type Param struct {
	Name  string    // the wildcard's name
	Rest  bool      // {name...}
	Label i18n.TKer // route_param.<key>.<name>
	Kind  ParamKind // (A9) KindString, KindBool, KindInt, KindUint, KindText
	Bits  int       // (A9) for KindInt and KindUint
	From  string    // (A9) the source's route key, or ""
	Canon func(string) (string, error) // (A9) KindText only, generated
}

// From returns the route of the request ctx belongs to.
func From(ctx context.Context) (Route, bool)
func WithRoute(ctx context.Context, rt Route) context.Context

// Link is a route's URL, as a builder makes it (A4, ADR 0005). Comparable.
type Link struct{ /* unexported: the route in the table, the address */ }

func (l Link) URL() string    // Prefix + the path, and a query when With added one
func (l Link) String() string // URL()
func (l Link) Method() string // the route's method; "" for the zero Link
func (l Link) Route() Route   // a copy, Params included; the zero Route for the zero Link
func (l Link) With(q url.Values) Link // q as its query, replacing any, before a fragment; a q that encodes to nothing removes it

// Gate adapts a guard's check (Guard.Admit) to ui's actions gate: a Link,
// a *Link or a type embedding one asks admit about its route; any other
// link, and the zero Link, has no route to ask about, and is admitted.
// Gate(nil) panics.
func Gate(admit func(Route) bool) func(interface{ URL() string }) bool
```

`Link` satisfies ui's `ui.Link`, `interface{ URL() string }`, with neither
module importing the other. The gate decides what a page shows, never
what is allowed: the route's guard runs on every request.

### 11.2 Guards, options and errors

```go
type Guard interface {
	// Prepare is called once per route that isn't public, at registration;
	// an error makes registration panic.
	Prepare(rt Route) error
	// Check admits a request to a route that isn't public, or returns the
	// error to answer with. (A13) Mount passes it a request it owns and uses
	// afterwards, so Check may replace *r with a copy whose context carries
	// what the handler needs (authguard's API key).
	Check(r *http.Request, rt Route) error
	// Admit returns a check for many routes, with the request's session
	// read once (§14). A request without a session, or without a
	// permission, gets a check that refuses those routes; the error is for
	// a failure to read the session or the permissions.
	Admit(r *http.Request) (func(Route) bool, error)
}

type Option func(*options)

func WithErrors(w ErrorWriter) Option                            // default WriteText (HTML), WriteJSON (JSON)
func WithMaxBody(n int64) Option                                 // default 1 MiB; 0 means no limit
func WithMiddleware(mw ...func(http.Handler) http.Handler) Option // after the guard, before binding

type ErrorWriter func(w http.ResponseWriter, r *http.Request, err error)

func WriteText(w http.ResponseWriter, r *http.Request, err error) // text/plain: errors.T in the request's locale
func WriteJSON(w http.ResponseWriter, r *http.Request, err error) // {"code": key, "message": text}
func Status(err error) int                                        // §12.3

var (
	ErrBadParam       = errors.Key1[i18n.TKer]("errors.handlers.bad_param", "%s is not valid", errors.Invalid)
	ErrNotFound       = errors.Key("errors.handlers.not_found", "not found", errors.NotFound)
	ErrTooLarge       = errors.Key("errors.handlers.too_large", "the request is too large", errors.Invalid)
	ErrInvalidRequest = errors.Key("errors.handlers.invalid_request", "the request is not valid", errors.Invalid)
	ErrInvalidField   = errors.Key1[string]("errors.handlers.invalid_field", "the request is not valid at %s", errors.Invalid)
	ErrPanic          = errors.Key("errors.handlers.panic", "the server failed to answer", errors.Internal) // A7
)

// Panic is a recovered panic (A7), ErrPanic's cause.
type Panic struct {
	Value any    // what was panicked
	Stack []byte // runtime/debug.Stack() where it was recovered
}

func (p *Panic) Error() string // "panic: <Value>"
```

- `ErrBadParam`'s argument is the parameter's label, which errors renders
  in the request's locale.
- `ErrInvalidField`'s is the failing parameter's name or the body's JSON
  pointer, never a value. `ErrInvalidRequest` is for a failure without a
  location, such as malformed JSON.
- `WriteText` and `WriteJSON` are the defaults; `WriteJSON` is also the
  hook for code outside a route.

(A18) A guard admits one kind of caller and says which:

```go
type Sessions struct{}
type Keys struct{}

// SessionGuard admits sessions and never an API key: authguard.
type SessionGuard interface {
	Guard
	Callers() Sessions
}

// KeyGuard admits API keys and never a session: keyguard.
type KeyGuard interface {
	Guard
	Callers() Keys
}
```

A type has one `Callers` method, so no guard is both.

### 11.3 For generated code

```go
type Mount struct{ /* unexported */ }

func NewMount(mux *http.ServeMux, routes []Route, g Guard, opts ...Option) *Mount
func (m *Mount) Handle(i int, h func(w http.ResponseWriter, r *http.Request) error)
// HandleHTTP registers routes[i] like Handle, with h as the handler and validate (if not
// nil) run after the middleware: the API's step 5. h writes its own response.
func (m *Mount) HandleHTTP(i int, h http.Handler, validate func(*http.Request) error)
// Writer returns the error writer the options chose.
func (m *Mount) Writer() ErrorWriter
func (m *Mount) Done() // registers the catch-all; panics if a route wasn't handled

func ParamString(r *http.Request, p Param) string
func ParamInt(r *http.Request, p Param, bits int) (int64, error)
func ParamUint(r *http.Request, p Param, bits int) (uint64, error)
func ParamBool(r *http.Request, p Param) (bool, error)
func ParamText(r *http.Request, p Param, v encoding.TextUnmarshaler) error

func Segment(s string) string             // url.PathEscape
func Rest(s string) string                // each segment escaped, slashes kept
func Text(v encoding.TextMarshaler) string // panics if MarshalText fails

func NewLink(rt *Route, url string) Link   // the link a builder returns (A4)
```

Apps don't call these; they are exported because the generated package
does.

### 11.4 `authguard`

```go
package authguard // import "github.com/epistemer/handlers/authguard"

// New returns a SessionGuard over auth: session routes need a verified
// session (a.Check), permission routes a.Check with ac.Can of the declared
// permission. Prepare refuses a permission that isn't declared:
// `authguard: route "<key>": permission "<p>" isn't declared`.
// (A11) A route with a Within window also needs a proof made no longer ago
// (auth.Within): an older one is auth.ErrStale.
func New(a *auth.Auth, ac Permissions, opts ...Option) handlers.SessionGuard

// (A14, A18) Permissions is the store that says who holds a permission:
// auth/access's *Access, or auth/accesspg's Pooled.
type Permissions interface {
	Can(p *access.Perm) auth.Requirement
}

type Option func(*guard) // (A18) none at present
```

Refusals are auth's errors (`ErrNoSession` 401; `ErrNotVerified`,
`ErrStale`, `ErrForbidden` 403) and reach the route's error writer.

`Admit` reads the session once (`auth.From`), and checks each distinct
permission (and window, A11) at most once per call with
`a.Check(ctx, ac.Can(p), …)`. A route with a window that the session's proof
is too old for isn't admitted, so ui's actions can hide it or ask for the
proof; the route's own `Check` answers `auth.ErrStale`.

(A18) authguard admits sessions only. An API key header is ignored: the
request is judged by its session, so a key with no session is
`ErrNoSession`. A13's `WithAPIKeys`, `KeyOption`, `KeyLimit`, `KeyClient`,
`KeyClock`, `KeyFrom`, `ErrTooManyKeys`, `ErrKeyUnavailable`,
`ErrBothCredentials` and `ErrNeedsPerson` are gone; keys are `keyguard`'s
(§11.9).

### 11.5 `openapi`

```go
package openapi // import "github.com/epistemer/handlers/openapi"

// (A19) Field is a name that a request of the API sends a value under, as its
// document declares it. The generated routes package has a constant for each.
type Field string

// Router implements oapi-codegen's ServeMux interface.
type Router struct{ /* unexported */ }

// Mount calls register with a Router over mux, then panics if a route of
// routes wasn't registered. It panics on a nil mux, spec or register.
func Mount(mux *http.ServeMux, routes []handlers.Route, g handlers.Guard, spec *openapi3.T, register func(*Router), opts ...handlers.Option)

func (r *Router) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request))
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request)

// RequestError and WriteError are oapi-codegen's error hooks: they write
// through the error writer of Mount's options. RequestError writes
// ErrTooLarge for a body over the limit, else ErrInvalidRequest, and logs
// the cause with slog at debug level; WriteError writes the handler's error.
func (r *Router) RequestError(w http.ResponseWriter, req *http.Request, err error)
func (r *Router) WriteError(w http.ResponseWriter, req *http.Request, err error)
```

- `HandleFunc` registers `<prefix>/` as `<prefix>/{$}`, and panics, as
  `handlers/openapi: <pattern>: <reason>`, on a pattern without a route, a
  path the spec doesn't have, or an operation missing from its path item.
- Validation finds the operation from the route, never from the spec's
  `servers`, and leaves authentication to the guard.

### 11.6 `handlerstest`

```go
package handlerstest // import "github.com/epistemer/handlers/handlerstest"

// Guard is a fake: a session when Session is true, and the permissions in
// Granted. Prepare accepts every route; Check refuses with ErrNoSession or
// ErrForbidden, and (A11) ErrStale on a route whose Within is shorter than
// ProofAge.
type Guard struct {
	Session  bool
	Granted  map[handlers.Perm]bool // (A15) keyed by the route's permission value
	ProofAge time.Duration // (A11) how long ago the last proof was
}

var (
	ErrNoSession = errors.Key("errors.handlerstest.no_session", "no session", errors.Unauthenticated)
	ErrForbidden = errors.Key("errors.handlerstest.forbidden", "forbidden", errors.Forbidden)
	ErrStale     = errors.Key("errors.handlerstest.stale", "the last proof is too old", errors.Forbidden) // (A11)
)

// Perm returns a handlers.Perm with key, for tests without auth (A15). Each
// call returns a different value: keep it in a variable.
func Perm(key string) handlers.Perm

// AssertPublic fails t unless the public routes of routes are exactly keys.
func AssertPublic(t testing.TB, routes []handlers.Route, keys ...string)

// (A18) SessionGuard and KeyGuard make any guard, the fake included, the
// kind a generated API Mount asks for.
type SessionGuard struct{ handlers.Guard } // Callers() handlers.Sessions
type KeyGuard struct{ handlers.Guard }     // Callers() handlers.Keys
```

### 11.7 Search

```go
type Table struct{ /* unexported */ }

func NewTable(routes ...[]Route) *Table // panics on a key in two tables
func (t *Table) ByKey(key string) (Route, bool)
func (t *Table) Routes() []Route

type Query struct {
	Text  string           // matched, ignoring case, against the text in the request's locale and the source text
	Only  func(Route) bool // optional, e.g. searchable pages
	Limit int              // 0 means no limit
}

type Hit struct {
	Route Route
	Text  string // the label in the request's locale
	Link  Link   // (A9) the route's link when it has no parameters, else the zero Link
}

// (A9) Link is the route with this key, its parameters parsed from
// v as the binder parses them: ErrNotFound, or ErrBadParam with the label.
func (t *Table) Link(key string, v url.Values) (Link, error)

func (t *Table) Search(r *http.Request, g Guard, tr *i18n.Translator, q Query) ([]Hit, error)
```

### 11.8 `middleware` (A7)

```go
package middleware // import "github.com/epistemer/handlers/middleware"

// Recover recovers a panic in next as registration does (§12.1, step 0),
// writing ErrPanic with ew.
func Recover(ew handlers.ErrorWriter) func(http.Handler) http.Handler

func HTMX(r *http.Request) bool    // HX-Request: true
func Boosted(r *http.Request) bool // HX-Boosted: true

// Redirect: with htmx, 204 and HX-Redirect; without, 303 See Other.
// Another site's address (not one leading slash; a scheme, a host, a
// backslash or a control character) returns ErrNotLocal, writing nothing.
// A nil to panics.
func Redirect(w http.ResponseWriter, r *http.Request, to interface{ URL() string }) error

var ErrNotLocal = errors.Key("errors.handlers.not_local", "the address isn't this site's", errors.Invalid)

// ErrorPage logs err as WriteText does, then calls page with
// handlers.Status(err); page writes the whole answer. An error from page
// is logged; if nothing was written, err is written as WriteText writes
// it (not logged again); else the connection is aborted.
func ErrorPage(page func(w http.ResponseWriter, r *http.Request, status int, err error) error) handlers.ErrorWriter

const (
	LevelInfo    = "info"
	LevelSuccess = "success"
	LevelWarning = "warning"
	LevelError   = "error"
)

type Flash struct{ /* unexported */ }
type FlashOption func(*flashOptions)

func NewFlash(opts ...FlashOption) *Flash
func FlashName(name string) FlashOption // the cookie's base name; default "flash"
func FlashInsecure() FlashOption        // no Secure and no __Host- prefix

func (f *Flash) Middleware(next http.Handler) http.Handler
func (f *Flash) Add(ctx context.Context, level string, msg i18n.Ter, args ...any)
func (f *Flash) Messages(ctx context.Context) iter.Seq2[string, i18n.Ter]
```

- **Recovery** is on in every `Register` and `Mount` (§12.1, step 0);
  `Recover` is for the app's own handlers.
- **`Add`** panics on another level (`middleware: unknown flash level
  "<l>"`), and outside `f.Middleware` (`middleware: Flash.Add outside its
  Middleware`). A `msg` that is an `i18n.Ker` and not an `error` travels as
  its key and args and renders in the locale of the request that shows
  it; an `error` or another `Ter` is rendered when added, in the request's
  locale. Args kept as they are: `string`, `bool`, integers, `float32`,
  `float64`, and keys (rendered in the reader's locale); others are
  rendered when added (a `Ter` in the request's locale, the rest with
  `fmt.Sprint`).
- **neozp D9.** Delivering a flash clears its cookie on the GET that shows
  it. That isn't a change of state under D9: the server removes a one-shot
  cookie it set for this very navigation (neozp D10, 2026-11-30, the D9
  audit's H1).
- **`Messages`** returns the messages that came with the request, oldest
  first, any number of times; nothing outside `f.Middleware`, nothing to a
  `HEAD` or an htmx request that isn't boosted, and none added during this
  request.
- **Delivery.** When the final header is written (1xx ignored, a `Flush`
  counts, never after a hijack; or when the handler returns without
  writing): the messages are delivered by a `text/html` response (the
  content type set, else sniffed from the first write as `net/http` does)
  with a status below 300 or from 400 to 599, to a request that received
  them; a
  status of 500 or more drops what this request added; `Set-Cookie` is
  written only when delivered messages are removed or messages were added
  (appended to those the request arrived with).
- **The cookie**: `__Host-<name>`, `Secure`, `HttpOnly`, `SameSite=Lax`,
  `Path=/`, `Max-Age=300`; with `FlashInsecure`, `<name>` without
  `Secure`. Base64url JSON, unsigned. A cookie over 4 KiB is ignored
  undecoded; a malformed cookie, an unknown level or argument is dropped
  (debug log); past 3 KiB written, the oldest messages are dropped (warn
  log). Argument kinds are kept (a defined integer type stays an integer);
  errors are tested before keys. The wrapped `ResponseWriter` has `Unwrap`,
  `Flush` and `Hijack`.
- Wrap the HTML surfaces with `f.Middleware`, not the API or static files.
- ui shows flashes through its own interface of these two methods (neozp
  D4); `*Flash` satisfies it structurally.

### 11.9 `keyguard` (A18)

```go
package keyguard // import "github.com/epistemer/handlers/keyguard"

// Permissions says whether a key's owner holds a permission now: nil, a
// refusal (auth.ErrForbidden or another of auth's), or any other error,
// which the guard answers as ErrUnavailable and never as allowed. The app
// answers from the owner's own record (a script's rights, a
// supplier's grants), never from the groups people sign in with.
type Permissions interface {
	Check(ctx context.Context, owner auth.UserID, p *access.Perm) error
}

// New returns a KeyGuard for the key in header (as X-API-Key; not
// Authorization or Cookie). It panics on a nil store or permissions, a bad
// header, or an invalid option.
func New(keys *apikey.Store, perms Permissions, header string, opts ...Option) handlers.KeyGuard

type Option func(*guard)

func Limit(n int, per time.Duration) Option // wrong keys per client: 10 a minute; n <= 0: no limit
func Client(f func(*http.Request) string) Option // who a request is: RemoteAddr's host
func Clock(now func() time.Time) Option          // tests

// KeyFrom is the key a request was admitted with, in the handler's context.
func KeyFrom(ctx context.Context) (apikey.Key, bool)

var (
	ErrNoKey       // 401: a permission route with no key
	ErrTooManyKeys // 429: a client sent too many wrong keys
	ErrUnavailable // 503: the key store or the permissions couldn't answer
)
```

`Prepare` accepts public routes and permission routes of the JSON surface
with a declared permission and no `Within` window, and refuses the rest, so
a session route, a page or a fresh-proof route can't be mounted on it:
`keyguard: route "<key>" is a session route: …`, `… is a page: …`,
`… asks for a fresh proof: …`.

A request to a permission route:

1. Without the header: `ErrNoKey` (401). A session's cookie or bearer token
   is not read.
2. `keys.Verify`: a wrong, unknown or revoked key, a blank one or the header
   twice is `apikey.ErrInvalid` (401); a store that can't answer is
   `ErrUnavailable` (503), which a client retries. A client that sent
   `Limit` wrong keys within the window is `ErrTooManyKeys` (429) before its
   next key is looked at; the limit counts `ErrInvalid` only.
3. The key is unrevoked, its scopes grant the route's permission, which
   isn't scoped to a kind, and `perms.Check` says its owner holds it now;
   else `auth.ErrForbidden` (403).
4. `keys.Used`, after the request is admitted; its failure is logged.
5. The key is in the handler's context (`KeyFrom`): `Check` replaces `*r`
   with a copy whose context carries it (§11.2).

`Admit` admits public routes, and a permission route when the request's
key may use it, reading the key once; it counts no try and records no use.

`keyguardtest.Run(t, keyguardtest.Store{…})` is the test every
`Permissions` passes: the held permission allowed; a permission not held,
an undeclared handle of the same key, an owner who holds nothing and no
owner refused; with `Unavailable`, an outage is an error that is no
refusal; with `Revoke`, the same store refuses afterwards (no cached
answer). It takes over the draft A16 (pull request 49), which tested one store's two
methods.

## 12. Behaviour

### 12.1 The chain

Every registered route answers in this order:

0. (A7) A panic below — the body limit, the guard, the middleware,
   validation, binding, the handler, the catch-all — is recovered. It is
   logged once at error level (`handlers: panic`, with `route`, `panic` and
   `stack`; `middleware.Recover` logs `method` and `path` for `route`);
   `http.ErrAbortHandler` is panicked again. A flush or a hijack counts as
   started. If nothing was
   written, `ErrPanic.Wrap(&Panic{…})` goes to the error writer (the
   default writers don't log `ErrPanic` again); if the response had
   started, the connection is aborted (`panic(http.ErrAbortHandler)`). A
   panic in the error writer is logged and, with nothing written,
   `WriteText` answers; otherwise, or if that panics, the connection is
   aborted. Before the error writer or `WriteText` answers, the headers are
   put back as they were before the route ran: an outer middleware's stay,
   the handler's go.
1. If `Route.MaxBody > 0`, the body is limited to it; else if the registration's `maxBody > 0` (`WithMaxBody`), to that; else not at all.
2. The route goes into the context (`From`).
3. The guard checks it, unless it is public.
4. `WithMiddleware`'s middleware runs.
5. On the API, kin-openapi validates the request against the operation: path
   and query parameters, and a JSON body, which it reads and puts back for
   the handler; a multipart body isn't read. A failure with a location is
   `ErrInvalidField`, one without (malformed JSON, a wrong content type) is
   `ErrInvalidRequest`, and a body over the limit is `ErrTooLarge`.
6. Parameters are bound; a bad one is `ErrBadParam` (admin) or, through
   `RequestError`, `ErrInvalidRequest` (API; step 5 has already checked
   them, so this is rare).
7. The handler runs; its error goes to the error writer.

### 12.2 Fail closed

- `Register` and `Mount` panic on a nil mux or handler, when a route isn't
  public and the guard is nil, and when `Guard.Prepare` refuses a route.
- Both panic if a route of the table wasn't registered (`Register` through
  `Mount.Done`; `openapi.Mount` when `register` returns).
- An unknown `Surface` or `Auth` value panics wherever it is met.

### 12.3 Statuses

`Status(err)` is 413 when `errors.Is(err, ErrTooLarge)` or `errors.As`
finds an `*http.MaxBytesError`, else `errors.KindOf(err).Status()`. The
writers log an error whose status is 500 or more with `log/slog`'s default
logger, which an app can replace. People never see `Error()` text.

### 12.4 Not found

Under a prefix, `Done` registers `<prefix>/` on the mux: an unknown path
there, or a known path with another method, is `ErrNotFound` (404, no
`Allow`, so a caller learns nothing about routes it can't use), through the
package's error writer. A package without a prefix registers no catch-all
and leaves the mux's own answers, `405` with `Allow` included: give a
package a prefix to keep them in its format. One package per prefix: a
second panics in `ServeMux`. `HEAD` reaches a `GET` route, as `ServeMux`
does.

### 12.5 Patterns

A route registers `<METHOD> <prefix><path>`. The path `/` registers
`<prefix>/{$}`, so it doesn't match the subtree.

## 13. Labels and permissions

### 13.1 Labels

The `labels` generator writes, per routes file, a `labels/v1` file with
producer `handlers`, the routes package, and:

| Key | Text | `var` | `path` |
|---|---|---|---|
| `route.<key>` | the route's text | route `var` | `route.<key>` |
| `route_param.<key>.<param>` | the parameter's label | parameter `var` | `route_param.<key>.<param>` |

No `meta`.

### 13.2 Permissions

`access.Permission(<key>, <text>[, auth.Unverified])` per permission the
routes file declares: the key `permission.<key>` in i18n, registered by
auth. A permission's text is (A7) the text its routes give after the key;
else its route's text when one route of the declaring package uses it;
else its key made readable. (A15) Routes that import it from another
package don't count, and get nothing generated.

### 13.3 Readable text

A name made readable: split at `.`, `_`, `-` and changes from lower to upper
case (a run of capitals is one word), each word's first letter upper-cased,
joined with spaces: `categories.profile` → `Categories Profile`,
`orderID` → `Order ID`.

### 13.4 Permanence

Route keys, permission keys and parameter names are permanent: translations
and grants are stored under them. §5.3's warning names each removal.

## 14. Search

`Table.Search` calls `g.Admit(r)` once (only public routes without a
guard), then one `tr.Search` in the request's locale over the prefix
`route.`. An entry whose text or source text contains `q.Text` (ignoring
case), whose route is in the table, passes `q.Only` and is admitted becomes
a hit, in key order, up to `q.Limit`; an empty `q.Text` matches every
entry. `Search` returns `Admit`'s error. (A9) A hit for a route without
parameters carries its link, `Prefix` + `Pattern`, which goes to the
table's route; any other hit's `Link` is the zero `Link`.

(A9) `Table.Link(key, v)` writes the route's parameters from `v` as its
builder writes them, after parsing each by its kind as the binder does:
`strconv` for `KindBool`, `KindInt` and `KindUint` at `Bits`, and `Canon`
for `KindText`; a value is then escaped with `Segment`, or `Rest` for a
rest parameter. A missing, repeated, empty or unparsable value is
`ErrBadParam` with the label, and so is a rest value that starts or ends
with `/` or has an empty segment. An unknown key is `ErrNotFound`. It
consults no guard. Its link equals a builder's in `URL()` and `Route()`,
but not with `==`: it points at the table's copy of the route.

## 15. Tools for editors and agents

- `handlers lsp`: full document sync; diagnostics from the syntax pass on
  open and change and from both passes on save; completion of directive
  names (`body` included), values (the four `body` units included) and
  parameter names; hover (`body` shows the byte count, as `20MiB = 20 971 520 bytes`);
  definition for `from`'s key (A9; for `entity` before). It negotiates UTF-8 positions when the client
  offers them, else UTF-16. Its directive pass has vet's context (A15: how many
  committed routes of other packages import each of its permissions), read when a file of a handler package is opened or saved
  (v0.5.2); it is advisory, and `vet`, the hook and `gen` are the checks.
- `dev/vscode`: the VS Code extension, a client of `handlers lsp`, with the
  TextMate grammar for directives.
- `dev/claude-plugin`: a Claude Code plugin with the `vet -hook` hook and,
  from M6.2, the `handlers` skill; `.claude-plugin/marketplace.json` lists
  it as `handlers@epistemer-handlers`.
- `dev/gemini-extension`: a Gemini CLI extension with the same hook.

## 16. Not in v0.1

Breadcrumbs and menus; API keys; query and body parameters for admin
handlers; OpenAPI 3.1; `x-go-type` and other schemas on path parameters;
a permission declared outside handlers; generated request validators; a
client SDK pipeline; a language server in the Claude Code plugin.

## 17. Amendments

- **A1** (2026-11-18, M3, Claude): `Mount.HandleHTTP` and `Mount.Writer`, plumbing for §11.5; apps don't call them.
- **A2** (2026-11-18, M3, Claude): §3.3's example calls oapi-codegen's `GetSpec`, which replaces the deprecated `GetSwagger` in v2.8.
- **A3** (2026-11-18, M6, Claude), clarifications found by the API review: a `-key-prefix` that isn't a key is a usage error (`handlers openapi: -key-prefix "<v>" is not a key`, exit 2), not a spec diagnostic; `authguard`'s `Admit` checks lazily, so its error is always nil and a failure to read a permission is logged once and refuses; a routes package with no routes registers no catch-all, since its table carries no prefix.
- **A4** (2026-11-22, for v0.2.0, accepted by epistemer with the defaults of H1–H4): URL builders return `handlers.Link` (`URL`, `Method`, `Route`, `With`, `String`), and `handlers.Gate` adapts a guard's `Admit` check to ui's actions gate. Breaking. The design is [ADR 0005](adr/0005-builders-return-a-link.md); §10.1 and §11.1 state it.
- **A5** (2026-11-22, for v0.3.0, accepted by epistemer: H6 decided as replace, H5 and H7–H9 on their defaults): a route can set its own body limit with `//h:body <size>` or `x-max-body: <size>` (`^[1-9][0-9]*(B|KiB|MiB|GiB)$`, fitting in `int64`, absent on `GET`), carried in `routes/v1` `maxBody` and `Route.MaxBody`, replacing `WithMaxBody`'s limit for that route. The design is [ADR 0006](adr/0006-route-body-limit.md); §4.2, §5.2, §7.2, §7.3, §8, §11.1, §12.1 and §15 state it.
- **A6** (2026-11-24, Claude, a clarification; Confab's F4, downgraded to low by epistemer): `handlers gen` still refuses a handler package that doesn't type-check, but when the cause is a link to a builder its routes package doesn't have yet, or an import of a routes package that doesn't exist yet, the message names it and says to generate first (§5.1, §5.2). A routes package is the `-out` directory, or a package holding a `zz_*.routes.json`. `vet` and the language server give the first message too.
- **A7** (2026-11-24, for v0.4.0, locked by epistemer with the defaults of N1–N11; neozp D4 and D6, Confab's F16, F21, F22 and F25): `handlers/middleware` (recovery for the app's own handlers, `Redirect`, `HTMX`, `Boosted`, `ErrorPage`, `Flash`), recovery on by default in `Register` and `Mount` with `ErrPanic` and `Panic`, a permission's text after its key, and a permission taken from another routes package with `from <package>`. The design and its questions N1–N11 are [ADR 0007](adr/0007-request-lifecycle.md); §1, §2, §4.2, §5.2, §7.2, §7.3, §8, §9, §11.2, §11.8, §12.1, §13.2 and §16 state it.
- **A8** (2026-11-24, v0.4.0, Claude, clarifications found while building A7): recovery puts the headers back as they were before the route ran, rather than clearing them (§12.1); `h:perm: write "h:perm <key> from <package>"` quotes the actual key; `ErrorPage`'s fallback is plain text as `WriteText` writes it; the flash holds a status set before an unsniffed body and decides on the first non-empty write, ignores empty writes, rewrites a cookie it couldn't fully read, drops a message too large on its own before older ones, and yields messages that aren't keys; `vet` takes a vetted package's routes package name from its committed routes file, else `<package>routes`.
- **A9** (2026-11-28, for v0.5.0, locked by epistemer with the defaults of P1–P3, P9, P11 and A9.1–A9.4; neozp H5 and ADR 0002, Confab's F13): a parameter's source, `//h:param <name> from <key>`, replacing `//h:entity`; `Param.Kind`, `Bits`, `From` and `Canon`; `Table.Link` from values; `Hit.Link`; `search` and `view` on GET only. [ADR 0008](adr/0008-param-sources.md), questions P1–P3, P9, P11 and A9.1–A9.4.
- **A10** (2026-11-29, v0.5.1, Claude, a clarification found by [review 0011](reviews/0011-a7-build.md)): A8's "rewrites a cookie it couldn't fully read" is withdrawn. It broke N6, which §11.8 states: `Set-Cookie` is written only when delivered messages are removed or messages were added, so that a slow fragment can't write back a stale copy, and on a GET it changed state (neozp D9). What the flash can't read is still dropped, and it leaves the cookie whenever a delivery or an add writes the cookie anyway.
- **A11** (2026-12-02, for v0.6.0, decided by epistemer on 2026-12-02, neozp D13; Confab's F52): a route can ask for a fresh proof: `//h:within <duration>` (or `x-within` on the API), carried in `routes/v1` `withinSeconds` and `Route.Within`, checked by `vet` (a window of 1s to 24h in whole seconds; not on a public route). `authguard` turns it into `auth.Within` (A13); `handlerstest.Guard` fakes it with `ProofAge` and `ErrStale`. The design is [ADR 0009](adr/0009-fresh-proof-and-not-yet-links.md). The route's window, not the permission's: routes sharing a permission may differ.
- **A12** (2026-12-02, for v0.6.0, decided by epistemer on 2026-12-02, neozp D13; Confab's F37, recurred in every part of I3): `handlers gen` no longer refuses a link to a builder of the package it is about to write, or an import of that package before it exists, which A6 made an error. `gen` writes only the route table, and the builders come after it from the routes generator, so it cannot check the link itself: `vet`, which runs after generation, and the compiler are the check. Every other type error still stops `gen`. Changes A6's refusal; `vet` and the language server keep A6's messages. See ADR 0009.
- **A13** (2026-12-02, for v0.6.0, decided by epistemer on 2026-12-02, neozp D13; Confab's F56, auth's A33 and `auth/apikey`): `authguard.New` takes options; `WithAPIKeys(keys, header, …)` admits a key on a permission route of the JSON surface (verify, scope and owner, never a session route, a page or a route with a window), `KeyFrom`, a per-client limit on wrong keys, `ErrTooManyKeys`, `ErrKeyUnavailable`, `ErrNeedsPerson`; `Guard.Check` may replace `*r` (§11.2). `authguard` requires auth v0.5.0 and `auth/apikey` v0.1.0. The window of A11 becomes `auth.Within` in the same module.
- **A14** (2026-12-19, for authguard v0.7.0, Claude, under neozp D19 and epistemer's standing rule to take the default; asked for by an app whose groups are in `auth/accesspg`): `authguard.New` takes a `Permissions` interface, `Can` and `Check(ctx, id, p)`, in place of `*access.Access`, which satisfies it, so existing calls compile unchanged. `auth/accesspg`'s `Pooled` (auth A48) satisfies it too. A key is judged as `apikey.Key.Can` judges it (unrevoked, `Key.Grants(p)`, not a scoped permission, the owner holds it) through `Permissions.Check`; `authguard` requires `auth/apikey` v0.2.0. A typed nil `*access.Access` still panics. `handlers openapi` accepts a security scheme of `type: apiKey, in: header` beside HTTP bearer, since that is what `WithAPIKeys` reads; an API key in a query or a cookie, any other scheme, and an API key on an `x-auth: session` operation are errors. The old message `scheme "<s>" isn't http bearer` becomes `scheme "<s>" is neither http bearer nor an API key in a header`.
- **A15** (2026-12-16, for v0.9.0 (was v0.8.0 until v0.8.0 shipped A17 on 2026-12-20), decided by epistemer on 2026-12-16): the route table carries the permission itself, not its key. `Route.Permission` is a `handlers.Perm` (`Key() string`), which `*access.Perm` implements, so the root module still doesn't require auth; the routes template writes the generated variable (`PermOrdersManage`), or the variable of a permission declared elsewhere: another routes package's (`apiroutes.PermOrdersRead`) or one business code declares (`shop.CancelOrders`). Importing a permission has one form, `//h:perm <Name> from <package>` (`x-permission: <Name> from <import path>`): an exported `*access.Perm` of a package the handler's file imports, checked by `gen`, `vet` and the language server, so a missing one fails the build of the routes (§4.2). **Breaking:** A7's `<key> from <package>` is retired, with an error that gives the line to write instead; `routes/v1` permissions lose `from` and `alias`, and gain `package.path` and a route's `permissionGo` (`import`, `alias`, `name`); routes packages that import permissions from each other in a circle are an error of the routes generator (they would import each other). `Mount` panics when a route's `Auth` and `Permission` disagree; `authguard` checks the `*access.Perm` by identity and refuses any other value; `handlerstest.Guard.Granted` is keyed by the value, with `handlerstest.Perm` for tests. Every handler still gets its own permission by default, and `perm` and `auth` only change that default: share one, opt out, or use one declared elsewhere. The design is [ADR 0010](adr/0010-typed-route-permissions.md).
- **A17** (2026-12-20, for v0.8.0, Claude, under neozp D19; found by an app built on neozp): `//h:perm <key> from -` and `x-permission: <key> from -`, a permission declared by Go code outside every routes package, so a routes package whose permissions a business package also declares stopped panicking at start with `access: permission "<k>" declared twice`. **Retired in v0.9.0 by A15** (epistemer, 2026-12-16: "Use one form"): the route imports the business package's variable, `//h:perm PermOrdersRead from <package>`, and the generator declares nothing for it; `from -` fails with that line.
- **A18** (2026-12-20, for v0.9.0, decided by epistemer on 2026-12-20: "one guard per caller kind"; so that programs that call with a key never reach the permissions staff hold through groups): **Breaking.** A guard admits one kind of caller and says which, `Callers() handlers.Sessions` or `Callers() handlers.Keys` (`handlers.SessionGuard`, `handlers.KeyGuard`, §11.2). `authguard.New` returns a `SessionGuard` and admits sessions only; its `Permissions` is `Can` alone, and A13's API-key half (`WithAPIKeys`, its options, `KeyFrom` and its errors) moves to a new module, `handlers/keyguard` (§11.9), whose `Permissions` is the owner's own record (`Check`) and whose `Prepare` refuses session routes, pages and fresh-proof windows. `keyguard/keyguardtest` takes over A16's draft shared store test. `handlers openapi` decides a document's callers from its operations' schemes and refuses a document that mixes them (§7.2, §7.4); `routes/v1` carries it as `callers`, required on `json` (§8); the generated `Mount` asks for a `SessionGuard` or a `KeyGuard`, so a document that lists keys can't be mounted on authguard and the reverse doesn't compile (§10.3). This settles A14's open point: the spec's security list now decides which guard serves a route, at build time. Pages keep `handlers.Guard`. `handlerstest.SessionGuard` and `KeyGuard` wrap any guard for tests.
- **A19** (2026-12-25, for v0.10.0, Claude: a field of a request is named by a constant, never by a string written by hand): `handlers openapi` writes `fields` in `routes/v1`, and the routes package has a constant of the new type `openapi.Field` for each: `Field…`, `Header…`, `Cookie…` (§7.4, §8, §10.3). A code names a field of a refusal by its constant, so one that the document drops or renames stops the build. A document whose field names give one Go name twice is refused until one has `x-go-name`. `cmd/v0.10.0` writes the fields, the root module's `routes` generator the constants, and `openapi/v0.10.0` has their type: raise all three together. With the root alone left behind there are no constants; with `openapi` left behind the generated file doesn't compile.
