# go-js-runtime

[![CI](https://github.com/muthuraj-v/go-js-runtime/actions/workflows/ci.yml/badge.svg)](https://github.com/muthuraj-v/go-js-runtime/actions/workflows/ci.yml)

I'm building a JavaScript runtime in **pure Go** — no browser, no Chromium, no V8/CGo. Just Go, curiosity, and a fun side project.

Right now it sits on top of [Goja](https://github.com/dop251/goja) on purpose. First I want to run everything Goja can already do, hit its real limits myself, and then build the missing runtime features one by one (timers, event loop, `fetch`, `fs`, `require`, etc.). Later on, the plan is to plug the same `engine/` package into a **RunJS-style desktop editor using Wails v3**.

That's also why the `engine/` package stays completely separate from the CLI in `main.go` — no `os.Stdout`, no UI code inside the engine.

---

## What Works Right Now

- Pure Go CLI (just the standard library + Goja)
- Run a `.js` file
- Run inline code with `-e`
- Pipe code in from stdin
- Interactive REPL (keeps variables alive until you type `.reset` or `.exit`)
- `console.log`, `console.info`, `console.warn`, `console.error`, `console.clear`
- Optional execution timeout (`-t 5s`) so an accidental `while (true) {}` won't hang your terminal
- Unit tests for the engine

---

## Quick Start

Grab a prebuilt binary for **Linux, macOS, or Windows** from the [Releases](https://github.com/muthuraj-v/go-js-runtime/releases) page, or build it from source with Go:

```bash
go build -o go-js-runtime .
```

Try all four modes:

```bash
# 1. Run a file
./go-js-runtime examples/hello.js

# 2. Run inline JavaScript
./go-js-runtime -e "const x = 21; console.log('hi', { x }); x * 2"

# 3. Pipe from stdin
echo "console.log(10 + 20)" | ./go-js-runtime

# 4. Start the REPL
./go-js-runtime
```

On Windows PowerShell:

```powershell
go build -o go-js-runtime.exe .
.\go-js-runtime.exe examples\hello.js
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
├── main.go                       # CLI entrypoint (file, -e, stdin, REPL, -v)
├── engine/
│   ├── engine.go                 # Goja VM wrapper, Run, RunFile, Reset, timeout
│   ├── console.go                # console.* implementation & value formatting
│   ├── eventloop.go              # single-goroutine event loop & microtask queue
│   ├── timers.go                 # setTimeout, setInterval, clear*, queueMicrotask
│   ├── rejections.go             # unhandled promise rejection tracker
│   ├── fetch.go                  # fetch() backed by net/http & vm.NewPromise()
│   ├── engine_test.go            # core engine & console unit tests
│   ├── async_test.go             # event loop, timer, rejection & fetch tests
│   └── examples_test.go          # runs every script in examples/
├── examples/
│   ├── hello.js                  # quick sample script
│   ├── es6_features.js           # classes, Map/Set, Symbol, optional chaining
│   ├── closures_and_arrays.js    # closures, map/filter/reduce, recursion, JSON
│   ├── errors_and_stacks.js      # try/catch/finally, custom Error, stack traces
│   ├── timers_and_microtasks.js  # event loop ordering & interval demo
│   └── limits_probe.js           # checks which APIs exist vs missing
├── go.mod
├── LICENSE
└── README.md
```

---

## Step-by-Step Roadmap

### Phase 1 — CLI & Clean Engine (Now)
- [x] Wrap Goja inside `engine/` with `Run`, `RunFile`, `Reset`, and timeout support
- [x] Fix console formatting (single newlines, readable objects/arrays/null/undefined)
- [x] Build a simple CLI supporting file, `-e`, stdin, and REPL
- [x] Add basic unit tests and an example script
- [x] Run `go test ./...` and keep adding small scripts as I experiment

### Phase 2 — Real Runtime Features on Top of Goja
Goja is a JS engine, not a full runtime like Node or Deno. Next step is building the stuff it doesn't ship with:
- [x] Event loop (task queue + microtask draining)
- [x] `setTimeout`, `setInterval`, `clearTimeout`, `clearInterval`, `queueMicrotask`
- [x] Check how `Promise` and `async`/`await` behave with our event loop (plus unhandled rejection tracking)
- [x] `fetch()` backed by Go's `net/http` (with `text()`, `json()`, `arrayBuffer()`, and case-insensitive `headers.get()`)
- [ ] Module loading (`require()` first, then look at ES modules)
- [ ] Basic `fs` (read/write files) and `process` (`argv`, `env`, `cwd`, `exit`)
- [ ] Better stack traces / error formatting

### Phase 3 — Hit Goja's Real Limits
- [ ] Keep notes on what works smoothly, what's missing, and what gets slow
- [ ] Test bigger scripts and popular pure-JS snippets
- [ ] Decide which parts are worth keeping on Goja and which ones I want to write myself

### Phase 4 — RunJS-Style Desktop Editor (Wails v3)
- [ ] Wrap `engine/` inside a Wails v3 desktop app
- [ ] Editor on the left, live output on the right
- [ ] Auto-run as you type (with timeout so loops don't freeze the UI)
- [ ] Show console logs and expression results side by side
- [ ] Tabs / saved scratchpads

### Phase 5 — Build My Own JS Pieces
- [ ] Experiment with writing my own lexer, parser, AST, and interpreter/VM pieces for fun
- [ ] Compare how my own code behaves against Goja

---

## Notes & Goja Limits (Running Log)

As I bump into real limitations or weird quirks, I'll jot them down here:

- Goja gives you ES6+ language execution, not browser or Node APIs — `setTimeout`, `fetch`, `fs`, and the event loop all have to be supplied by Go.
- Goja's `Runtime` and `vm.NewPromise()` resolve/reject functions are **not** goroutine-safe, so timers and `net/http` do their blocking work in background goroutines and send callbacks back to the single event-loop goroutine over a channel.
- Execution timeouts cover both synchronous loops (`vm.Interrupt(...)`) and async hangs (`context.WithTimeout` cancelling timers and in-flight HTTP requests).
- Unhandled promise rejections are caught with `vm.SetPromiseRejectionTracker(...)` and returned as an error (exit code `1`), matching Node 15+.

---

## Releases

Pushing a SemVer tag starting with `v` triggers GitHub Actions to run tests, build binaries for Linux/macOS/Windows (`amd64` and `arm64`), generate `checksums.txt`, and publish a GitHub Release with release notes:

```bash
git tag -a v1.0.1 -m "Release v1.0.1"
git push origin v1.0.1
```

---

## License

This project is licensed under the [MIT License](LICENSE).
