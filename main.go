package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/dop251/goja"

	"go-js-runtime/engine"
	"go-js-runtime/minijs"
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

func main() {
	evalCode := flag.String("e", "", "run inline JavaScript code")
	timeout := flag.Duration("t", 0, "execution timeout (e.g. 5s, 200ms; 0 disables)")
	engineName := flag.String("engine", "goja", "JavaScript engine to use: goja or mini")
	compare := flag.Bool("compare", false, "run code on both goja and mini and compare results")
	profilePath := flag.String("profile", "", "write a Goja pprof execution profile to file")
	showVersion := flag.Bool("v", false, "print version and exit")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `go-js-runtime — a pure Go JavaScript runtime (powered by Goja)

Usage:
  go-js-runtime <file.js>            Run a JavaScript file
  go-js-runtime -e "<code>"          Run inline JavaScript
  echo "<code>" | go-js-runtime      Run JavaScript from stdin
  go-js-runtime                      Start interactive REPL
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

	var runner jsRunner
	gojaEngine := engine.New()
	if *engineName == "mini" {
		runner = &miniAdapter{m: minijs.New()}
	} else {
		runner = gojaEngine
	}
	if *timeout > 0 {
		runner.SetTimeout(*timeout)
	}

	// 1. Inline eval mode: go-js-runtime -e "console.log(1 + 2)"
	if *evalCode != "" {
		if *engineName == "goja" {
			gojaEngine.SetArgs(append([]string{"go-js-runtime"}, flag.Args()...))
		}
		res, err := runner.Run(*evalCode, "<eval>")
		printResult(res, true)
		handleExitError(err, true)
		return
	}

	// 2. File mode: go-js-runtime script.js [args...]
	if flag.NArg() > 0 {
		if *engineName == "goja" {
			gojaEngine.SetArgs(append([]string{"go-js-runtime"}, flag.Args()...))
		}
		res, err := runner.RunFile(flag.Arg(0))
		printResult(res, false)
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
		printResult(res, false)
		handleExitError(err, true)
		return
	}

	// 4. Interactive REPL mode
	runREPL(runner, *engineName)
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

func runREPL(js jsRunner, engineName string) {
	fmt.Printf("go-js-runtime REPL [%s] (type .help for commands, .exit to quit)\n", engineName)

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			fmt.Println()
			break
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		switch line {
		case ".exit", "exit":
			return
		case ".reset":
			js.Reset()
			fmt.Println("VM reset.")
			continue
		case ".help":
			fmt.Println("Commands: .help, .reset, .exit")
			continue
		}

		res, err := js.Run(line, "<repl>")
		printResult(res, true)
		if err != nil {
			var exitErr *engine.ExitError
			if errors.As(err, &exitErr) {
				os.Exit(exitErr.Code)
			}
			fmt.Fprintln(os.Stderr, "Error:", engine.FormatError(err))
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "Input error:", err)
	}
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
