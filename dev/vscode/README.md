# handlers (neozp)

VS Code extension for `github.com/epistemer/handlers` (`//h:` route directives in Go files).

## Features

- **Diagnostics, completion, hover, and go-to-definition** via `handlers lsp`
  (syntax pass on open/change, syntax + type pass on save).
- **Syntax highlighting** (TextMate grammar injected into `source.go`):
  `//h:<name> <value>` for `key`, `method`, `path`, `desc`, `auth`, `perm`,
  `view`, `search` and `body`; `//h:param <name> [from <key>] [label <text>]`
  and `//h:perm <key> from <package>`, with `from` and `label` as keywords,
  also while a line is still being typed.

## Starting the server

The server starts the first time a Go file opens whose module can run it,
tried in this order (the same as the agent hooks in `dev/claude-plugin`):

1. `go tool handlers lsp`, in the file's own module (the nearest `go.mod`),
   when that module declares the tool:

   ```sh
   go get -tool github.com/epistemer/handlers/cmd/handlers
   ```

2. `handlers lsp`, when `handlers` is on your `PATH`.

Otherwise the extension stays off for that module and writes one line to the
**handlers** output channel; highlighting still works. It looks again when a
`go.mod` changes or when a Go file from another module opens. A server that
stops is not restarted in a loop: reload the window after fixing what the
output channel says.

## Extension Settings

- `handlers.command`: Command and arguments used to run the language server
  (default `["go", "tool", "handlers", "lsp"]`). When you set it, it is run
  as written, in the file's module, without the search above.
