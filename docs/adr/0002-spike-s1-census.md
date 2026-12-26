# ADR 0002: Spike S1, a large set of routes against the draft rules

| | |
|---|---|
| Status | Accepted |
| Date | 2026-11-18 |
| Roadmap item | M1.1 |
| Deciders | Claude (the measurements and the clarifications); the grammar is epistemer's at the freeze (M1.5) |

## Context

Brief §5 drafts the directive grammar and the engine's diagnostics. Before
the freeze, the rules had to be run over a large set of admin routes, to
learn whether the grammar can express them, what each check reports, what
converting `:name` patterns to `ServeMux` patterns costs, and how many
permissions per-route permissions would make (open question Q1).

Method: a throwaway program in a scratch folder parsed a package of admin
handlers with `go/parser`, read every comment of every file, applied the
draft rules, converted `:name` wildcards to `{name}`, registered every
pattern under the mount prefix into a scratch `http.ServeMux`, and recovered
its panics. Paths without a leading slash were counted separately, since
concatenating them onto the prefix hides them from `ServeMux`.

## Measurements

The set held hundreds of `GET` and `POST` routes. All their parameters were
of types the draft binder supports.

| Case | What the draft rules say |
|---|---|
| A `:name` wildcard | Converted to `{name}` with no loss |
| The root pattern | Needs `{$}` |
| A duplicate key, or a duplicate method and pattern | Error; `ServeMux` reports the pattern as a conflict |
| A near-miss `//p[...]` directive | Error |
| A wildcard whose name differs from its parameter's (binding by name would give the parameter its zero value) | Error |
| A path without a leading `/`, so concatenating it onto the prefix gives a different path than meant | Not covered: a new rule, below |
| A flag directive (`view`, `search`) with the value `true` | Error under the draft, though it says what it means |
| A key segment in camelCase (`priceLists`) | Error under the draft, though the style is common |
| A missing `desc` | Warning |

One declaration can carry several faults, so faulty declarations are counted
once, not per check.

Permissions: one per guarded route, and fewer if every page/action pair by
key (`….create`/`….store`, `….edit`/`….update`) shares one.

## Options

For each draft rule that the census contradicts:

1. **Key grammar.** Keep snake case only, and an app with camelCase keys
   would have to change them, though keys are permanent; or allow camelCase
   segments, which is a common style. Producers derive Go names from keys, so
   `priceLists` and `price_lists` would give one Go name: allowing both needs
   a collision check.
2. **Flag values.** Refuse any value, and a directive fails for writing what
   it means; accept `true` as well as no value; or also accept `false`. The
   fault to prevent is *any* value meaning true. `false` means the same as
   leaving the directive out, and is a trap for a reader who checks only that
   the directive is present.
3. **Leading and trailing slashes.** The draft didn't say. A path that lacks
   its leading slash answers at a path nobody meant. A trailing slash on a
   path other than the root makes `ServeMux` match the whole subtree.
4. **Q1, pairing pages and actions.** Pair by key suffix as a default, which
   is an implicit naming convention that a renamed key silently breaks; or
   keep one permission per route with `//h:perm` to pair them explicitly.
5. **Capitals in static segments.** `ServeMux` is case-sensitive, and URL
   builders always write the declared case, so they work; refusing them
   would change paths for no fault.

## Decision

Recommended for the freeze, applied to the brief now as clarifications:

1. A key segment matches `[a-z0-9][A-Za-z0-9_]*`: snake case and camelCase
   both work. Two keys of one package whose Go names come out the same are an
   error.
2. `view` and `search` take no value or `true`; any other value, `false`
   included, is an error.
3. A path starts with `/`, and only the root ends with one. The root is
   written `/`; the generator registers it as `{$}` under the prefix. The
   prefix starts with `/` and doesn't end with one, and a pattern is the
   prefix followed by the path.
4. Q1 keeps its default: one permission per route, paired only by an
   explicit `//h:perm`. How a grant screen groups them is the UI's business.
5. Capitals in static segments are allowed.

Every route is expressible: after the mechanical conversions, each one
compiles to a `ServeMux` pattern, and the only conflicts are the duplicates
the rules exist to catch. The kill criterion of M1.1 isn't met.

## Consequences

- The rules catch four kinds of fault: a duplicate, a dead parameter
  directive, a binding by a mismatched name, and a path that lacks its slash.
  The fixture of M2.1 builds each in a toy package.
- Brief §5.2 and §5.3 change as above. The grammar is still epistemer's to
  freeze.
- M5.2's comparison has to account for the declarations a check refuses,
  whose generated paths or bindings differ from the originals on purpose.
- [Review 0002](../reviews/0002-s1-census.md) checked this record.
