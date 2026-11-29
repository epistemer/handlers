# Review 0011: the A7 build's fix commits, and #26 across model families

Open since v0.4.0 (2026-11-24), when every Gemini model was out of quota:
Claude's fix commits on #25 (`afba5ce`) and #26 (`4c9e8ac`) had no Gemini
review, and #26, which Gemini 3.8 Flash wrote and reviewed itself, had no
full review by the other model family. Done on 2026-11-29, for v0.5.1.

Reviewers:
- **Claude Opus 5.5** reviewed #26 in full, on main at `2b2a082`. This is
  the cross-family review: [ownership.md](../ownership.md) has Claude
  review Gemini's work. It read `openapi.go`'s `x-permission` path in full,
  which no one but its author had.
- **Gemini 4 Argon (Medium)** reviewed Claude's four changes: `afba5ce`
  and `4c9e8ac` from v0.4.0, and this release's language server and flash
  commits. It saw their diffs and excerpts of ADR 0007 §2, §4 and §6,
  interface §8, §12.1 and A8, and neozp D9. It used about 54k tokens, and
  about 69k more for a second pass that checked the fixes and Claude's
  answers. Of its six findings and four audit points, five changed the code.
- **Gemini 3.8 Flash (High)** reviewed `84dbd4f`, Claude's fix for Argon's
  second-pass finding, with A8's and ADR 0007 §6's clauses. It used about
  307k tokens for a 7 KB diff, far more than such a review should. Three of
  its five findings changed the code.
- A first run, Gemini 4 Argon (High) on all of #26, spent about 51k tokens
  and stopped with no output when the Gemini quota ran out. Every Gemini
  model shares that quota, and each answered "quota exhausted" until it
  reset about 54 minutes later.

## Claude on #26

Security holds:
- The `permissions` generator stops on any taken permission that can't be
  resolved: no package of that name, two packages with that name, a package
  that doesn't declare it, or an `unverified` mismatch in either direction.
  The direction that would loosen a route (a verified route taking a
  permission declared unverified) is refused like the other. `vet` gives
  the same messages, and `generators_test.go` and `main_test.go` check each
  word for word.
- At run time, `authguard`'s `Prepare` still refuses a route whose
  permission isn't declared, and nothing is generated for a reference.
- A permission declared and taken in one package, taken from two packages,
  or given two texts is an error in the directive pass and in the OpenAPI
  analysis, with the same messages. Both read files in sorted order, so the
  messages are deterministic.
- `//h:perm` and `x-permission` share one parser, `directive.ParsePerm`.
  The OpenAPI check that `from` doesn't name the package itself mirrors the
  directive one.

| # | Severity | Finding | Disposition |
|---|---|---|---|
| C1 | minor | The language server runs the directive pass without vet's context: no routes package name and no committed taking routes (`server.go`, `directive.Syntax(files)`). So the editor never says `h:perm: <P> is this routes package`, and it warns `h:perm "<k>" is used by this route only` on a permission that other routes packages take, which `vet` and `gen` don't. `4c9e8ac` gave `vet` and the hook this context but left out the language server | **Follow-up** (board). The context needs walks of the module's committed files, and a rule for when it goes stale in an open editor. `vet`, the hook and `gen` are the checks that count, and they agree |
| C2 | minor | `countCommittedTakingRoutes` counts every committed route that takes `<k>`, from any package, not only from the package being checked | **Fixed** with Gemini's G4: it counts only routes that take `<k>` from this routes package |
| C3 | minor | `ParsePerm` splits on any Unicode space (`strings.Fields`); A9's `param` parser splits on space and tab only ([0010](0010-a9-build.md) #8) | **Kept.** The two differ only on a non-ASCII space, such as U+00A0, between the key and `from`. And `x-permission` comes from YAML, where `TrimSpace` drops the newline that ends a block scalar |
| C4 | minor | With no committed routes file, `vetContext` gives no routes package name, so the directive pass skips its own-package check; `crossVet` then guesses `<package>routes` and reports `<P> doesn't declare it` where `gen` would say `<P> is this routes package` | **Fixed** with Gemini's second pass and Flash's H1–H3: before the first `gen`, the own-package check takes the name to be `<package>routes`, as A8 says and `crossVet` does, from the files the directive pass reads (`TestVetGuessesTheRoutesPackage`) |
| C5 | minor | `x-permission: 123` or `true` reads as the key `"123"` or `"true"` (`fmt.Sprint` of a non-string), as `x-route-key` does | **Kept.** Older than #26, and the key grammar allows both |

## Claude on the A7.2 fixes (`afba5ce`)

| # | Severity | Finding | Disposition |
|---|---|---|---|
| D1 | major | The flash rewrote a cookie it couldn't fully read on every response, even one that delivers nothing and adds nothing. That broke N6, which epistemer locked: such a response leaves the cookie alone, so a slow fragment can't write back a stale copy. A fragment that arrived with a partly unreadable cookie could restore a message another page had delivered, or delete one a later POST had added. And `TestFlashBadCookieIsCleared` asserted a `Set-Cookie` on a plain GET that answers JSON, which neozp D9 forbids | **Fixed** (amendment A10, withdrawing that part of A8; it revises Hydrogen's #25 finding "clear a malformed cookie"). What can't be read is still dropped whenever a delivery or an add writes the cookie. A cookie that is entirely unreadable stays until an add replaces it or it expires. `TestFlashUnreadableCookieIsLeftAlone` and `TestFlashPartlyUnreadableCookie` cover a fragment, a page and an add |
| D2 | minor | A status held until the first write lets header changes made after `WriteHeader` reach the response; `net/http` ignores them | **Kept.** It only accepts more than `net/http` would, and a handler that changes headers after `WriteHeader` has a bug of its own |
| D3 | minor | The flash sniffs the first non-empty write; `net/http` sniffs up to 512 bytes of what is buffered | **Kept.** N6 says the first write, and a page that starts with a separate whitespace-only write is rare |
| D4 | minor | The header restore before `WriteText`, when the error writer panics too, had no test | **Fixed:** `TestRecoveryRestoresHeadersForTheFallback` |

The restore's copy is deep (`Header.Clone`). Restoring twice wasn't fully
safe, though: the first restore handed out the copy's own slices. Gemini's
G1 below covers that.

## The Windows flake: `TestTypePassOnSaveAndStaleDrop`

It failed on #25 and on #29 at its first save (`lsp_test.go:473`) with
`timed out waiting for server message`, and passed on rerun.

- **Cause.** The real type pass loads the package with `go/packages`, which
  needs export data for `net/http`, and on a cold build cache it has to
  build it. With `GOCACHE` empty, the same failure happens on Linux:
  the pass took 24.4 s, against 0.34 s warm and the client's 5 s wait.
  Two more faults followed whatever the wait: the second save's `go list`
  was still running when the test returned, so `Serve`, waiting for its
  worker, didn't exit within 3 s and Windows couldn't remove the temp dir.
  And the stale check passed without ever seeing a stale result: the hover
  it waited for answers long before the pass ends.
- **Fix.** The server's type pass is a field that the test replaces with a
  gate, so the test decides when each pass ends. It holds the second pass,
  changes the document, and ends the pass. Then it expects exactly two
  publishes, the change's and then a third pass's. One worker runs the
  passes in order and `typeResCh` keeps that order, so anything the stale
  result published would come before the third pass's. `Serve` cancels
  the pass's context on exit, which stops its `go list`
  (`TestExitStopsTheTypePass`). One real pass stays, in
  `TestTypePassRunsTypes`, which alone waits up to three minutes.
- **Checked.** Under the cold cache the gated tests pass in 0.01 s, and
  50 runs under `-race` pass in 1.6 s. The checks catch what they claim to:
  a server that applies a stale result fails the test, as does one that
  only re-publishes on one, and without the cancel, exit times out.

## Gemini 4 Argon (Medium) on Claude's commits

| # | Severity | Finding | Disposition |
|---|---|---|---|
| G1 | critical | The first restore put the saved slices themselves back into the header. An error writer that changed one in place (`h["Vary"][0] = …`, or a reslice and an append) and then panicked changed what the second restore put back for `WriteText` | **Fixed**, graded minor (it needs an error writer that edits header values in place and then panics): each restore puts back a fresh `Clone`. The fallback test now edits `Vary` in place |
| G2 | major | Cancelling the context on exit drops a type pass's diagnostics when stdin closes right after a save | **Wrong:** only `Serve`'s loop publishes, and it has returned on EOF or exit, so such a result was dropped before this change too. Cancelling only stops the wait for `go list`, and an LSP session ends at EOF. Gemini agreed in its second pass |
| G3 | major | `"if": {"required": ["from"]}` holds for an item that isn't an object, so its `then` adds a misleading `not` failure; `schema_test.go`'s validator runs `if` before `type` | **Kept.** Such an item fails `"type": "object"` either way, and the `not` adds only a second message. The test validator checks `required` for typed objects in its object case. Gemini agreed |
| G4 | major | The single-use count takes a route that takes the key from any package (C2). With the key declared in two packages, a route that takes it from one silences the warning in the other | **Fixed:** once a committed routes file names the package, only routes that take the key from it count (`TestVetKnowsTheRoutesPackage`). Its second pass found the case with no committed routes file (C4); Flash's review below refined that fix |
| G5 | minor | (a) A status held until the first write makes `net/http` send no `Content-Type`, since it sniffs only when `WriteHeader` wasn't called; (b) a short first write is sniffed alone (D3) | **(a) Wrong:** on a real server (`httptest.NewServer`), `WriteHeader(404)` then an HTML write sends `text/html; charset=utf-8`. `net/http` sniffs at the first body write either way. **(b) Kept**, as D3. Gemini agreed with both |
| G6 | minor | The stale-result test would miss a stale result that publishes `[]`: its reads skip until they see what they want | **Fixed:** it now expects exactly the change's publish and then the third pass's. A server that applies a stale result, or only re-publishes on one, fails it |

Its audit of change 4 confirmed that a delivery and an add both drop what
can't be read, and that a response delivering nothing and adding nothing
writes no `Set-Cookie`. It listed the `Set-Cookie` writes left on a GET,
all **waiting on D9**: a delivery's removal; an add on a GET page that also
delivers; and an add on a GET that doesn't deliver. It also found one more
write that broke N6, now **fixed**: a response whose only add was dropped
as too large still rewrote the cookie. The add is now dropped before
`decide` checks whether to write (`TestFlashOversizedAddKeepsOlder`).

## Gemini 3.8 Flash (High) on `84dbd4f`

`84dbd4f` took the routes package's name to be `<package>routes` before a
package's first `gen`, from `go/build`'s `ImportDir`, and counted only
routes that take the key from that name.

| # | Severity | Finding | Disposition |
|---|---|---|---|
| H1 | major | `ImportDir` reads other files than the directive pass: a test file with another package name fails it, and files that the default build context excludes can leave nothing. Then there is no guess, and the guess can differ from `crossVet`'s | **Fixed:** the guess moved into `analyzePackageDir`. It takes the package name from the files the directive pass reads (non-test, matching the build context), as `directive.Syntax` and `crossVet` name the package |
| H2 | major | With no name, `countCommittedTakingRoutes` counted nothing, so a committed route that takes the key didn't stop a false single-use warning | **Fixed:** with no name it counts routes that take the key from any package, as before `84dbd4f` |
| H3 | major | The guess differs from `gen` when `-out` names the package otherwise: a false own-package error when another package really is `<package>routes`, a missed one when the route takes from the `-out` name, and a false warning when a committed route takes from it | **Fixed** for the warning: before the first `gen`, the count takes routes from any package. **Kept** for the two errors. They arise only before the first `gen`; A8 states the guess and `crossVet` already makes it; and `gen`, which knows `-out`, is the check that counts |
| H4 | major | `TestVetGuessesTheRoutesPackage`'s count case passes with any-package counting too | **Answered:** before the first `gen`, any-package counting is now the intent (H2, H3). `TestVetKnowsTheRoutesPackage` checks the exact filter once a committed file names the package |
| H5 | minor | A directory with only test files got a guessed name in `vetContext` and another in `crossVet` | **Fixed** by H1: no files, no guess |

## GPT-OSS 120B (Medium), a stand-in while Gemini was out

It reviewed the same four diffs while Gemini's quota was out, about 32k
tokens. All 11 of its findings were wrong:
- It read the dirty-cookie guard backwards (2 findings).
- It said `decide` writes the header, so a held status would be written
  twice (3). `decide` only sets `Set-Cookie`, and `sendHeld` clears the
  status it sends.
- It said the restore leaks a `Set-Cookie` to the error page. The restore
  keeps the outer middleware's headers and drops the handler's, by design.
- It said an empty write leaves a held status undecided. Empty writes
  decide nothing, by A8.
- It said one message can reach 3.9 KiB, but the check is on the encoded
  size.
- It said messages are reordered, but order is kept.
- It found an unused `wroteHeader` field, which the diff had removed.
- It said recovery's writer has its own header map, but `Header` returns
  the wrapped writer's.
