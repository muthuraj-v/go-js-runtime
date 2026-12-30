# go-js-runtime

[![CI](https://github.com/muthuraj-v/go-js-runtime/actions/workflows/ci.yml/badge.svg)](https://github.com/muthuraj-v/go-js-runtime/actions/workflows/ci.yml)

I wanted to see how far I could get running JavaScript with just Go. No browser, no Chromium, no V8, no CGo.

It's a fun side project built on top of [Goja](https://github.com/dop251/goja) for now, with the runtime bits (timers, event loop, `fetch`, `http`, `fs`, `crypto`, `require`, Web globals, permissions, etc.) written in plain Go. The `engine/` package doesn't touch the terminal or any UI, so you can drop it into another Go app if you ever want to.

## Try it

Install with Go, grab a binary for Linux, macOS, or Windows from the [Releases](https://github.com/muthuraj-v/go-js-runtime/releases) page, or build it yourself:

```bash
go install github.com/muthuraj-v/go-js-runtime@latest
# or from source:
go build -o go-js-runtime .
```

Then run a file, pass a quick snippet, pipe something in, or open the REPL:

```bash
./go-js-runtime examples/hello.js
./go-js-runtime -e "const x = 21; console.log('hi', { x }); x * 2"
echo "console.log(10 + 20)" | ./go-js-runtime
./go-js-runtime
```

On Windows PowerShell:

```powershell
go build -o go-js-runtime.exe .
.\go-js-runtime.exe examples\hello.js
.\go-js-runtime.exe examples\http_server.js
.\go-js-runtime.exe examples\crypto_os_util.js
.\go-js-runtime.exe -t 200ms -e "while (true) {}"
.\go-js-runtime.exe
```

A few extra CLI flags that come in handy:

```bash
./go-js-runtime --sandbox script.js                              # block net, read, write, env
./go-js-runtime --allow-read=./data --allow-env=PATH script.js   # scoped permissions
./go-js-runtime --allow-net=api.github.com script.js             # allow only specific hosts
./go-js-runtime --seed 42 --now 2026-01-01T00:00:00Z script.js   # deterministic runs
./go-js-runtime --check script.js                                # syntax-check without running
./go-js-runtime --watch script.js                                # rerun on file or import changes
./go-js-runtime --test examples/tests                            # built-in *.test.js runner
./go-js-runtime --profile cpu.pprof script.js                    # pprof profile
```

There's also a tiny from-scratch JS interpreter (`minijs/`) you can play with and compare side by side against Goja:

```bash
./go-js-runtime --engine mini examples/minijs_modern.js
./go-js-runtime --compare examples/minijs_modern.js
```

The REPL supports multi-line input (`... ` while brackets, strings, or comments are open). Commands: `.help`, `.reset`, `.cancel`, `.exit`.

## What's in here

Besides running plain JS and ES6+ through Goja, it ships with:

- An event loop with `setTimeout`, `setInterval`, `clearTimeout`, `clearInterval`, `queueMicrotask`, and unhandled promise rejection tracking
- Top-level `await`, `fetch()` (with `AbortController` / `AbortSignal`), and `http.createServer`
- CommonJS `require()` plus basic ES module `import` / `export` (`.mjs` and `.js`) and source maps
- Built-in `fs` (sync + `fs.promises`), `path` (incl. `parse`/`format`), `process`, `os`, `crypto`, `util`, `Buffer`, `EventEmitter`, and `assert`
- Everyday Web globals like `URL`, `URLSearchParams`, `TextEncoder`/`TextDecoder`, `atob`/`btoa`, `performance.now()`, `crypto.randomUUID()`, and `structuredClone`
- Scoped permissions (`--sandbox`, `--allow-net`, `--allow-read`, `--allow-write`, `--allow-env`), deterministic `--seed`/`--now`, streaming output, `--check`, `--watch`, `--test`, and `--profile`
- Extra `console` helpers (`table`, `trace`, `time`/`timeEnd`, `count`, `assert`, `dir`) and code-frame error output

Run `go test ./...` to run the test suite (it also runs all scripts in `examples/`).

## More docs

- [docs/embedding.md](docs/embedding.md) — using `engine/` inside your own Go app
- [docs/roadmap.md](docs/roadmap.md) — roadmap, project layout, and Goja quirks I bumped into
- [docs/goja-limits.md](docs/goja-limits.md) — real Goja limits, stress tests, and Goja vs Node benchmarks
- [docs/minijs-vs-goja.md](docs/minijs-vs-goja.md) — how the scratch-built `minijs/` interpreter compares against Goja
- [CONTRIBUTING.md](CONTRIBUTING.md) — quick guide for PRs and adding examples

## License

[MIT](LICENSE)
