# `minijs` vs Goja

`minijs/` is a standalone, pure-Go learning JavaScript interpreter written from scratch (standard library only, zero Goja imports). It sits alongside Goja in this repo behind `--engine mini` and `--compare` so you can compare both engines directly on the same snippet.

## Architecture

```text
source text -> Lexer (minijs/lexer.go)
            -> Tokens (minijs/token.go)
            -> Pratt Parser (minijs/parser.go)
            -> AST (minijs/ast.go)
            -> Tree-Walking Evaluator (minijs/eval.go + minijs/value.go)
```

Every piece is intentionally small and readable so you can trace a line of JS all the way from raw bytes to its runtime value.

## What Matches Goja (`TestCompareGojaAndMiniJSParity`)

- Arithmetic, operator precedence, parentheses, unary `-`/`+`/`!`
- String concatenation (`"go" + "-" + 2026`), `NaN`, `Infinity`
- Strict (`===`/`!==`) and loose (`==`/`!=`) equality, including `null == undefined`
- `typeof` (`number`, `string`, `boolean`, `object` including `typeof null`, `undefined`, `function`)
- `let`, `const` (enforces reassignment error), `var`
- Lexical closures (`makeCounter`, `makeAdder`) and recursion (`fib`)
- `if` / `else`, `while` loops, single-statement and block bodies
- Arrays & objects (literals, `.length`, member access, index get/set, sorted JSON output)
- `console.log`, persistent REPL state + `Reset()`, call-stack limit, and execution timeout

## Known Divergences (`TestCompareKnownDivergences`)

- No ES6 `class`, arrow functions (`=>`), `try`/`catch`, destructuring, template literals, `for` loops, or hoisting
- No event loop, timers, `Promise`, `fetch`, `require`, `fs`, or Web globals
- Tree-walking AST evaluation (no bytecode compilation yet)

## Cold-Start Benchmark: Fresh VM + Run

Run it yourself with:

```bash
go test -run=^$ -bench="BenchmarkCompare" -benchmem -benchtime=500ms ./engine
```

Measured on `windows/amd64` (`Intel(R) Core(TM) i7-10610U CPU @ 1.80GHz`):

| Benchmark (includes `New()`) | Goja (`ms/op`) | Goja Alloc | `minijs` (`ms/op`) | `minijs` Alloc |
| --- | ---: | --- | ---: | --- |
| `Fib15` (recursive calls) | `0.786 ms` | `232 KB / 3,232 allocs` | `1.214 ms` | `720 KB / 20,764 allocs` |
| `Loop` (1,000 iterations) | `0.763 ms` | `304 KB / 6,918 allocs` | `0.434 ms` | `98 KB / 6,047 allocs` |

**Why `minijs` beat Goja on the fresh-VM loop:** each benchmark iteration creates a brand-new `engine.New()`, which sets up `console`, timers, `fetch`, `fs`, `path`, `process`, Web globals, `Buffer`, and `EventEmitter`. `minijs.New()` only registers `console.log`. On deeper recursion (`Fib15`), Goja's bytecode VM pulls ahead cleanly with ~6x fewer allocations.

## Next Fun Idea (Optional)

If you ever want to push `minijs/` further, the next natural step is replacing the tree-walker in `eval.go` with a small stack-based bytecode compiler + VM and re-running `BenchmarkCompare`.
