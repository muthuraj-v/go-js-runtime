# Contributing

Thanks for checking out `go-js-runtime`! It's a fun, pure-Go learning project, so keeping things small, readable, and dependency-light matters most.

## Ground Rules

- Pure Go only (standard library + Goja). Avoid extra third-party deps unless there's a really good reason.
- Keep `engine/` decoupled from terminal I/O and `os.Exit`.
- Keep `minijs/` standalone with zero Goja imports.
- One small, clear commit per change.

## Local Setup & Checks

```bash
go test -v ./...
go vet ./...
gofmt -l .
go build -o go-js-runtime .
```

## Easy Ways to Contribute

- Drop a fun sample script into `examples/` (`go test ./...` runs it automatically).
- Add tests under `engine/` or `minijs/`.
- Improve docs or add notes about real Goja quirks you hit in [docs/goja-limits.md](docs/goja-limits.md).

Open a PR with a short note explaining what changed and how you tested it!
