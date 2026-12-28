# Status log

Newest first. Every working session adds an entry: what landed, the decisions
taken for you, what's next, and what's waiting on you.

## 2026-12-27 - The names of request fields, from their review (A19)

- **Found by the review of A19 (#67),** each proved with a failing case, then
  fixed. None was released:
  - a property that is a `$ref` took its Go name from the schema's `x-go-name`,
    which names the schema's type: two addresses in one body were one name, and
    the document was refused;
  - a parameter of a path was named beside the operation's own that replaces it;
  - a nested property without a Go name got a constant that ends in an underscore.
- **The release plan was wrong too:** it named `cmd` and `openapi`, and the
  constants are written by the root module's `routes` generator. An app that
  raised those two would have had no constant at all.
- **How they got in:** the walk reads each schema where its reference leads, and
  kin-openapi gives the schema's extensions there as if they were the property's.
  `checkOpenAPIPathParams` knew the rule on parameters already, and the new code
  didn't ask it. The empty name was looked for after the parent's was joined on.
- **Why nothing caught them:** the golden document had one property of each named
  schema, none with an `x-go-name`, and no parameter that is replaced. The case
  without a name was a parameter, which has no parent. The release plan was
  written from the diff's `go.mod` files, and none of them changes.
- **Now:** `testdata/openapi/fields` has two properties of one named schema and
  two replaced parameters, and four error cases say one line for one fault.
- **Also from the review:** `x-go-name` that isn't text, and a field with no name,
  are reported; a schema that only answers have names nothing inside `allOf`.
- **Next:** `v0.10.0` is tagged. `openapi` and `cmd` require it now and get their
  tags `v0.10.0`; `authguard` and `keyguard` have no change and stay.

## 2026-12-25 - A constant for each request field of an API (A19)

- Why: an app names a field by hand where its API refuses a value, and nothing says when the document hasn't it.
- **Landed:** `handlers openapi` writes the document's request fields into
  `routes/v1`, and the routes package has a constant for each, of
  `openapi.Field`.
- **Decided for you:** one constant for a name in the whole document, not one
  an operation, since a refusal is often written where several operations
  meet. Headers have their own prefix, since a document can have
  `Idempotency-Key` and, in a body, `idempotencyKey`. A nested name is
  joined with an underscore, since it can have `device.id` and `deviceId`.
  The first draft joined them without one, and a try on an app's own
  document showed that.
- **Next:** release `v0.10.0`, then `openapi/v0.10.0` and `cmd/v0.10.0`, which
  require it, once another model has read it.

## 2026-12-23 - The skill names keyguard v0.1.1

- The skill's two lines on releases said `keyguard/v0.1.0`, and its limiter
  line didn't say what v0.1.1 changed. An app on v0.1.1 failed neozp's
  `tools/agents/check` with the newest copy of the skill. Both
  copies and the dev plugin's now name v0.1.1 and say that a key still
  being checked when a minute ends stays counted, and a wrong one then counts
  in the new minute.
- **Postmortem.** keyguard v0.1.1 was tagged on 2026-12-21 with its
  changelog entry and not the skill's line. `tools/agents/check -release
  <tag>` refuses that, but this repository's CI only gained its `Skills`
  job (PR 43) on 2026-12-22, so nothing ran it on the tag, and the person
  tagging didn't run it by hand. Every tag since runs it in CI.

## 2026-12-22 — The toy shop's admin pages on ui

- `examples/shop/internal/admin` was one file of `html/template` strings and
  row structs filled by hand. It declares tables over models' generated
  columns, forms and actions now, and ui renders them. `TestAdminHasNoHTML`
  fails on an element or `html/template` in the package, and
  `TestTemplGenerated` on a stale templ file.
- **Postmortem.** How it got in: the shop came with M5.1, before ui had
  tables and forms, to show routes and guards with no other dependency, and
  nobody went back to it when ui could do it. The README and the skill called
  it "a complete app", so apps took its pages as the pattern too. Why nothing
  caught it: its tests check routes, guards and errors, not how a page is
  written, and no review asked what the example teaches.
- Also there: the shop moved to genx v0.3.0, models v0.7.0 (whose enum labels
  read "Paid", not "paid") and Go 1.27, which ui needs. CI's Go 1.26 jobs let
  the go command fetch 1.27 for the shop alone.
- The store answers models' generated `Listings` in memory, so the tables are
  declared as over PostgreSQL. `internal/shop/listing.go` says not to copy it.
- **Neon's review** ([#60](https://github.com/epistemer/handlers/pull/60)), six
  points fixed: the search test looked at the whole page, whose navigation
  links the same pages, so it passed with no results; a 401 page showed an
  empty app and a way to a page that refuses too, and offers the sign-in now;
  an expired sign-in starts over; a server error while signing in reaches the
  error page and the log; the store refuses the queries the generated SQL
  would; and CI lets only the shop's module fetch a newer Go. The search test
  was written when the page had no navigation: a test of a part of a page
  should cut that part out first.
- **Its second look**, two points fixed: a fault while nobody is signed in
  showed the empty app too, since the first fix looked at the answer's status
  and not at whether there is a session; and a toast that can't be drawn left
  its header on the plain answer, which htmx then threw away. The third, an API
  answer as HTML, can't happen, and `TestAPISurface` sends what it named, a
  made-up bearer and a forged cookie, to auth wired as `main.go` wires it.
- It uses ui v0.12.0: `components.Form` for its forms, and `Table.Serve` for
  its two lists in place of a function of the shop's own that did the same.

## 2026-12-22 — No Arabic written in the repository

- **Asked by you:** no Arabic letter in the code, and the English written
  beside one goes with it (2026-12-22).
- **Landed:** six lines in two tests. `internal/testtext` makes text in Arabic
  letters from another text, verbs kept, and the tests' translations come from
  it: the 404's from `ErrNotFound`'s own text.
- **How it got in:** each test that needed text in another script wrote some
  by hand, and nothing looked for it. neozp's `tools/agents/check` has that
  check now.
- No change to the exported API.

## 2026-12-21 — Neon review of the released review fixes (#56)

- **Bug in keyguard v0.1.0, fixed for v0.1.1:** at a new window the limiter
  made a fresh record, so a second burst of keys in flight went in beside the
  first, and the first one's wrong keys were counted against a record nothing
  read. The record stays now and only its start and count reset; `forget`
  keeps a client with keys in flight; a wrong key that finishes after its
  window ended starts the next one; the try is settled by a `defer`, so a
  panic under `Verify` doesn't leave it counted.
  - How it got in: the fix for the previous review added `pending` to a
    record that was replaced on rollover. Why nothing caught it: the review
    fix was merged and tagged without its own review, and no test held keys
    in flight across a window. The limiter's tests now do, directly.
- **A test that passed without its fix:** the authguard mismatch test called
  `Check` with the request from outside `Load`, which has no session. It
  calls it inside now (checked by mutation).
- Follow-ups, not changed: valid concurrent calls from one address are still
  bounded at twice the wrong-key limit; `Admit` looks only at wrong keys
  already counted; an unknown `Auth` with a permission is an error where
  §12.2 says panic.

## 2026-12-21 — Neon review of A18 (PR 50), checked by Claude

- Fixed, each with a test (checked by mutation except the burst one):
  - **`ErrBothCredentials` was dropped.** A request with a session and a key
    was judged as the key's while the handler saw the session's user (A13's
    rule). `Check` refuses it (400) and `Admit` answers false.
  - **`KeyFrom`'s context value wasn't tied to the guard**, so one keyguard's
    admitted key answered for another's `Admit`. It carries the guard now.
  - **The limiter counted keys being looked at as wrong keys**, so a client
    with more concurrent valid calls than the limit from one address got
    429s, and a slow lookup could give back a try of the next window. A
    wrong key counts when it is found wrong, in the window that took it; keys
    in flight are bounded at twice the limit (`burst`). The test of 19
    concurrent valid keys can't prove the bound by itself, since the calls
    may not overlap.
- Judged by design, not changed: `Admit` counts no try (documented): it
  answers whether links show, and the wrong-key limit belongs to `Check`.
- Follow-ups: the header name of a spec's apiKey scheme isn't compared with
  the guard's; `genx` gives HTML packages the plain `Guard`; `Prepare`
  accepts a kind-scoped permission that `can` always refuses; `Admit`
  doesn't memoize per permission; a public-only document is `sessions`;
  `Used` is called synchronously; `forget` runs once per quarter window.

## 2026-12-21 — Neon review of A15 (PR 42), checked by Claude

- Fixed here, each with a test that fails without it (checked): the guard
  now refuses what `Mount` panics on (a permission on a session or public
  route, none on a permission route) in `Prepare`, `Check` and `Admit`, since
  `Table.Search` reaches `Admit` without `Mount`; and `undeclared` no longer
  calls `Key` on a typed nil of another `Perm` type.
- Follow-ups, not blocking, left on the backlog: `handlerstest.Guard` should
  enforce the same invariant and refuse an unhashable `Perm`; a blank import
  shadowed by a same-named import is bound to the first (`resolvePermImport`);
  `vet` and `lsp` skip the own-routes-package check (gen still stops it); a
  relative `x-permission` import path (`../x`) must be refused; `crossVet`
  has no cycle check (genx does); a routes file without `package.path` is
  skipped by the cross checks; `openapi` loads packages once per operation.
- Judged not a finding: a default-verified route importing an `unverified`
  permission is admitted at the permission's own level. The Go declaration
  decides the level, as in A17; the route's directive can't say otherwise.

## 2026-12-20 — A18: one guard per kind of caller

- **Decided by epistemer** (2026-12-20, "I agree with option 1"): each kind
  of caller has its own guard, so an API key never goes through the
  dashboard's guard and its staff groups.
- **Landed** (pull request, stacked on v0.9.0's A15): `handlers.SessionGuard`
  and `handlers.KeyGuard`; `authguard` admits sessions only; the new
  `keyguard` module admits API keys only, judged by the owner's own record;
  `keyguardtest` in place of the draft A16 (pull request 49, closed);
  `handlers openapi` refuses a document that mixes kinds, and the generated
  `Mount` asks for the matching kind of guard, so the spec's security list
  is enforced when the app builds (A14's open point, settled).
- **Decided for you (defaults):** pages keep `handlers.Guard` (a page is
  only ever a session's); a document of public operations only is
  `sessions`; `keyguard` refuses `Authorization` and `Cookie` as its header
  and answers a permission route with no key `ErrNoKey` (401); the
  `handlerstest` wrappers take any guard.
- **Release:** with A15 as v0.9.0: root `v0.9.0`, then `authguard/v0.9.0`,
  `openapi/v0.9.0`, `cmd/v0.9.0` and `keyguard/v0.1.0`.
- **Review:** waiting for the other model family.
  The A15 review's two guard fixes (refuse what `Mount` panics on, no `Key`
  call on a typed nil) are applied to `keyguard` too, with the same tests.
- **Waiting on epistemer:** nothing.

## 2026-12-20 — A15 moves to v0.9.0, and retires A17's `from -`

- **What happened:** v0.8.0 shipped A17 (`<key> from -`) while A15, which
  replaces every string-key `from` with the typed import, was in review.
  A15 is now v0.9.0.
- **Decided for you (defaults), on your 2026-12-16 "Use one form":** `from -`
  is retired with the other string-key forms. The case it fixed, a
  permission business code declares, is A15's `//h:perm <Name> from
  <package>`: the route carries the business package's own `*access.Perm`
  and the `permissions` generator declares nothing for it, so the start-up
  panic A17 fixed can't come back (the toy shop's `CancelOrders from shop`
  is that shape, linked into one binary). `from -` fails with
  `write "h:perm PermOrdersRead from <package>", with the package that
  declares it`; v0.8.0's two `from -` gen tests became one retirement test.
- **Next:** the cross-model review, then v0.9.0 and the nested modules'
  bump. An app moves its `from -` lines to the typed import when it takes
  v0.9.0.
- **Waiting on you:** nothing.

## 2026-12-20 — A17: a permission declared outside the routes packages

- **The bug (found by an app with staff pages over permissions its business
  packages declare):** `access.Permission` panics on a key
  declared twice, and the `permissions` generator declared every key a
  routes package names. A routes package that names `staff.manage` while
  `staff` declares it as well panicked at start. Dropping the generator
  would lose typed permissions for the routes that have no business
  declaration.
- **How it got in:** A7's `from <package>` covered a permission shared
  between two routes packages, and the design (ADR 0001) assumed the routes
  packages are where permissions are declared. No example or test had a
  package that declares a permission and a route that uses it, which is how
  every real app that has a business layer is shaped.
- **Why nothing caught it:** the shop example and the golden tests declare
  every permission in a routes package; a duplicate shows only when both Go
  packages are linked into one binary, which no test of the generators does.
- **Fix:** `from -` (additive, neozp D19). Tested at the directive, in the
  routes file (gen), in the generator, and `vet`; the generator test fails
  without the jq change (checked). Not checked: a `from -` route whose level
  disagrees with the Go declaration; the guard judges by the declaration.
- Next: release v0.8.0.

## 2026-12-20 — A14 review fixes

- **Review (Gemini 4 Neon (High), 44,736 tokens):** no
  finding admitted a request the old guard refused. Where the spec could say
  more than the guard enforces, the generator now refuses:
  a security requirement naming two schemes (AND in OpenAPI, "either" in
  authguard); a key header named `Authorization` or `Cookie`, empty, or two
  different names in one operation; an API key on an `x-within` operation
  (authguard always answers a key there with `ErrNeedsPerson`).
  `authguard.New` panics on a typed nil of any store (a `*Pooled`, a map),
  not only `*access.Access`. `api_key_header` now compares the generated
  route, and every new refusal has a fixture; with each check removed its
  fixture fails (checked for the two-scheme rule and the typed nil).
- **Postmortem:** A14 widened what the generator accepts (bearer, then bearer
  or key) one scheme at a time, and each check looked at a scheme alone, so
  nothing asked what a spec made of several; the typed-nil guard was written
  for the one store that existed and not for the interface that replaced it.
  The test for the key header read the exit code and the absence of one
  message, so it passed for any output.
- **Not changed (API design, yours):** a permission route admits a key or a
  session whatever schemes its spec lists, so the spec's list documents and
  does not restrict; and `Permissions` has both `Can` (sessions) and `Check`
  (keys), which an implementer can let disagree. Both are for you before
  v1.0.0.
- **Waiting on you:** the two points above.

## 2026-12-19 — A14: authguard over any permission store

- **Asked for by:** an app whose groups live in PostgreSQL through
  `auth/accesspg`: authguard took only `auth/access`'s own `*Access`, so its
  routes and API keys couldn't use it.
- **Landed** (pull request, not merged): `authguard.Permissions`, the
  interface `New` now takes; a key's check goes through its `Check`.
  auth's pull request adds `accesspg`'s `Pooled`, which satisfies it.
- **Decided for you (defaults):** an interface in `authguard`, not in
  `auth/access`, so no auth root release is needed; the key rule of
  `apikey.Key.Can` is applied here over the interface rather than changing
  `Key.Can`'s signature; `*access.Access` keeps working with no change.
- **Review:** waiting for the other model family.
- **Also:** `handlers openapi` refused every scheme but HTTP bearer, so a
  spec couldn't say its keys go in `X-API-Key` as `WithAPIKeys` reads them.
  It now accepts `type: apiKey, in: header`; an API key elsewhere or on a
  session operation is an error, with fixtures for each message.
- **Release:** `authguard/v0.7.0` and `cmd/v0.7.0` once merged.
- **Waiting on epistemer:** nothing.

## 2026-12-16 — v0.9.0 (in review; was v0.7.0, then v0.8.0, until those shipped A14 and A17): one way to import a permission

- **Asked by you:** importing a permission has one form,
  `//h:perm <Name> from <package>`, where `<package>` is any Go package the
  handler's file imports (a routes package or business code) and `<Name>` its
  exported permission variable, so a missing one fails the build; drop the
  string-key `<key> from <package>` and the bare `<package>.<Name>` forms as a
  breaking change in v0.9.0.
- **Landed** (same pull request): the parser, `gen`, `vet`, the language
  server, `openapi`, the `routes/v1` schema and rules, the routes and
  permissions generators, the docs, the skill and the extension notes, and
  the toy shop (`PermOrdersRead from apiroutes`, `CancelOrders from shop`).
  `routes/v1` permissions lose `from` and `alias`. The retired forms fail with
  the line to write instead.
- **Decided for you (defaults):** `x-permission` names the package by its
  whole import path (a spec has no imports); a routes package whose Go isn't
  generated yet is checked from its committed routes file; importing from
  the handler's own routes package, or with `h:auth unverified`, is an error;
  a blank import names the package by its own name, for a file whose only
  use of it is the permission; `vet` on a package fails when it drops a
  permission other committed routes import; the single-use warning counts
  imports by variable; the baseline check doesn't count the old `from`
  entries as orphaned grants; `WithRoutesPackage` (vet's guess at the routes
  package's name) is gone, since nothing names a routes package by name now.
- **Next:** the cross-model review, then the tags.
- **Waiting on you:** the review on your computer, then the tags.

## 2026-12-16 — v0.9.0 (in review): the route table carries the permission

- **Asked by you:** handlers that each get their own typed permission by
  default, with directives only to share one, opt out, or import one already
  declared; the typed permission gates its route, hides links to it, is
  searchable at run time and is usable anywhere in app code. Everything but
  the typed value in the route table and the import of a permission declared
  in Go was already there.
- **Landed** (pull request, not merged): A15,
  [ADR 0010](adr/0010-typed-route-permissions.md). `Route.Permission` is a
  `handlers.Perm`; the routes generator writes the variable;
  `//h:perm <package>.<Name>`; `routes/v1` `package.path`, `permissionGo` and
  `alias`; `Mount`, `authguard` and `handlerstest` take the value.
- **Decided for you (defaults):** an interface in the root so it keeps no
  auth dependency; the Go form's qualifier is an import of the handler's file,
  as in Go code; the Go form isn't allowed in `x-permission` or with
  `unverified` (the declaration sets the level); key sharing and `from` stay;
  routes packages that take from each other in a circle are an error;
  `handlerstest.Perm` returns a fresh value per call.
- **Next:** a cross-model review; then v0.8.0 and the nested modules'
  requires (T1.3).
- **Waiting on you:** the review on your computer, then the tags.

## 2026-12-16: project skills for Claude and Gemini (docs and CI only)

- **Asked by you:** "Add skills to the repos" (2026-12-16): the neozp skills
  lived only in `~/.claude/skills` on one computer, so cloud sessions and agy
  never loaded them.
- **Landed:** `.claude/skills/handlers/SKILL.md`, brought up to this repository's
  current release, plus neozp's design rules (`.claude/skills/neozp/`,
  vendored from epistemer/neozp); identical copies in `.agents/skills/` for
  agy and in `dev/claude-plugin/skills/handlers/`; `AGENTS.md` with a
  Skills section, which `CLAUDE.md` and `GEMINI.md` import; a `Skills` CI
  job running neozp's `tools/agents/check` (copies identical, the skill
  changed with the API, release tags listed) and comparing the plugin copy.
- **Next:** update the skill in the same pull request as any public API
  change.

## 2026-12-11 — the VS Code extension 0.2.0: no crash loop, `from` highlighted

- **Asked by you:** the extension "keeps on crashing", and the middle
  keywords (`from`) should be highlighted as keywords.
- **Why it crashed:** every logged failure (four windows, Dec 6–10, all on
  one app) was `go: no such tool "handlers"`. 0.1.0 ran `go tool handlers lsp` in
  the first workspace folder whatever file was open, and activated on every
  Go file, so a module without the tool (this repository's root, for one) failed
  five times and gave up with errors. Never a panic in the server.
- **Landed:** 0.2.0 resolves the server per Go file, in the agent hooks'
  order: `go tool handlers lsp` in the file's own module (nearest `go.mod`)
  when it declares the tool, else `handlers` on PATH, else off, with one line
  in the handlers output channel and no pop-up. It starts on the first Go
  file whose module can run it, looks again when a `go.mod` changes, doesn't
  restart in a loop, and an explicit `handlers.command` still runs as
  written. Tests: the resolver (nested module, no tool, PATH, explicit
  setting, no module) and, in VS Code, a test on default settings that the
  extension stays off without errors where the module has no tool (the old
  test always overrode the command, which is why CI stayed green).
- **Highlighting:** the repository's grammar already scoped `from` and
  `label`; the installed 0.1.0 (2026-11-20) predated them. The grammar now
  also keeps them on a line still being typed (`//h:param id from`), leaves
  `from` inside a label's text as text, uses one scope per keyword
  (`keyword.other.h-directive.from`, `.label`), and marks text after
  `//h:perm <key> from <package>` as invalid, as the engine refuses it. Tests
  tokenise real lines with VS Code's own Go grammar (vendored, MIT) and
  vscode-textmate; against the old grammar four of them fail.
- **Found while testing it:** the first `go tool -n handlers` after an
  upgrade builds the tool; cold, that took 35 s in Confab, over the first
  draft's 30 s timeout, which would have turned the extension silently off.
  The probe now waits up to 3 minutes and logs that it is looking; only `no
  such tool` is cached as a miss, while a timeout or another go error is
  logged with go's message and tried again on the next file. A second run
  configuration opens `examples/shop` on default settings and checks the
  server starts by itself and reports an unsaved fault; the suite clears the
  setting its other test writes, which the test instance otherwise keeps.
  17 tests pass in VS Code 1.150.0; `VSCODE_TEST_PATH` runs them in an
  installed VS Code instead of downloading one.
- **Reviewed:** not by the other model family, as ownership.md asks: every
  Gemini tier was out of quota for about 70 hours (Neon XHigh, Hydrogen Low
  and Neon Low were tried). Claude reviewed it against the same checklist and
  fixed what that found: a module's miss was probed again on every file it
  opened, and a server that stopped stayed marked as running.
- **Decided for you:** nothing of the API; `handlers.command` keeps its name,
  type and default.
- **Installed:** 0.2.0 into your VS Code; the old `handlers-0.1.0.vsix` build
  in `dev/vscode` was removed (build output, never committed).
- **Waiting on you:** reload VS Code's window (Developer: Reload Window) to
  load 0.2.0.

## 2026-12-02 — v0.6.0: a fresh-proof window, links that aren't errors yet, API keys

- **Asked by you:** neozp D13 (2026-12-02): Confab's F52, F37 and the handlers
  half of F56, each as its default.
- **Landed:**
  - A11: `//h:within <duration>` and `x-within`, `routes/v1` `withinSeconds`,
    `Route.Within`, checked by `vet` and the language server;
    `handlerstest.Guard` fakes it. [ADR 0009](adr/0009-fresh-proof-and-not-yet-links.md).
  - A12: `handlers gen` doesn't refuse a link to a builder it is about to write.
    The decision said "generate, then fail if the package still doesn't
    type-check"; `gen` writes only the table (the builders come after it from
    the routes generator), so it can't re-check, and `vet`, which runs after
    generation, is the check. Said in the ADR.
  - A13: `authguard.WithAPIKeys` (verify, scope and the owner's permission, a
    wrong-key limit, `KeyFrom`, never a session route, a page or a route with
    a window), and `auth.Within` in `authguard`; `Guard.Check` may replace
    `*r`. The option takes the header, not the `access.Access` the sketch
    named: `New` already has it.
- **Reviewed** by Gemini 4 Carbon (High), diff only, in a scratch folder
  ([0013](reviews/0013-within-and-not-yet.md)): bundled compiler errors are
  classified line by line, an unresolved parameter type is reported,
  `x-within` on a path or the document is an error, `Mount` and the fake
  guard refuse a window they can't honour. The `authguard` diff (A13) was
  reviewed too ([0014](reviews/0014-api-keys-guard.md)).
- **Waiting on epistemer:** nothing.

## 2026-12-01 — v0.5.3: the nested modules require the root v0.5.2

- **Landed:** `cmd`, `authguard` and `openapi` require the root at v0.5.2,
  as #30 did for v0.5.0; `examples/shop` and the two test apps pin it too.
  Found by the advisor review of neozp's 2026-12-01 session: a standalone
  `go install …/cmd/handlers@v0.5.2` had built against root v0.5.0.
- **Tags:** `authguard/v0.5.3`, `openapi/v0.5.3` and `cmd/v0.5.3`. The root
  stays at v0.5.2 (it didn't change).
- **Waiting on epistemer:** nothing.

## 2026-12-01 — v0.5.2: the language server gets vet's context (C1)

- **Landed:** `handlers lsp` runs the syntax pass with the routes package's
  name and the committed taking-routes counts, as `vet` does (review 0011,
  C1). Read on open and save, cached per directory, dropped when the last
  file of the directory closes; skipped for a package with no `//h:`.
  Tests count the reads with no sleeps: [review 0012](reviews/0012-lsp-context.md).
- **Reviewed by:** Gemini 4 Carbon (Medium), about 55k tokens (Argon wasn't
  among agy's models today). Answered in the review file.
- **Tags:** `v0.5.2` and `cmd/v0.5.2`; `authguard` and `openapi` stay at
  v0.5.0.
- **Waiting on epistemer:** nothing.

## 2026-12-01 — v0.5.1 released

- **Tags:** `v0.5.1` and `cmd/v0.5.1` on #33's merge (787fd66). `authguard`
  and `openapi` are unchanged and stay at v0.5.0.
- **CI:** #33 passed on every job after one re-run of an ubuntu job whose
  `go build` couldn't download v0.5.0 from proxy.golang.org (a stream error).
- **Skill:** current for v0.5.1, D10 and D11, in both copies.
- **Waiting on epistemer:** nothing.

## 2026-11-30 — neozp D10–D12 (docs only)

- **Decided by epistemer:** H6 dropped, with no method override (D11, which
  closes Confab's F18 through ui's contract). The D9 audit's H1 isn't a
  change of state (D10): `Flash` stays as it is. R3 gives
  `handlers/middleware` six backlog items (D12).
- **Landed:** interface.md's `Flash` notes D10, and the roadmap's backlog
  gains item 8 and the H6 answer. No code and no release.
- **Waiting on you:** nothing.

## 2026-11-29 — v0.5.1: v0.4.0's open review (0011), and the Windows flake

The board item open since v0.4.0, "Gemini review of v0.4.0's fix commits
and of #26", is done ([review 0011](reviews/0011-a7-build.md), #33).

- **Who reviewed what.** Claude reviewed #26 in full on main. That is the
  cross-family review, since Gemini 3.8 Flash wrote #26 and had reviewed it
  itself. It includes `openapi.go`'s `x-permission` path, which only its
  author had read in full. Gemini 4 Argon (Medium) reviewed Claude's
  `afba5ce` and `4c9e8ac` and this release's commits, about 54k tokens,
  then checked the fixes and Claude's answers, about 69k more. Five of its
  points changed the code. Gemini 3.8 Flash (High) reviewed the last fix,
  `84dbd4f`, using about 307k tokens for a 7 KB diff, and three of its five
  findings refined it.
- **Quota.** A first Argon (High) run, on all of #26, spent about 51k tokens
  and stopped with no output when Gemini's quota ran out. Every Gemini
  model shares that quota, and all were out for about 54 minutes. In that
  time GPT-OSS 120B (Medium) reviewed the same diffs as a stand-in, about
  32k tokens, and all 11 of its findings were wrong.
- **Security of #26 holds.** Every taken permission that can't be resolved
  stops the `permissions` generator and `vet`, with the same messages. That
  includes an `unverified` mismatch in either direction, the one that would
  loosen a route among them. `authguard` still refuses an undeclared
  permission at startup.
- **Fixed in the flash.** It no longer rewrites a cookie it couldn't fully
  read on a response that delivers nothing and adds nothing (A10). That
  rewrite was Claude's own A8 fix of 2026-11-24, and it broke N6: a slow
  fragment could write back a stale copy. It was also a `Set-Cookie` on a
  plain GET (neozp D9). An add dropped as too large no longer counts as an
  add, either.
- **Fixed elsewhere.** Recovery restores a fresh copy of the headers each
  time. The single-use warning counts only routes that take the permission
  from this routes package, once a committed routes file names it. Before
  a package's first `gen`, `vet` names its routes package `<package>routes`
  for the own-package check, as A8 says, and counts routes that take the
  key from any package, since `gen`'s `-out` may name it otherwise.
- **Fixed: the Windows flake.** `TestTypePassOnSaveAndStaleDrop` waited 5 s
  for the real type pass. On a cold build cache, loading `net/http` took
  24.4 s, against 0.34 s warm: with an empty `GOCACHE` the test fails on
  Linux too. Its stale check also passed without ever seeing a stale
  result. Now a gate stands in for the type pass and decides when each
  pass ends, and the test expects exactly the publishes a correct server
  makes. Exit cancels a pass in flight and its `go list`. One real pass
  stays, in `TestTypePassRunsTypes`, which waits up to three minutes. Under
  the cold cache the gated tests take 0.01 s, and 50 runs under `-race`
  take 1.6 s.

**Decided for you:**
- A10 withdraws the part of A8 that rewrote unreadable cookies. It revises
  Hydrogen's #25 finding "clear a malformed cookie": a cookie that is all
  unreadable now stays until an add replaces it or it expires.
- Review 0011's C3 and C5, Argon's G3, and Flash's two false errors in H3
  (before a package's first `gen` only) are kept, each with its reason in
  the review.
- C1, the language server's missing context, is a board follow-up: the
  editor can warn `h:perm "<k>" is used by this route only` where `vet`
  doesn't.

**Waiting on epistemer:** nothing. The D9 flash item was answered on
2026-11-30 (D10): delivery is the only cookie write the flash itself makes on
a GET, and that isn't a change of state.

**Next.** Tag `v0.5.1` and `cmd/v0.5.1`; `authguard` and `openapi` have no
changes and stay at v0.5.0. Then ui A10 (epistemer/ui#56) and Confab (F13).

## 2026-11-28 — v0.5.0 released

- **Tags:** `v0.5.0` on #29's merge, then `authguard`, `openapi` and `cmd`
  `v0.5.0` on #30, which moved them onto the tagged root.
- **Proxy:** proxy.golang.org serves the root, `authguard` and `openapi`.
  It had cached a failed fetch of `cmd/v0.5.0`, a connection error on its
  side. The tag resolves with `GOPROXY=direct`, and the proxy retries on
  its own.
- **CI:** on #29, the Windows timing test `TestTypePassOnSaveAndStaleDrop`
  failed once and passed on a re-run. It is the flake that v0.4.0's entry
  lists.
- **Review:** Gemini 4 Argon (High) reviewed the build (review 0010).
- **Skill:** current for v0.5.0, in both copies.

**Next.** ui A10 builds on v0.5.0 (epistemer/ui#56), then Confab (F13).

## 2026-11-28 — A9 built: a parameter's source, Table.Link, Hit.Link

epistemer locked A9 with every default (P1–P3, P9, P11, A9.1–A9.4), and it
is built on #29:
- **Runtime:** `ParamKind` and `Param.Kind`, `Bits`, `From` and `Canon`;
  `Table.Link`; `Hit.Link`; `Route.Entity` is removed.
- **cmd:** the `param` grammar with `from` and its diagnostics, `entity`
  retired, `search` and `view` on GET only, `gen` writing `from`, and
  `handlers lsp` completing and following `from`.
- **routes/v1:** a parameter's `from` in the schema, in `Check` and in four
  new conformance files.
- **Generators:** the routes template fills the new fields, with `Canon`
  generated for text types.
- **Elsewhere:** `examples/shop`, `testdata/app`, the VS Code grammar, the
  Gemini context and the skill.

**Decided for you:** `Bits` for `int` and `uint` is written as
`strconv.IntSize`. `routesv1.Check` keeps accepting an `entity` in older
files, and the generators ignore it.

**Tests:** every new diagnostic has one, with its exact message.
`TestTableLink` covers every kind and the refusals (missing, repeated,
empty, unparsable, Rest's slashes). `TestTableLinkMatchesBuilders`, in
`testdata/app`, checks that `Table.Link` writes the builder's URL for an
int and a text parameter.

**Next.** A pre-merge review, then v0.5.0 of all four modules, then ui A10.

## 2026-11-28 — A9 drafted: a parameter's source, and a link from values

Docs only, for epistemer's lock. It follows neozp's decision of 2026-11-28
(H5, neozp ADR 0002) on searching routes that have parameters:
`//h:search` stays opt-in, a parameter names its source, and a nested ui
module (`ui/palette`) builds the parameter form.

[ADR 0008](adr/0008-param-sources.md) proposes:
- `//h:param <name> [from <key>] [label <text>]`, which retires
  `//h:entity`;
- `ParamKind` and `Param.Kind`, `Bits`, `From` and a generated `Canon`
  for text types;
- `(*Table).Link(key, url.Values)`;
- `Hit.Link` for routes without parameters;
- `search` and `view` on GET routes only.

**Waiting on epistemer** (API design): the lock of P1–P3, P9, P11 and
A9.1–A9.4.

**Next.** A Gemini review of the draft with ui's A10, then the lock, then
the build and v0.5.0 of all four modules.

## 2026-11-24 — v0.4.0 released

v0.4.0 (A6 and A7) tagged on main after #27; `authguard`, `openapi` and
`cmd` v0.4.0 on it (#28, `cmd` without its `replace`). All four were checked
through proxy.golang.org, and a fresh module builds `handlers/middleware` and
runs `go tool handlers`. The skill covers the middleware, recovery and
shared permissions, and is installed.

**Which Confab workaround each change deletes:**
- `scripts/stub`: A6. Write the handler, generate, then link; gen names a
  builder linked too early.
- `Recover`: recovery is on in every `Register` and `Mount`. Its
  `ErrorPage` can read `*handlers.Panic`, or become `middleware.ErrorPage`.
- `flash.go`: `middleware.Flash`. Its toasts arrive once ui mirrors the
  flash interface (ui U1).
- The double grants: the admin route takes `//h:perm api.talks.review from
  apiroutes`, and the seed grants it once. Shared permissions get a text
  after their key.

**Open, not blocking the release** (board follow-up):
- No Gemini review yet of Claude's two fix commits on #25 and #26 (the
  flash writer, the header restore, `vetContext`), nor a cross-family
  review of #26. Every Gemini model was out of quota for about two hours;
  run both when it returns. A finding becomes v0.4.1.
- A Windows language-server timing test (`TestTypePassOnSaveAndStaleDrop`)
  failed once on #25 and passed on rerun; it's untouched by this round and
  wasn't investigated.
- #24 (docs) merged with checks pending, and #27 (docs) with one failed
  check, a proxy download error; its rerun and main's CI were green before
  the tag.

## 2026-11-24 — A7 built: recovery, middleware, shared permissions (v0.4.0)

**Locked** by epistemer with the defaults of N1–N11 (#24).
**Built:**
- **#25**: recovery on by default in every route and catch-all (`ErrPanic`,
  `Panic`), and `handlers/middleware`: `Recover`, `Redirect`, `HTMX`,
  `Boosted`, `ErrorPage`, `Flash`. Gemini 4 Hydrogen (High) wrote it
  (about 288k tokens).
- **#26**: `//h:perm <key> <text>`, `<key> from <package>`, the same in
  `x-permission`, `routes/v1` `from`, and checks in the generator and `vet`.
  The example's admin takes `orders.read` from its API. Gemini 3.8 Flash
  (High) wrote it (about 1.06M tokens).

Claude reviewed #25 in full. For #26, Claude reviewed the parser, gen,
the generator and `routes/v1` before merging, and read `syntax.go`'s and
`cross.go`'s checks after it; `openapi.go` was read only in part. #26's
Gemini review was by the model that wrote it, so it isn't a cross-family
review. Gemini reviewed each diff against the spec:
- #25: Hydrogen (High), about 79k tokens; seven of its twelve findings
  were fixed.
- #26: Flash (High), about 198k tokens; three of six were fixed.

Gemini's quota ran out before the fixes, so Claude wrote them. Recovery
restores the headers from before the route rather than clearing them, so an
outer middleware's headers stay on the 500 page.

**Decided for you:** a reference's message quotes the actual key
(`write "h:perm orders.read from <package>"`); `ErrorPage`'s fallback is
plain text; the flash cookie is rewritten to drop entries it can't read.

**Next.** Release v0.4.0 with `authguard`, `openapi` and `cmd`.

## 2026-11-24 — Confab iteration 1: A6 built, A7 drafted

From Confab's findings and epistemer's answers of 2026-11-24 (neozp D4,
D6; the board's handlers Decision items).

**Built: A6** (#23), a clarification, no lock (F4, downgraded to low by
epistemer). The order is write the handler, generate, then link; when a
package links first, `gen`, `vet` and the language server name the missing
builder (`adminroutes.EventsDelete doesn't exist yet: generate the route
before linking to it`) or the routes package that doesn't exist yet.
Gemini 3.8 Flash (High) wrote it (about 314k tokens); Claude reviewed it;
Gemini 3.8 Flash (High) reviewed the diff (about 79k tokens), and three of
its findings changed the code.

**Drafted: A7** (#24, docs only: ADR 0007, review 0008):
`handlers/middleware` (recovery, on by default in `Register` and `Mount`;
`Redirect`, `HTMX`, `Boosted`, `ErrorPage`; a flash ui mirrors through a
structural interface), a permission taken from another routes package
(`//h:perm <key> from <package>`), and a permission's text after its key.
Reviewed by Gemini 4 Hydrogen (High), about 58k tokens; twelve of sixteen
findings changed the draft. The flash's shape is in the session notes for
the ui session to mirror.

**Not this round:** H5 (search for routes with parameters) and H6 (method
override), deferred by epistemer.

**Waiting on epistemer** (API design): the lock of A7, questions N1–N11.

**Next.** Build A7 once locked; release v0.4.0 with all four modules.

## 2026-11-22 — v0.3.0 released

v0.3.0 (#20) with amendment A5, then `authguard`, `openapi` and `cmd`
v0.3.0 on it (#21); all four checked through proxy.golang.org. The skill
covers `//h:body`, `x-max-body` and `Route.MaxBody`.

## 2026-11-22 — A5 built: a route's own body limit

**Accepted** by epistemer (ADR 0006: H6 replace, the rest defaults).
**Built**: `//h:body` and `x-max-body` in the rule engine and both
producers, `routes/v1` `maxBody` (schema, `Check`, conformance files),
`Route.MaxBody`, registration's precedence (§12.1 step 1), the language
server's completion and hover, the TextMate grammar, interface.md
(amendment A5), the skill and CHANGELOG. The example's order cancel and
`testdata/app` carry `//h:body 20MiB`; goldens regenerated.

Gemini 4 Argon (Medium) wrote it in a worktree from a brief naming the
ADR, about 338k tokens; Claude reviewed the diff and ran every module's
build, vet, race tests, tidy and staticcheck, and `genx check`.

**Next.** Release v0.3.0 with `authguard`, `openapi` and `cmd`.

## 2026-11-22 — A5 drafted: a route's own body limit

**Drafted** (Claude), docs only: [ADR 0006](adr/0006-route-body-limit.md),
asked for by ui's uploads (ui's rich-inputs-design.md §4.5, R21; roadmap
item ui D8.3). A `//h:body 20MiB` directive and an `x-max-body`
extension set one route's limit in place of `WithMaxBody`'s. Questions
H5–H9 stand on their defaults. Reviewed with ui's contract draft (ui's
review 0021, which this repository's [0007](reviews/0007-route-body-limit.md)
points to).

**Next.** Build it once epistemer accepts, as v0.3.0 with its three
nested modules.

**Waiting on epistemer** (API design): H5–H9.

## 2026-11-22 — A4: builders return a link (v0.2.0)

**Accepted** by epistemer with the defaults of H1–H4 (ADR 0005).
**Released** as v0.2.0 (#15), then `authguard`, `openapi` and `cmd`
v0.2.0 on it (#16); all four checked through proxy.golang.org. The skill
covers `Link`, `Gate` and the upgrade.

**Landed** (Claude):
- `link.go`: `Link` (`URL`, `String`, `Method`, `Route`, `With`), `NewLink`
  for generated code, and `Gate`. A link points into the generated route
  table, so it stays comparable although `Route` holds a slice.
- `routes.go.tmpl`: each builder returns
  `handlers.NewLink(&Routes[i], …)`.
- The example, `testdata/app` and the generator goldens regenerated; their
  uses as strings take `.URL()`.
- Interface §10.1, §11.1 and §11.3; CHANGELOG v0.2.0, with the upgrade's
  order: generate first, then add `.URL()`.

**Review** ([0006](reviews/0006-links.md)): Gemini 3.8 Flash (High), about
155k tokens. Seven findings; five changed the code:
- `Gate` asks about a type embedding `Link` too;
- `With` keeps a fragment;
- `Route()` copies `Params`;
- an empty query leaves no `?`;
- `Gate(nil)` panics at once.

## 2026-11-18: v0.1.0

- **Landed:** M5 and M6 (PR 13), with a fix found on Go 1.26: oapi-codegen
  compresses its embedded spec differently per Go version, so the example
  compares the decompressed spec. The tag `v0.1.0` on main (c0d6494);
  `authguard`, `openapi` and `cmd` require it with no `replace` (PR 14),
  tagged `authguard/v0.1.0`, `openapi/v0.1.0` and `cmd/v0.1.0` (52f4f1d). A
  fresh module fetches all four from the proxy and runs `go tool handlers`. The skill `~/.claude/skills/handlers/` describes v0.1.0, and
  your global CLAUDE.md names the release.
- **Reviewed:** each piece by the other model family as it landed (Gemini
  wrote, Claude reviewed), and the API review (docs/api-review.md) before
  the tag; no separate release-wide review.
- **Decided for you:** nothing new.
- **Next:** the roadmap has no milestone after v0.1.0: its backlog
  (breadcrumbs, menus, API keys, shared permissions, OpenAPI 3.1, generated
  validators) waits for an app to ask, and v1.0.0 is your call.
- **Waiting on you:** nothing.

## 2026-11-18: M5.2, a large set of admin routes through handlers

In a scratch folder: hundreds of annotated handlers turned into stub methods
with the new directive form (wildcards `{x}`, `//h:param`, `net/http`
signatures), then the real `handlers vet` and `handlers gen`.

- **vet** (1.1 s) reported what ADR 0002 predicted, and one thing more: a
  handler named `Register`, which the generated package's own `Register`
  would clash with.
- After fixing what it reported, **gen** (0.7 s) wrote every route with **the
  same key**, none missing either way, and **the URL builders give the same
  paths** but where a check had asked for another one.
- **Decided for you:** nothing.
- **Next:** M6: README, the skill, the API review and v0.1.0.
- **Decided by you:** `Register` stays a reserved name; `vet` reports a
  handler that takes it (2026-11-18).
- **Waiting on you:** nothing.

## 2026-11-18: M5.1, the example shop

- **Landed:** `examples/shop`, an app on cfgx, i18n, genx, models (a real
  sqlc producer without `check`, so CI trusts the committed request, as in
  models' example), errors, auth and handlers: admin pages with a page and
  action sharing `orders.manage`, an API from an OpenAPI file through
  oapi-codegen (run by `go:generate`, with a test that its output is
  current) and `apiroutes.Mount`, a search page, settings, and real sign-in
  flows with a code. Its tests cover 401/403/200 on both surfaces, a bad
  parameter's French label, schema failures without echoed values, search
  hiding what a user can't open, `vet -strict` and `AssertGenerated`. Gemini
  4 Hydrogen (High) wrote it (about 950k tokens over two rounds); Claude
  reviewed it and sent back a fake `go version` producer.
- **Decided for you:** oapi-codegen runs from `go:generate`, not genx: it
  doesn't produce a genx domain, so a genx entry would need a fake emit.
- **Next:** M5.2, the trial on a large set of routes.
- **Waiting on you:** nothing.

## 2026-11-18: M4, the editor and agent tools

- **Landed:** `handlers lsp` (cmd/internal/lsp, no library: framing,
  lifecycle, UTF-8 or UTF-16 positions, syntax pass on change, both passes
  on save with stale type results dropped, diagnostics for open documents
  only, completion, hover, definition for `h:entity`); `dev/vscode`, the old
  extension turned into a thin client of the server, with an extension test
  that sees a duplicate key's diagnostic; `dev/claude-plugin` (the
  PostToolUse hook, falling back from `go tool handlers` to `handlers` on
  PATH to nothing) and the repository's marketplace, both passing `claude
  plugin validate`; `dev/gemini-extension` (Gemini CLI 0.64's `AfterTool`
  hook takes the same payload field and answer, so `vet -hook` serves it
  unchanged). CI gains a VS Code job (the `.vsix` as an artifact) and a
  plugins job. Gemini 4 Hydrogen (High) wrote it from a spec (about 480k
  tokens); Claude reviewed it.
- **Decided for you:** diagnostics span from their column to the end of the
  line; on save the server publishes once, after the type pass.
- **Next:** M5, the example app and the trial on a large set of routes.
- **Waiting on you:** nothing.

## 2026-11-18: M3, the API surface

- **Landed:** `handlers openapi` (every §7.2 check with its message, §7.1's
  parameter mapping, §7.4's routes, sharing gen's encoding, checker,
  `-check` and baseline), the `openapi` module (`Mount`, the `Router` that
  oapi-codegen registers through, kin-openapi validation without a second
  router, multipart streamed, values stripped from causes), and the
  `routes` generator's API files with `Mount`. The app module now runs
  oapi-codegen v2.8.2 through genx and passes ADR 0003's whole table through
  `apiroutes.Mount`: 401 before binding, 400 naming the field without its
  value, 403, 200 with decimal money, 404 and 413 as JSON. Gemini 4
  Hydrogen (High) wrote it from a spec (about 600k tokens); Claude
  reviewed it, the adapter line by line.
- **Decided for you:** amendment A1 (`Mount.HandleHTTP`, `Mount.Writer`:
  plumbing for the openapi module, which apps don't call) and A2 (§3.3's
  example uses `GetSpec`, as oapi-codegen v2.8 deprecates `GetSwagger`).
  `-key-prefix` that isn't a key is a usage error (exit 2).
- **Noticed:** genx requires every producer to emit a domain file, so the
  app's oapi-codegen step declares the spec it reads as its "emit". It works
  but reads wrong; M5.1's example will settle how an app runs oapi-codegen.
- **Next:** M4, the editor and agent tools.
- **Waiting on you:** nothing.

## 2026-11-18: M2.6, `Table` and `Search`; M2 is done

- **Landed:** `NewTable`, `ByKey`, `Routes` and `Search` (interface §11.7,
  §14): one `tr.Search` over `route.` in the request's locale, a match on
  the text or source text ignoring case, `Only`, the guard's `Admit`, and
  `Limit`. The benchmark answers the cost question from the plan: 300 routes,
  a third of them matching, take **0.56 ms** a search (185 KB, 3,317
  allocations) on the development machine, under M2.6's 1 ms budget; the
  bbolt walk dominates, as predicted. Gemini 3.8 Flash (High) wrote it from a
  spec (about 310k tokens); Claude reviewed it.
- **Decided for you:** a request without a locale searches in the
  translator's default locale.
- **Next:** M3, the API surface (the OpenAPI producer, the `openapi`
  adapter, `Mount`), and M4, the editor and agent tools, which can run side
  by side.
- **Waiting on you:** nothing.

## 2026-11-18: M2.5, permissions, `authguard` and `handlerstest`

- **Landed:** the `permissions` generator (`access.Permission` per
  permission, `auth.Unverified` where declared, a key in two routes files
  refused); the `authguard` module (Prepare refuses an undeclared
  permission, Check returns auth's own refusals, Admit memoizes per
  permission under a mutex); `handlerstest` (a fake guard and
  `AssertPublic`). Tests with authtest: 401 without a session, 403 without
  the permission or a verified session, 200 with them, unverified
  permissions, the refusal in the JSON envelope, and the app module wired
  through the generated permissions and `authguard`. Gemini 4 Hydrogen
  (High) wrote it from a spec (about 320k tokens); Claude reviewed it,
  `authguard` line by line.
- **Decided for you:** an unknown `Auth` panics in the guards too (§12.2);
  `Admit` returns no error in this version and logs a non-refusal error
  once, treating it as a refusal, because it checks lazily.
- **Next:** M2.6, `Table` and `Search`.
- **Waiting on you:** nothing.

## 2026-11-18: M2.3 and M2.4, the runtime and the `routes` and `labels` generators

- **Landed:** the runtime package (interface §11.1–11.3 and §12: routes,
  the context, guards, options, writers, statuses, `Mount` for generated
  code, parameter binding and URL escaping), and `genx.meta.yaml` with the
  `routes` generator (admin pages; the API's `Mount` waits for M3) and the
  `labels` generator. Golden files for every parse kind, typed parameters
  with aliases, the root pattern and an empty package; i18n's own `labels`
  generator accepts the emitted files. A nested app module generates,
  compiles and serves through `adminroutes.Register`: 400 with the
  parameter's translated label, 404 under the prefix, the route in the
  context before the guard, panics without a guard, escaped URL builders.
  Gemini 4 Hydrogen (High) wrote it from a spec (about 360k tokens); Claude
  reviewed it.
- **Decided for you:** a text type in a `{name...}` wildcard builds its URL
  with `Rest(Text(p))`; `Surface.String` and `Auth.String` panic on unknown
  values (§12.2); the root module requires genx v0.2.0, for `genxtest` in
  its tests only (apps don't build it).
- **Next:** M2.5 (`permissions`, `authguard`, `handlerstest`), then M2.6
  (`Table` and `Search`).
- **Waiting on you:** nothing.

## 2026-11-18: M2.2, `handlers gen`

- **Landed:** `handlers gen` writes `zz_<package>.routes.json` from a handler
  package: names, aliases (numbered on a clash), integer widths and text
  types from the type pass, permissions deduplicated with their text and
  level, every file checked by `routesv1.Check`; `-check`, `-strict`, and the
  removal warnings against the file on disk or a git ref. `vet` now reads
  every committed routes file and compares keys, permissions and prefixed
  patterns across packages, a vetted package standing in for its own file.
  Golden files, and `genxtest.AssertGenerated` in a nested app module that
  CI runs. Gemini 4 Hydrogen (Medium) wrote it from a spec (about 210k
  tokens); Claude reviewed it.
- **Decided for you:** `gen -strict` with warnings writes nothing, as
  interface §5.1 says (the spec had said otherwise).
- **Next:** M2.3–M2.5, the generators.
- **Waiting on you:** nothing.

## 2026-11-18: M2.1, the rule engine and `handlers vet`

- **Landed:** the command's module `cmd/` (golang.org/x/tools only), with
  `cmd/internal/directive` (the syntax pass and the type pass) and
  `handlers vet` (`-strict`, `-hook`). 30 test packages cover every row of
  interface §5.2 and the two §5.3 warnings that need no baseline, plus
  S1's faults built with toy names; the syntax pass is fed every prefix of
  a file and never panics. CI runs both modules. Gemini 4 Hydrogen (Medium)
  wrote it from a spec (about 160k tokens); Claude reviewed it, fixed a
  staticcheck finding, and ran it on the spike's 200-route package (0.8 s,
  clean) and on the package Claude Code had broken (both faults found).
- **Decided for you:** `{$}` in `h:path` reports `h:path: "<v>": must not
  contain "{$}"`, a `<reason>` under §5.2's row; a parameter type declared in
  the handler's package reports only that, not also "can't be read".
- **Next:** M2.2, `handlers gen`, which also brings `vet`'s comparison across
  packages through the routes files and the baseline warnings.
- **Waiting on you:** nothing.

## 2026-11-18: M1.5, the interface is locked

- **Landed:** [interface.md](interface.md), locked on your instruction
  ("freeze it"), after
  [review 0005](reviews/0005-interface.md) by Gemini 4 Hydrogen (High) in
  two rounds (about 66k and 132k tokens). M1.4 merged as PR 5.
  - Round 1's 18 findings changed the draft: integer widths, import aliases
    and `source` in `routes/v1` (with checker rules and fixtures); a
    catch-all that answers 404 only, under a prefix; `openapi.Mount` with a
    `register` callback that checks completeness itself; a mapping table for
    API path parameters; generated code that can't be shadowed by parameter
    names; one handler type per package; a mux and `Load` per surface.
  - Round 2 caught a flaw in sharing permissions across packages, so in
    v0.1 a permission belongs to one routes package.
  - One finding rejected: errors renders an `i18n.Ter` argument in the
    request's locale, so `ErrBadParam` takes the parameter's label.
- **Decided for you:** the interface's own choices beyond your decisions,
  locked because you told me to freeze it. You meant less than I first
  recorded: API design stays yours, so the main choices of mine are listed
  for you to confirm or overturn, and ownership.md says so.
- **Next:** M2, the admin surface: the rule engine and `handlers vet`
  (M2.1), the producer (M2.2), the generators (M2.3–M2.5), the runtime
  (M2.6).
- **Waiting on you:** nothing; you kept all ten defaults the same day.

## 2026-11-18: M1.4, the routes/v1 schema

- **Landed in [PR 5](https://github.com/epistemer/handlers/pull/5),** merged: `schema/routes.v1.json`, `internal/routesv1.Check` with its
  rules in `internal/routesv1/rules.md`, and `testdata/routes` (4 valid, 43
  invalid files, each with its exact message). Gemini 3.8 Flash (High) wrote
  it from a rule list in a worktree outside the repository (about 370k
  tokens); Claude reviewed it and added rule 11: a route's name can't take a
  name the generated package declares (`Handler`, `Register`, `Routes`,
  `ByKey`, `L10n`) or a variable of the document.
- **Decided for you:** rule 11, and the agent's three readings of the rule
  list: only `auth: permission` routes count as using a permission; a bad
  wildcard isn't also reported as unmatched; `L10n` and `Perm` variables are
  unique within their own prefix.
- **Next:** M1.5, `docs/interface.md` drafted from the brief, ADRs 0002–0004
  and the rules, for you to lock.
- **Waiting on you:** nothing until that draft.

## 2026-11-18: M1's three spikes

- **Landed:** [ADR 0002](adr/0002-spike-s1-census.md),
  [ADR 0003](adr/0003-spike-s2-api-server.md) and
  [ADR 0004](adr/0004-spike-s3-editors-and-agents.md), each reviewed by
  Gemini 3.8 Flash (High) ([0002](reviews/0002-s1-census.md),
  [0003](reviews/0003-s2-api-server.md), [0004](reviews/0004-s3-editors.md);
  about 160k, 190k and 63k tokens). Argon was cooling down all session.
  - **S1:** every route tried is expressible, and the rules catch the faults
    they are for. The grammar gains camelCase key segments (with a Go-name
    collision check), `true` as a flag value, and slash rules.
  - **S2:** the API uses oapi-codegen's strict `std-http` server, registered
    on the app's `ServeMux` through handlers' adapter, with the route in the
    context, the guard, then kin-openapi's validation, before binding. ogen
    lost on its second router. Validation costs about 20 µs a request.
    OpenAPI 3.0.
  - **S3:** the syntax pass takes 3 ms on 200 routes, and a change gets its
    diagnostics in 5.5 ms; the type pass takes 0.3 s warm with real
    dependencies, so it runs on save. The language server takes no library.
    Claude Code gives `.go` to one language server (its debug log says so),
    so the plugin ships the hook, which reached the model in every run.
- **Decided for you:** everything above; each ADR names what stays yours at
  the freeze (the grammar, what an app writes).
- **Next:** M1.4, the `routes/v1` schema and conformance files, then the
  interface draft for your freeze (M1.5).
- **Waiting on you:** nothing yet; the freeze comes with M1.5.

## 2026-11-18: M0, the repository and the design review

- **Landed:** the repository (go.mod, MIT, CI, ownership delegated today),
  [ADR 0001](adr/0001-routes-domain.md), and
  [review 0001](reviews/0001-design.md) of the design by Gemini 4 Hydrogen
  (High), about 60k tokens (Argon was cooling down). Fourteen findings,
  twelve accepted and two in part; the brief, ADR and roadmap changed with
  them. The biggest: `routes/v1` now carries every Go name its generators
  need and a deduplicated permission list; the generated package never
  imports the handler package; guards fail closed (`perm` beside `public` is
  an error, a bearer operation needs a permission unless `x-auth: session`,
  an operation without `security` is an error); a third-party API server
  must not bring a second path matcher; refusals from auth reach the
  surface's error format through `a.Check`.
- **Decided by you:** the four push-backs of the plan: `//h:param`, `session`
  in place of `root`, the removed-key warning, the extension as an LSP
  client.
- **Decided for you:** the extension is copied without its git history;
  `Guard.Admit` memoizes `ac.Check` per permission (a bulk read in auth only
  if the benchmark asks for it); the `operationId` → key rule (brief §10).
- **Next:** M1's spikes: S1 (a census of routes), S2 (the API server), S3
  (editors and agents), then the `routes/v1` schema and the freeze.
- **Waiting on you:** nothing.

## 2026-11-18: the plan

- **Landed:** [brief.md](brief.md) and [roadmap.md](roadmap.md), from a
  planning session on generating admin routes from comment directives and an
  API from a hand-written OpenAPI file. Not yet a git repository.
- **Decided by you:** the name `handlers`; comment directives for admin
  routes, hardened; a spec-first API; permissions generated for routes
  through auth; the VS Code extension and agent tools in `dev/`.
- **Decided for you:** the brief's (Claude) rows, all open until the freeze.
  Route meta is dropped in favour of a generated route table that search
  joins by key (brief §9, D10).
- **Next:** M0.1, then the spikes of M1.
- **Waiting on you:** creating `github.com/epistemer/handlers` and granting
  ownership (M0.1). Both done the same day.
