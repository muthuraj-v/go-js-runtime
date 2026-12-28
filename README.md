# go-js-runtime

[![CI](https://github.com/muthuraj-v/go-js-runtime/actions/workflows/ci.yml/badge.svg)](https://github.com/muthuraj-v/go-js-runtime/actions/workflows/ci.yml)

A reusable JavaScript runtime and CLI built in **pure Go** — no browser, no Chromium, no V8/CGo.

It starts on top of [Goja](https://github.com/dop251/goja) on purpose: first push everything Goja can do, hit its real limits firsthand, and build the missing runtime APIs one by one in Go. The `engine/` package stays completely separate from `main.go` (no `os.Stdout` or CLI logic inside the runtime) so it can be embedded cleanly in any other Go project.

---

## What Works Right Now

- Pure Go CLI (standard library + Goja only)
- Run a `.js`/`.mjs` file (with script arguments in `process.argv`), inline code with `-e`, piped stdin, or interactive REPL
- Single-goroutine event loop with `setTimeout`, `setInterval`, `clearTimeout`, `clearInterval`, and `queueMicrotask`
- Unhandled promise rejection tracking (exits with code `1` when a rejection isn't caught)
- Top-level `await` (via Goja's parser; normal scripts and REPL state stay untouched)
- `fetch(url, options?)` backed by Go's `net/http` (`ok`, `status`, `statusText`, `url`, `headers.get()`, `text()`, `json()`, `arrayBuffer()`, `signal`)
- Web standard globals: `URL`, `URLSearchParams`, `TextEncoder`, `TextDecoder`, `atob`, `btoa`, `AbortController`, `AbortSignal`, `performance.now()`, `crypto.randomUUID()`, `crypto.getRandomValues()`, `structuredClone`
- `Buffer` (global + `require("buffer")`) and `EventEmitter` (`require("events")`)
- CommonJS `require()` (built-ins, `node:` prefix, relative `.js`/`.mjs`/`.json`/`index.js`, caching, circular modules)
- Pure-Go ES module subset (`import`/`export` in `.mjs` and ESM-style `.js` files)
- Source maps (relative `.map` files and inline base64 data URLs)
- Built-in `fs` (sync + `fs.promises`), `path`, and `process` (`argv`, `env`, `cwd`, `chdir`, `platform`, `arch`, `pid`, `exit`)
- `console.log`, `info`, `warn`, `error`, `clear`, `dir`, `assert`, `time`/`timeEnd`, `count`/`countReset`, `trace`, `table`
- Readable error output with source code frames and column caret (`^`)
- Optional execution timeout (`-t 5s`) for both sync loops and hung async operations
- Optional execution profiler (`--profile cpu.pprof`) using Goja's built-in pprof profiler
- Version flag (`-v`) and unit tests (including auto-running every script in `examples/`)

---

## Quick Start

Grab a prebuilt binary for **Linux, macOS, or Windows** from the [Releases](https://github.com/muthuraj-v/go-js-runtime/releases) page, or build it from source with Go:

```bash
go build -o go-js-runtime .
```

Try it out:

```bash
# 1. Run a file
./go-js-runtime examples/hello.js

# 2. Run inline JavaScript
./go-js-runtime -e "const x = 21; console.log('hi', { x }); x * 2"

# 3. Pipe from stdin
echo "console.log(10 + 20)" | ./go-js-runtime

# 4. Profile a script and inspect with Go's pprof tool
./go-js-runtime --profile cpu.pprof -e "let s = 0; for (let i = 0; i < 1e6; i++) s += i; console.log(s);"
go tool pprof cpu.pprof

# 5. Start the REPL
./go-js-runtime
```

On Windows PowerShell:

```powershell
go build -o go-js-runtime.exe .
.\go-js-runtime.exe examples\hello.js
.\go-js-runtime.exe examples\timers_and_microtasks.js
.\go-js-runtime.exe examples\modules_and_fs.js
.\go-js-runtime.exe examples\web_globals.js
.\go-js-runtime.exe -e "const x = 21; console.log('hi', { x }); x * 2"
"console.log(10 + 20)" | .\go-js-runtime.exe
.\go-js-runtime.exe -t 200ms -e "while (true) {}"
.\go-js-runtime.exe
```

Inside the REPL:

- `.help` — list commands
- `.reset` — wipe the VM and start fresh
- `.exit` — quit

---

## Project Structure

```text
go-js-runtime/
├── main.go                       # CLI entrypoint (file, -e, stdin, REPL, --profile, -v)
├── engine/
│   ├── engine.go                 # Goja VM wrapper, Run, RunFile, Reset, timeout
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
│   ├── builtins.go               # path, fs (sync + promises), and process
│   ├── require.go                # CommonJS require() module loader
│   ├── engine_test.go            # core engine & console tests
│   ├── console_test.go           # console extras tests
│   ├── async_test.go             # event loop, timer, rejection & fetch tests
│   ├── runtime_test.go           # top-level await, builtins & require tests
│   ├── web_and_esm_test.go       # Web globals, Buffer, EventEmitter, ESM, source maps & errors tests
│   └── examples_test.go          # runs every script in examples/
├── examples/
│   ├── hello.js                  # quick sample script
│   ├── es6_features.js           # classes, Map/Set, Symbol, optional chaining
│   ├── closures_and_arrays.js    # closures, map/filter/reduce, recursion, JSON
│   ├── errors_and_stacks.js      # try/catch/finally, custom Error, stack traces
│   ├── timers_and_microtasks.js  # event loop ordering & interval demo
│   ├── modules_and_fs.js         # require(), path, process, fs, console extras
│   ├── web_globals.js            # Web globals, Buffer & EventEmitter demo
│   └── limits_probe.js           # checks which APIs exist vs missing
├── go.mod
├── LICENSE
└── README.md
```

---

## Step-by-Step Roadmap

### Phase 1 — CLI & Clean Engine
- [x] Wrap Goja inside `engine/` with `Run`, `RunFile`, `Reset`, and timeout support
- [x] Fix console formatting (single newlines, readable objects/arrays/null/undefined)
- [x] Build a simple CLI supporting file, `-e`, stdin, and REPL
- [x] Add basic unit tests and an example script
- [x] Run `go test ./...` and keep adding small scripts as I experiment

### Phase 2 — Real Runtime Features on Top of Goja
Goja is a JS engine, not a full runtime. Here's the runtime layer built directly in pure Go:
- [x] Event loop (task queue + microtask draining)
- [x] `setTimeout`, `setInterval`, `clearTimeout`, `clearInterval`, `queueMicrotask`
- [x] `Promise` handling + unhandled rejection tracking
- [x] Top-level `await`
- [x] `fetch()` backed by Go's `net/http` (with `text()`, `json()`, `arrayBuffer()`, `headers.get()`, and `AbortSignal`)
- [x] CommonJS `require()` module loader (`.js`, `.mjs`, `.json`, `index.js`, caching, circular modules, `node:` prefix)
- [x] Built-in `fs` (sync + `fs.promises`), `path`, and `process` (`argv`, `env`, `cwd`, `chdir`, `platform`, `arch`, `pid`, `exit`)
- [x] Extended `console.*` (`dir`, `assert`, `time`/`timeEnd`, `count`/`countReset`, `trace`, `table`)
- [x] Web standard globals (`URL`, `URLSearchParams`, `TextEncoder`/`TextDecoder`, `atob`/`btoa`, `AbortController`, `performance.now`, `crypto.randomUUID`, `crypto.getRandomValues`, `structuredClone`)
- [x] `Buffer` and `EventEmitter`
- [x] ES modules (`import`/`export`) and source maps support
- [x] Better stack traces / error formatting & optional `--profile` flag (via Goja's built-in profiler)

### Phase 3 — Hit Goja's Real Limits
- [ ] Keep notes on what works smoothly, what's missing, and what gets slow
- [ ] Test bigger scripts and popular pure-JS snippets
- [ ] Explore optional TypeScript/JSX transpilation later (keeping pure Goja for now)
- [ ] Decide which parts are worth keeping on Goja and which ones to write from scratch

### Phase 4 — Build My Own JS Pieces
- [ ] Experiment with writing my own lexer, parser, AST, and interpreter/VM pieces for fun
- [ ] Compare how my own code behaves against Goja

---

## Notes & Goja Limits (Running Log)

- Goja gives you ES6+ language execution, not browser or Node APIs — timers, `fetch`, `fs`, `path`, `process`, `require`, `Buffer`, `EventEmitter`, Web globals, and the event loop all have to be supplied by Go.
- Goja's `Runtime` and `vm.NewPromise()` resolve/reject functions are **not** goroutine-safe, so timers, async `fs`, and `net/http` do blocking work in background goroutines and post callbacks back to the single event-loop goroutine over a channel.
- Execution timeouts cover both synchronous loops (`vm.Interrupt(...)`) and async hangs (`context.WithTimeout` cancelling timers and in-flight HTTP requests).
- Unhandled promise rejections are caught with `vm.SetPromiseRejectionTracker(...)` and returned as an error (exit code `1`).
- Top-level `await` is detected using `goja.Parse` so normal scripts and REPL declarations stay completely untouched.
- Goja's `ast` package does not have `Import`/`Export` nodes yet, so `.mjs` and ESM-style `.js` files go through a lightweight pure-Go ESM→CommonJS transform in `engine/esm.go` (handles standard `import`/`export` forms; live mutable circular bindings are not supported).
- `process.exit(code)` uses `vm.Interrupt(&ExitError{Code: code})` so JS `try/catch` blocks cannot swallow it and callers of `engine` decide how to handle exit codes.
- Goja's `StartProfile` measures execution time (including blocking Go calls) in standard pprof format — inspect profiles with `go tool pprof`.

---

## Releases

Pushing a SemVer tag starting with `v` triggers GitHub Actions to run tests, build binaries for Linux/macOS/Windows (`amd64` and `arm64`), generate `checksums.txt`, and publish a GitHub Release with release notes:

```bash
git tag -a v1.2.0 -m "Release v1.2.0"
git push origin v1.2.0
```

---

## License

This project is licensed under the [MIT License](LICENSE).
