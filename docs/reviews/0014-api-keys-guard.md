# Review 0014: A13 (`authguard`'s API keys and fresh-proof window)

Reviewer: Gemini 4 Carbon (High), the diff and a spec excerpt only, in a scratch folder, 2026-12-02, about 74k tokens. Security focus. Claude checked each finding against the code.

| # | Finding | Answer |
|---|---|---|
| 1 | A request with a session and a key is judged as the key's while the handler sees the session's user; the owner isn't in `auth`'s context | Real for the first. A request carrying both is refused (`ErrBothCredentials`, 400) before the key is looked at; `Admit` doesn't admit it either. The owner is `KeyFrom`'s, as the interface says: `authguard` doesn't put a user into `auth`'s context, which only a session sets |
| 2 | The attempt map grows without bound and every failure past 4096 clients scans it under the lock | Real. Windows are swept at most once in a quarter window, and more than 65536 clients drop arbitrary ones in a batch, so the cost is amortised and memory bounded |
| 3 | A blank or repeated header falls back to a session or authenticates the first value; the configured header isn't validated | Real. The header's presence, blank or repeated, makes it the key's request, and anything but one non-blank value is a wrong key. `WithAPIKeys` refuses a header that isn't a field name and canonicalises it |
| 4 | Concurrent wrong keys all pass a limit the first hasn't reached; a limit with no window is silently off; a shared address is shared | Real for the first two. A try is reserved before the key is looked at and given back when the key is right or the store is down, so a burst is bounded by the limit (tested with 100 concurrent requests); options are validated when the guard is built. Not changed: clients behind one address share its tries, which `KeyClient` is for and the doc says |
| 5 | `*r` replaced while `Admit` keeps `r`; `Admit` counts tries and logs per route | `Check` and `Admit` run one after the other on a request `Mount` owns, so there was no race, but `Admit` kept `r`: it now works from a clone, counts no try, uses the key `Check` admitted when there is one, and logs a store error once |
| 6 | A key is verified before a route with a window refuses it, so the answer tells a live key from a dead one | Real. A route with a window answers `ErrNeedsPerson` before the key is looked at. A permission refusal that isn't `ErrForbidden` is answered as one; a cancelled request logs nothing |
| 7 | A negative window or a window on a public route fails open | `Mount` and `handlerstest` already refused these (review 0013); `authguard.Prepare` refuses them too |
