# Embedding `go-js-runtime` in Go

The `engine` package never touches `os.Stdin`, `os.Stdout`, or `os.Exit`, so you can drop it straight into another Go program.

```bash
go get github.com/muthuraj-v/go-js-runtime@latest
```

## Basic Example

```go
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/muthuraj-v/go-js-runtime/engine"
)

func main() {
	js := engine.New()
	js.SetTimeout(2 * time.Second)
	js.SetOutput(os.Stdout) // optional: stream console.* live

	res, err := js.Run(`
		console.log("hi from go");
		10 + 32;
	`, "hello.js")
	if err != nil {
		fmt.Fprintln(os.Stderr, engine.FormatError(err))
		return
	}
	fmt.Println("Returned:", res.Value)
}
```

## Sandboxing Untrusted Scripts

```go
js := engine.New()
js.SetPermissions(engine.Permissions{
	AllowNet:   true,
	NetHosts:   []string{"api.github.com"},
	AllowRead:  true,
	ReadPaths:  []string{"./data"},
	AllowWrite: false,
	AllowEnv:   true,
	EnvVars:    []string{"APP_MODE"},
})
```

Use `engine.NoPermissions()` to block everything, or `engine.AllPermissions()` (the default) to allow everything.

## Deterministic Execution

```go
js := engine.New()
js.SetSeed(42)
js.SetNow(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
```

## Syntax Checking & Running JS Tests

```go
if err := engine.CheckSyntax(`const x = await fetch("https://example.com");`, "app.js"); err != nil {
	fmt.Println("Syntax error:", err)
}

summary, err := js.RunTests([]string{"./examples/tests"})
fmt.Printf("Passed: %d, Failed: %d (err=%v)\n", summary.Passed, summary.Failed, err)
```

## Handling `process.exit(code)`

`process.exit(code)` returns an `*engine.ExitError` instead of terminating your Go host process:

```go
var exitErr *engine.ExitError
if errors.As(err, &exitErr) {
	os.Exit(exitErr.Code)
}
```
