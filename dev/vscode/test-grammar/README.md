# Grammar test fixture

`go.tmLanguage.json` is VS Code's Go grammar, copied from VS Code's built-in
`go` extension (MIT), which converts it from
[worlpaker/go-syntax](https://github.com/worlpaker/go-syntax) (MIT). The
handlers grammar is injected into it, so `src/test/grammar.test.ts`
tokenises directive lines with both, as VS Code does. Refresh it from a VS
Code install when Go's grammar changes.

The grammar is go-syntax's, under the MIT licence (Copyright (c) 2023
Furkan Ozalp); its notice is in `LICENSE` beside it.
