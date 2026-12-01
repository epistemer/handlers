# Review 0012: the language server's context (C1)

Gemini 4 Carbon (Medium), 2026-12-01, on the diff of `cmd/internal/lsp` and
`cmd/handlers/main.go` with an excerpt of interface §15; about 55k tokens.
(The set model, Argon, wasn't among agy's models that day.)

| # | Finding | Answer |
|---|---|---|
| 1 | The walk runs on the message loop, for any `.go` file, even outside the module | Fixed in part: a package with no `//h:` directive reads nothing (`hasDirectives`). The walk itself stays synchronous, as `vet`'s is; a module-wide snapshot is the reviewer's alternative, and it needs invalidation the editor can't promise |
| 2 | A save comes before `gen` and the commit, so the cache is stale until the next save; another package's save doesn't refresh this one | Accepted and documented (CHANGELOG, status): the next save shows it. `vet`, the hook and `gen` are the checks that count (interface §15: the server is advisory) |
| 3 | A directory with `foo` and `foo_test` shares one cache entry | Not changed: the server collects a package's non-test files, as `vet` does, and a `foo_test` package with directives isn't a handler package |
| 4 | nil external counts omit the option; the map is shared | Same condition as `vet`'s (`extCounts != nil`); `Syntax` only reads the map |
| 5 | `vetContext` has no error; symlinked directories | Same function as `vet`'s, which has neither; unchanged |
| 6–7 | Three snapshots in one publish; an empty file's open | Known, advisory; the first open of a package with directives reads, and a change reads when nothing is cached |
| 8 | Missing tests: close eviction, no-directive packages | Added (`TestVetContextOnlyForHandlerPackages`) |
| 9 | Unused `files` parameter | Used now, by the directive guard |
