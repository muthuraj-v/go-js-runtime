# Roadmap & Goja Notes

This is the scratchpad for where `go-js-runtime` is headed and the real Goja quirks I've hit along the way.

---

## Step-by-Step Roadmap

### Phase 1 - CLI & Clean Engine
- [x] Wrap Goja inside `engine/` with `Run`, `RunFile`, `Reset`, and timeout support
- [x] Fix console formatting (single newlines, readable objects/arrays/null/undefined)
- [x] Build a simple CLI supporting file, `-e`, stdin, and REPL
- [x] Add basic unit tests and an example script
- [x] Run `go test ./...` and keep adding small scripts as I experiment

### Phase 2 - Real Runtime Features on Top of Goja
Goja is a JS engine, not a full runtime. Here's the runtime layer built directly in pure Go:
- [x] Event loop (task queue + microtask draining)
- [x] `setTimeout`, `setInterval`, `clearTimeout`, `clearInterval`, `queueMicrotask`
- [x] `Promise` handling + unhandled rejection tracking
- [x] Top-level `await`
- [x] `fetch()` backed by Go's `net/http` (`text()`, `json()`, `arrayBuffer()`, `headers.get()`, `AbortSignal`)
- [x] CommonJS `require()` module loader (`.js`, `.mjs`, `.json`, `index.js`, caching, circular modules, `node:` prefix)
- [x] Built-in `fs` (sync + `fs.promises`), `path`, and `process` (`argv`, `env`, `cwd`, `chdir`, `platform`, `arch`, `pid`, `exit`)
- [x] Extended `console.*` (`dir`, `assert`, `time`/`timeEnd`, `count`/`countReset`, `trace`, `table`)
- [x] Web standard globals (`URL`, `URLSearchParams`, `TextEncoder`/`TextDecoder`, `atob`/`btoa`, `AbortController`, `performance.now`, `crypto.randomUUID`, `crypto.getRandomValues`, `structuredClone`)
- [x] `Buffer` and `EventEmitter`
- [x] ES modules (`import`/`export`) and source maps support
- [x] Better stack traces / error formatting & optional `--profile` flag (via Goja's built-in profiler)

### Phase 3 - Hit Goja's Real Limits
- [x] Keep notes on what works smoothly, what's missing, and what gets slow ([docs/goja-limits.md](goja-limits.md))
- [x] Test bigger scripts and popular pure-JS snippets (`examples/stress_and_snippets.js`, `engine/limits_test.go`)
- [x] Explore optional TypeScript/JSX transpilation later (keeping pure Goja for now)
- [x] Decide which parts are worth keeping on Goja and which ones to write from scratch

### Phase 4 - Build My Own JS Pieces
- [x] Experiment with writing my own lexer, parser, AST, and interpreter/VM pieces for fun (`minijs/`)
- [x] Compare how my own code behaves against Goja (`--engine mini`, `--compare`, `engine/compare_test.go`, [docs/minijs-vs-goja.md](minijs-vs-goja.md))
- [x] Expand `minijs/` with `for`, `break`/`continue`, arrow functions (`=>`), `try`/`catch`/`finally`/`throw`, and template literals

### `v1.5.0` - Permissions, Determinism & CLI Upgrades
- [x] Permissions & sandboxing (`--sandbox`, `--allow-net`, `--allow-read`, `--allow-write`, `--allow-env`)
- [x] Deterministic `--seed <int64>` and `--now <RFC3339>`
- [x] Streaming `Output` (`io.Writer`), `--check`, `--watch`, `--test` runner, `assert` module
- [x] Multi-line REPL (`... ` prompt and `.cancel`)
- [x] `go install github.com/muthuraj-v/go-js-runtime@latest`

### Unreleased (`v1.6.0` work)
- [x] Scoped allowlist permissions (`--allow-net=host1,host2`, `--allow-read=./dir`, `--allow-write=./out`, `--allow-env=VAR`)
- [x] `http.createServer((req, res) => ...)` backed by Go's `net/http`
- [x] `crypto`, `os`, `util`, `path.parse`/`format`, and async `fs.promises` extras
- [x] 6 focused JS examples, [docs/embedding.md](embedding.md), and [CONTRIBUTING.md](../CONTRIBUTING.md)

---

## Notes & Goja Limits (Running Log)

- Goja gives you ES6+ language execution, not browser or Node APIs. Timers, `fetch`, `fs`, `path`, `process`, `require`, `Buffer`, `EventEmitter`, Web globals, and the event loop all had to be supplied from Go.
- Goja's `Runtime` and `vm.NewPromise()` resolve/reject functions are **not** goroutine-safe, so timers, async `fs`, and `net/http` run blocking work in background goroutines and post callbacks back to the single event-loop goroutine over a channel.
- Execution timeouts cover both synchronous loops (`vm.Interrupt(...)`) and async hangs (`context.WithTimeout` cancelling timers and in-flight HTTP requests).
- Unhandled promise rejections are caught with `vm.SetPromiseRejectionTracker(...)` and returned as an error (exit code `1`).
- Top-level `await` is detected using `goja.Parse` so normal scripts and REPL declarations stay completely untouched.
- Goja's `ast` package doesn't have `Import`/`Export` nodes yet, so `.mjs` and ESM-style `.js` files go through a lightweight pure-Go ESM to CommonJS transform in `engine/esm.go` (covers standard `import`/`export` forms; live mutable circular bindings are not supported).
- `go-sourcemap`'s `sourcemap.Parse` runs `url.Parse` on the filename, which breaks on Windows backslashes (`C:\...`). Passing `filepath.ToSlash(name)` to `RunScript` and `parser.ParseFile` keeps source maps working across all OSes.
- `StackFrame.Position().Filename` holds the source-mapped filename while `StackFrame.SrcName()` holds the compiled `.js` filename, so error formatting prefers `Position().Filename`.
- `process.exit(code)` uses `vm.Interrupt(&ExitError{Code: code})` so JS `try/catch` blocks cannot swallow it and callers of `engine` decide how to handle exit codes.
- Goja's `StartProfile` measures execution time (including blocking Go calls) in standard pprof format. Inspect profiles with `go tool pprof cpu.pprof`.

---

## Project Layout

```text
go-js-runtime/
├── main.go                       # CLI entrypoint (flags, streaming, check, watch, test, profile, compare)
├── repl.go                       # multi-line REPL with bracket/string tracking
├── watch.go                      # pure-Go polling --watch runner
├── repl_test.go                  # REPL multi-line completion tests
├── engine/
│   ├── engine.go                 # Goja VM wrapper, Run, RunFile, Reset, timeout, seed/now, streaming
│   ├── permissions.go            # Permissions struct & PermissionDeniedError
│   ├── assert.go                 # built-in assert module
│   ├── testrunner.go             # built-in *.test.js / *.test.mjs runner
│   ├── console.go                # console.* implementation & formatting
│   ├── eventloop.go              # single-goroutine event loop & microtask queue
│   ├── timers.go                 # setTimeout, setInterval, clear*, queueMicrotask
│   ├── rejections.go             # unhandled promise rejection tracker
│   ├── fetch.go                  # fetch() backed by net/http, promises & AbortSignal
│   ├── webglobals.go             # URL, TextEncoder/Decoder, atob/btoa, AbortController, crypto, structuredClone
│   ├── buffer.go                 # Buffer global & buffer module
│   ├── events.go                 # EventEmitter & events module
│   ├── toplevel_await.go         # top-level await detection via Goja parser
│   ├── esm.go                    # pure-Go ESM import/export -> CommonJS transform
│   ├── sourcemaps.go             # file-based & inline base64 source map loader
│   ├── errors.go                 # error formatting with source code frames
│   ├── builtins.go               # path (incl. parse/format), fs (sync + promises), and process
│   ├── stdlib.go                 # crypto, os, and util modules
│   ├── http_server.go            # http.createServer backed by net/http
│   ├── require.go                # CommonJS require() module loader
│   ├── engine_test.go            # core engine & console tests
│   ├── console_test.go           # console extras tests
│   ├── async_test.go             # event loop, timer, rejection & fetch tests
│   ├── runtime_test.go           # top-level await, builtins & require tests
│   ├── web_and_esm_test.go       # Web globals, Buffer, EventEmitter, ESM, source maps & errors tests
│   ├── features_test.go          # permissions, determinism, streaming, check, assert & test runner tests
│   ├── v16_test.go               # scoped perms, http.createServer, crypto, os, util & fs.promises tests
│   ├── limits_test.go            # Goja caveats, stack limit & benchmarks
│   ├── compare_test.go           # Goja vs minijs parity tests & benchmarks
│   └── examples_test.go          # runs every script in examples/
├── minijs/
│   ├── token.go                  # token types & keywords
│   ├── lexer.go                  # hand-written scanner (strings, templates, comments, line/col)
│   ├── ast.go                    # AST node structs
│   ├── parser.go                 # Pratt operator-precedence parser (arrows, for, try, templates)
│   ├── value.go                  # runtime values, equality & formatting
│   ├── eval.go                   # lexical env & tree-walking interpreter
│   └── minijs_test.go            # standalone minijs unit tests
├── examples/
│   ├── hello.js                  # quick sample script
│   ├── es6_features.js           # classes, Map/Set, Symbol, optional chaining
│   ├── closures_and_arrays.js    # closures, map/filter/reduce, recursion, JSON
│   ├── errors_and_stacks.js      # try/catch/finally, custom Error, stack traces
│   ├── timers_and_microtasks.js  # event loop ordering, interval & fetch demo
│   ├── modules_and_fs.js         # require(), path, process, fs, console extras
│   ├── web_globals.js            # Web globals, Buffer & EventEmitter demo
│   ├── stress_and_snippets.js    # LRU, CSV parser, diff, memo fib, matmul, async pool
│   ├── http_server.js            # ephemeral http.createServer + fetch round-trip
│   ├── crypto_os_util.js         # crypto hash/HMAC, os info, util & path.parse/format
│   ├── async_fs_promises.js      # fs.promises full temp-dir workflow
│   ├── permissions_demo.js       # --sandbox vs --allow-* demo
│   ├── determinism_demo.js       # --seed & --now demo
│   ├── minijs_demo.js            # shared ES5 demo on goja & mini
│   ├── minijs_modern.js          # shared for/arrow/try/template demo on goja & mini
│   ├── limits_probe.js           # checks which APIs exist vs missing
│   └── tests/
│       └── sample.test.js        # built-in --test runner example
├── docs/
│   ├── roadmap.md                # roadmap, notes & Goja quirks
│   ├── goja-limits.md            # measured Goja limits, benchmarks & keep-vs-rewrite matrix
│   ├── minijs-vs-goja.md         # minijs architecture, divergences & benchmark comparison
│   └── embedding.md              # embedding engine/ in Go apps
├── CONTRIBUTING.md
├── go.mod
├── LICENSE
└── README.md
```
