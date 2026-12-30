# Goja Real Limits & Benchmark Notes

Measured directly against `github.com/dop251/goja v0.0.0-20260906210903-70ad66ec7ce4` using `engine/limits_test.go` and `examples/stress_and_snippets.js` on Windows (`windows/amd64`, `Intel(R) Core(TM) i7-10610U CPU @ 1.80GHz`).

## What Works Smoothly

- Core ES5.1 and most ES6+ syntax: classes, destructuring, spread/rest, arrow functions, `Map`/`Set`, `Symbol`, optional chaining (`?.`), nullish coalescing (`??`), generators (`function*`), `BigInt`, `Proxy`, `WeakMap`, `Promise`, `async`/`await`, `AggregateError`
- `RegExp` lookbehind (`(?<=a)b` -> `true`)
- Larger real-world pure-JS patterns in `examples/stress_and_snippets.js` (LRU cache, CSV parser with quoted fields, deep object diff, memoized Fibonacci, 20x20 matrix multiply, async concurrency pool) all pass in ~20ms
- `vm.SetMaxCallStackSize(64)` stops runaway recursion cleanly with `StackOverflowError`, and the VM recovers afterwards (`2 + 2 === 4`)
- Built-in pprof execution profiling (`--profile`) and source maps (`parser.WithSourceMapLoader`)

## Confirmed Gaps & Quirks

Verified by `go test -v -run TestGojaKnownCaveatsAndMissingAPIs ./engine`:

| Area | Observed Result | Notes |
| --- | --- | --- |
| `JSON.parse('"\uD800"')` | `"fffd"` (spec expects `"d800"`) | Uses Go's UTF-8 decoder, replacing unpaired UTF-16 surrogates |
| `Date.UTC` extreme overflow | `29256` (spec expects `29312`) | Go integer epoch math overflows on huge arguments |
| Missing ES globals | `Intl`, `WeakRef`, `FinalizationRegistry`, `SharedArrayBuffer`, `Atomics` are `undefined` | `AggregateError` is present |
| Native ES modules | `goja.Parse` fails on `export const x = 1;` (`Unexpected reserved word`) | Handled by our pure-Go ESM-to-CJS transform in `engine/esm.go` |
| Runtime APIs | No event loop, timers, `fetch`, `fs`, `path`, `process`, `Buffer`, `EventEmitter`, or Web globals | All supplied in pure Go inside `engine/` |
| Concurrency | Not goroutine-safe (`Runtime` and `vm.NewPromise()` callbacks) | Solved via single-goroutine channel event loop |
| Windows source maps | `go-sourcemap` fails `url.Parse` on backslashes (`C:\...`) | Fixed by normalizing script names with `filepath.ToSlash` |

## Benchmarks: Goja vs Node.js v24.14.0 (Local)

Run Goja benchmarks yourself anytime (no Node needed):

```bash
go test -run=^$ -bench="Benchmark(Fib20|JSONRoundTrip|ObjectAlloc|ArrayMapFilter)" -benchmem -benchtime=500ms ./engine
```

Measured on the same machine (`Intel(R) Core(TM) i7-10610U CPU @ 1.80GHz`):

| Benchmark | Goja (`ms/op`) | Goja Alloc | Node.js v24 (`ms/op`) | Ratio |
| --- | ---: | --- | ---: | ---: |
| `Fib20` (recursive) | `3.697 ms` | `3,108 B / 47 allocs` | `0.079 ms` | ~47x |
| `JSONRoundTrip` (200 objects) | `0.642 ms` | `384 KB / 8,671 allocs` | `0.084 ms` | ~7.6x |
| `ObjectAlloc` (5,000 objects) | `4.606 ms` | `3.15 MB / 64,022 allocs` | `0.005 ms` | ~1000x |
| `ArrayMapFilter` (2,000 ints) | `1.383 ms` | `239 KB / 14,141 allocs` | `0.039 ms` | ~35x |

**Takeaway:** Goja shines when Go does the heavy lifting (I/O, JSON, HTTP, orchestration) and scripts are glue/logic. It falls far behind V8 JIT on hot loops that allocate thousands of short-lived JS objects — V8 escape analysis eliminates those allocations entirely while Goja allocates on the Go heap.

## Where Pure Go Wins (vs Node.js v24.14.0)

Pure-JS CPU loops aren't the reason to pick a pure-Go runtime. Measured on the same Windows machine (`windows/amd64`, `Intel(R) Core(TM) i7-10610U CPU @ 1.80GHz`):

| Metric | `go-js-runtime` | Node.js v24.14.0 | Notes |
| --- | ---: | ---: | --- |
| Binary size (`CGO_ENABLED=0 -trimpath -ldflags="-s -w"`) | `15.94 MB` | `87.15 MB` | **5.5x smaller** single static exe |
| Cold startup (`-e "console.log('hi')"`, median of 15) | `17.68 ms` | `60.89 ms` | **3.4x faster** startup |
| Peak working set (`setTimeout(..., 200)`) | `10.56 MB` | `32.72 MB` | **3.1x lower** RAM |
| 16 parallel isolated VMs (fresh `New()` on goroutines) | `7.84 ms` | `145.34 ms` | **18.5x faster** than 16 `worker_threads` (`1.13 ms` with `engine.Pool`) |
| `crypto.createHash("sha256")` on 4 MB `Buffer` | `11.06 ms` | `8.68 ms` | Node OpenSSL wins ~1.27x (honest!) |

### `engine/` Speedups (Before -> After)

Measured with `go test -run=^$ -bench="Benchmark(EngineNew|PoolReuse|RunFileRepeated|BufferAndExtractBytes|CryptoSHA256_4MB|MultiVM)" -benchmem -benchtime=500ms ./engine`:

| Optimization | Before | After | Change |
| --- | --- | --- | --- |
| Precompiled `EventEmitter` + skip unused source maps (`EngineNew`) | `1.108 ms` / `5,110 allocs` | `1.012 ms` / `3,857 allocs` | -25% allocs |
| Shared `*goja.Program` cache (`RunFileRepeated` + `require`) | `1.271 ms` / `5,495 allocs` | `0.892 ms` / `3,967 allocs` | **1.42x faster** |
| O(1) `extractBytes` + direct `Buffer` slice (`BufferAndExtractBytes`) | `1.133 ms` / `13,101 allocs` | `0.078 ms` / `384 allocs` | **14.5x faster**, -97% allocs |
| Fast `extractBytes` + direct `wrapBuffer` (`CryptoSHA256_4MB`) | `333.38 ms` / `4,194,343 allocs` | `11.06 ms` / `136 allocs` | **30.1x faster**, -99.997% allocs |
| Opt-in `engine.Pool` + `Compile` / `RunProgram` | — | `2.57 us` / `17 allocs` | ~394x faster than `New()` |

Key detail: before the `extractBytes` fast path, hashing a 4 MB `Buffer` looped with `obj.Get(strconv.Itoa(i))` once per byte — literally 4,194,343 allocations. Slicing the backing `ArrayBuffer` with `byteOffset`/`byteLength` drops it to 136 allocations total.

## Optional TypeScript / JSX Evaluation

Keeping `go.mod` strictly pure Go + Goja for now (no extra dependency):

- **Option 1 — Add `github.com/evanw/esbuild/pkg/api` later:** Fast Go library, strips TypeScript/JSX and emits source maps directly into Goja's built-in sourcemap loader. Downside: adds a large dependency and bundles an external binary/service architecture.
- **Option 2 — Stay pure Goja:** Zero extra deps, ~10 MB single binary, clean cross-OS builds with `CGO_ENABLED=0`.

Decision: **keep pure Goja for now** and revisit TS/JSX only if a future project actually needs it.

## Decision: What to Keep on Goja vs Write From Scratch

| Layer | Decision | Why |
| --- | --- | --- |
| ES5.1 / ES6+ bytecode VM, `RegExp`, `Promise`, sourcemaps, profiler | **Keep on Goja** | Years of TC39 test262 compliance that would take ages to match |
| Runtime layer (event loop, timers, `fetch`, `fs`, `path`, `process`, `require`, `Buffer`, `EventEmitter`, Web globals) | **Own in Go (`engine/`)** | Small, readable, idiomatic Go code with zero `goja_nodejs` black box |
| Learning interpreter (`lexer`, `parser`, `AST`, `eval`) | **Write from scratch (`minijs/`)** | Fun hands-on way to understand how JS engines work internally (Phase 4) |
