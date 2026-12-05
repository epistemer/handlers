# Review 0013: A11 and A12 (the fresh-proof window, and links that aren't errors yet)

Reviewer: Gemini 4 Carbon (High), diff only in a scratch folder, 2026-12-02, about 123k tokens. Argon wasn't offered. Claude answered each finding against the code.

| # | Finding | Answer |
|---|---|---|
| 1 | `NotYet` swallows a real error in another package called `routes`, and a parameter typed from a package that doesn't load slips through | The first: the A6 classifier checks that the identifier's import path in that file is the `-out` package, so another package with the same name isn't matched (unchanged from `vet`). The second was real: a parameter whose type is invalid is now reported (`parameter <name>: its type can't be resolved`) instead of passing |
| 2 | An error without a position is the compiler's text for several errors, and was classified as one | Real. `routeOnly` classifies such an error line by line and counts it as not-yet only when every line is, so a real error bundled with a missing builder stays an error (`too many errors` lines are ignored) |
| 3 | `x-within` on a path or the document is silently ignored; the fake guard and `Mount` accept a negative or public window | Real. `x-within` on a path or the document is an error; `Mount` panics at registration for a window that is negative, over 24h, not whole seconds, or on a public route; `handlerstest.Guard.Prepare` refuses the same |
| 4 | `routesv1` reads `withinSeconds` as a `float64`, and blocklists `public` | Not changed. It is how `maxBody` is read; a document with a missing or unknown `auth` is refused elsewhere, so the blocklist equals the allowlist |
| 5 | The relative `dir` is normalised only in the classifier | Not changed. `vet` already worked with a relative `dir` (the types test cases use one); normalising `dir` in `Types` would turn the diagnostics' file names absolute, and the tests compare them as written |
| 6 | `ParseWithin` accepts `1000ms`, `0.5m` and `+5m`, and words an overflow as "not a window" | Not changed: all are whole seconds in range, so they mean what they say; the overflow wording is a rare message, not a hole |
