package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/dop251/goja"

	"github.com/muthuraj-v/go-js-runtime/engine"
	"github.com/muthuraj-v/go-js-runtime/minijs"
)

var version = "dev"

type jsRunner interface {
	Run(code, name string) (engine.Result, error)
	RunFile(path string) (engine.Result, error)
	Reset()
	SetTimeout(d time.Duration)
}

type miniAdapter struct {
	m *minijs.Engine
}

func (a *miniAdapter) Run(code, name string) (engine.Result, error) {
	r, err := a.m.Run(code, name)
	return engine.Result{Output: r.Output, Value: r.Value}, err
}

func (a *miniAdapter) RunFile(path string) (engine.Result, error) {
	r, err := a.m.RunFile(path)
	return engine.Result{Output: r.Output, Value: r.Value}, err
}

func (a *miniAdapter) Reset()                     { a.m.Reset() }
func (a *miniAdapter) SetTimeout(d time.Duration) { a.m.SetTimeout(d) }

type permFlag struct {
	set   bool
	allow bool
	items []string
}

func (p *permFlag) IsBoolFlag() bool { return true }

func (p *permFlag) String() string {
	if !p.set {
		return ""
	}
	if len(p.items) == 0 {
		return fmt.Sprint(p.allow)
	}
	return strings.Join(p.items, ",")
}

func (p *permFlag) Set(val string) error {
	p.set = true
	trimmed := strings.TrimSpace(val)
	switch strings.ToLower(trimmed) {
	case "", "true":
		p.allow = true
		return nil
	case "false":
		p.allow = false
		return nil
	default:
		p.allow = true
		for _, part := range strings.Split(trimmed, ",") {
			if item := strings.TrimSpace(part); item != "" {
				p.items = append(p.items, item)
			}
		}
		return nil
	}
}

func main() {
	evalCode := flag.String("e", "", "run inline JavaScript code")
	timeout := flag.Duration("t", 0, "execution timeout (e.g. 5s, 200ms; 0 disables)")
	engineName := flag.String("engine", "goja", "JavaScript engine to use: goja or mini")
	compare := flag.Bool("compare", false, "run code on both goja and mini and compare results")
	checkOnly := flag.Bool("check", false, "syntax-check JavaScript without executing")
	watch := flag.Bool("watch", false, "rerun file automatically when it or imported modules change")
	testMode := flag.Bool("test", false, "discover and run *.test.js / *.test.mjs test files")
	sandbox := flag.Bool("sandbox", false, "deny net, read, write, and env unless explicitly allowed")
	var allowNet, allowRead, allowWrite, allowEnv permFlag
	flag.Var(&allowNet, "allow-net", "allow network access (optionally =host1,host2)")
	flag.Var(&allowRead, "allow-read", "allow file reads (optionally =path1,path2)")
	flag.Var(&allowWrite, "allow-write", "allow file writes (optionally =path1,path2)")
	flag.Var(&allowEnv, "allow-env", "allow env vars (optionally =VAR1,VAR2)")
	seed := flag.Int64("seed", 0, "deterministic Math.random() seed")
	nowStr := flag.String("now", "", "freeze Date.now() / new Date() to an RFC3339 timestamp")
	profilePath := flag.String("profile", "", "write a Goja pprof execution profile to file")
	showVersion := flag.Bool("v", false, "print version and exit")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `go-js-runtime — a pure Go JavaScript runtime (powered by Goja)

Usage:
  go-js-runtime <file.js>            Run a JavaScript file
  go-js-runtime -e "<code>"          Run inline JavaScript
  echo "<code>" | go-js-runtime      Run JavaScript from stdin
  go-js-runtime                      Start interactive REPL (multi-line supported)
  go-js-runtime --check <file.js>    Syntax-check without executing
  go-js-runtime --watch <file.js>    Rerun when file or imports change
  go-js-runtime --test [paths...]    Run *.test.js / *.test.mjs files
  go-js-runtime --sandbox <file.js>  Block net, read, write, and env
  go-js-runtime --engine mini <file> Run on the experimental minijs interpreter
  go-js-runtime --compare <file>     Run on both goja and mini and compare output
  go-js-runtime --profile cpu.pprof  Write execution profile (use with go tool pprof)
  go-js-runtime -v                   Print version

Flags:
`)
		flag.PrintDefaults()
	}

	flag.Parse()

	if *showVersion {
		fmt.Printf("go-js-runtime %s\n", version)
		return
	}

	if *engineName != "goja" && *engineName != "mini" {
		fmt.Fprintf(os.Stderr, "Error: unknown engine %q (expected goja or mini)\n", *engineName)
		os.Exit(1)
	}

	visited := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})

	// Syntax-check mode (--check)
	if *checkOnly {
		runCheck(*evalCode, flag.Args())
		return
	}

	perms := engine.AllPermissions()
	if *sandbox || allowNet.set || allowRead.set || allowWrite.set || allowEnv.set {
		perms = engine.Permissions{
			AllowNet:   allowNet.allow,
			AllowRead:  allowRead.allow,
			AllowWrite: allowWrite.allow,
			AllowEnv:   allowEnv.allow,
			NetHosts:   allowNet.items,
			ReadPaths:  allowRead.items,
			WritePaths: allowWrite.items,
			EnvVars:    allowEnv.items,
		}
	}

	if *profilePath != "" {
		f, err := os.Create(*profilePath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error creating profile:", err)
			os.Exit(1)
		}
		if err := goja.StartProfile(f); err != nil {
			_ = f.Close()
			fmt.Fprintln(os.Stderr, "Error starting profile:", err)
			os.Exit(1)
		}
		defer func() {
			goja.StopProfile()
			_ = f.Close()
		}()
	}

	// Compare mode runs input on both Goja and minijs and prints MATCH/DIFF.
	if *compare {
		runCompare(*evalCode, flag.Args(), *timeout)
		return
	}

	gojaEngine := engine.New()
	gojaEngine.SetPermissions(perms)
	if visited["seed"] {
		gojaEngine.SetSeed(*seed)
	}
	if *nowStr != "" {
		t, err := time.Parse(time.RFC3339, *nowStr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: invalid --now timestamp %q (expected RFC3339): %v\n", *nowStr, err)
			os.Exit(1)
		}
		gojaEngine.SetNow(t)
	}
	if *timeout > 0 {
		gojaEngine.SetTimeout(*timeout)
	}
	// Stream console output live to stdout so long-running timers/scripts print immediately.
	gojaEngine.SetOutput(os.Stdout)

	// Built-in test runner (--test)
	if *testMode {
		targets := flag.Args()
		if len(targets) == 0 {
			targets = []string{"."}
		}
		summary, err := gojaEngine.RunTests(targets)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		if summary.Failed > 0 {
			os.Exit(1)
		}
		return
	}

	// Watch mode (--watch)
	if *watch {
		if flag.NArg() == 0 {
			fmt.Fprintln(os.Stderr, "Error: --watch requires a file path")
			os.Exit(1)
		}
		watchAndRun(gojaEngine, flag.Arg(0), flag.Args())
		return
	}

	var (
		runner   jsRunner
		streamed bool
	)
	if *engineName == "mini" {
		runner = &miniAdapter{m: minijs.New()}
		if *timeout > 0 {
			runner.SetTimeout(*timeout)
		}
	} else {
		runner = gojaEngine
		streamed = true
	}

	printModeResult := func(res engine.Result, showValue bool) {
		if !streamed && res.Output != "" {
			fmt.Print(res.Output)
		}
		if showValue && res.Value != "" {
			fmt.Println(res.Value)
		}
	}

	// 1. Inline eval mode: go-js-runtime -e "console.log(1 + 2)"
	if *evalCode != "" {
		if *engineName == "goja" {
			gojaEngine.SetArgs(append([]string{"go-js-runtime"}, flag.Args()...))
		}
		res, err := runner.Run(*evalCode, "<eval>")
		printModeResult(res, true)
		handleExitError(err, true)
		return
	}

	// 2. File mode: go-js-runtime script.js [args...]
	if flag.NArg() > 0 {
		if *engineName == "goja" {
			gojaEngine.SetArgs(append([]string{"go-js-runtime"}, flag.Args()...))
		}
		res, err := runner.RunFile(flag.Arg(0))
		printModeResult(res, false)
		handleExitError(err, true)
		return
	}

	// 3. Stdin pipe mode: echo "console.log('hi')" | go-js-runtime
	if stat, err := os.Stdin.Stat(); err == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error reading stdin:", err)
			os.Exit(1)
		}
		// Strip UTF-8 BOM if PowerShell or another tool added one.
		data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})

		res, err := runner.Run(string(data), "<stdin>")
		printModeResult(res, false)
		handleExitError(err, true)
		return
	}

	// 4. Interactive REPL mode (switch off double-printing since output streams live for goja)
	if streamed {
		gojaEngine.SetOutput(nil)
	}
	runREPL(runner, *engineName)
}

func runCheck(evalCode string, args []string) {
	var (
		code string
		name string
	)
	switch {
	case evalCode != "":
		code = evalCode
		name = "<eval>"
	case len(args) > 0:
		name = args[0]
		data, err := os.ReadFile(name)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		code = string(data)
	default:
		if stat, err := os.Stdin.Stat(); err == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				fmt.Fprintln(os.Stderr, "Error reading stdin:", err)
				os.Exit(1)
			}
			data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
			code = string(data)
			name = "<stdin>"
		} else {
			fmt.Fprintln(os.Stderr, "Error: --check requires a file, -e \"<code>\", or stdin")
			os.Exit(1)
		}
	}

	if err := engine.CheckSyntax(code, name); err != nil {
		fmt.Fprintln(os.Stderr, "Syntax error:", err)
		os.Exit(1)
	}
	fmt.Printf("OK: %s\n", name)
}

func runCompare(evalCode string, args []string, timeout time.Duration) {
	var (
		code     string
		name     string
		showVal  bool
		readFile bool
	)
	switch {
	case evalCode != "":
		code = evalCode
		name = "<eval>"
		showVal = true
	case len(args) > 0:
		name = args[0]
		readFile = true
	default:
		fmt.Fprintln(os.Stderr, "Error: --compare requires -e \"<code>\" or a file path")
		os.Exit(1)
	}

	runOne := func(r jsRunner) (engine.Result, error, time.Duration) {
		if timeout > 0 {
			r.SetTimeout(timeout)
		}
		start := time.Now()
		var (
			res engine.Result
			err error
		)
		if readFile {
			res, err = r.RunFile(name)
		} else {
			res, err = r.Run(code, name)
		}
		return res, err, time.Since(start)
	}

	gRes, gErr, gDur := runOne(engine.New())
	mRes, mErr, mDur := runOne(&miniAdapter{m: minijs.New()})

	fmt.Printf("=== goja (%s) ===\n", gDur.Round(time.Microsecond))
	printResult(gRes, showVal)
	if gErr != nil {
		fmt.Println("Error:", engine.FormatError(gErr))
	}

	fmt.Printf("=== mini (%s) ===\n", mDur.Round(time.Microsecond))
	printResult(mRes, showVal)
	if mErr != nil {
		fmt.Println("Error:", mErr)
	}

	bothOK := gErr == nil && mErr == nil
	if bothOK && gRes.Output == mRes.Output && (!showVal || gRes.Value == mRes.Value) {
		fmt.Println("Result: MATCH")
		return
	}
	fmt.Println("Result: DIFF")
	os.Exit(1)
}

func handleExitError(err error, exitOnErr bool) {
	if err == nil {
		return
	}
	var exitErr *engine.ExitError
	if errors.As(err, &exitErr) {
		os.Exit(exitErr.Code)
	}
	fmt.Fprintln(os.Stderr, "Error:", engine.FormatError(err))
	if exitOnErr {
		os.Exit(1)
	}
}

func printResult(res engine.Result, showValue bool) {
	if res.Output != "" {
		fmt.Print(res.Output)
	}
	if showValue && res.Value != "" {
		fmt.Println(res.Value)
	}
}
