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

	"github.com/dop251/goja"

	"go-js-runtime/engine"
)

var version = "dev"

func main() {
	evalCode := flag.String("e", "", "run inline JavaScript code")
	timeout := flag.Duration("t", 0, "execution timeout (e.g. 5s, 200ms; 0 disables)")
	profilePath := flag.String("profile", "", "write a Goja pprof execution profile to file")
	showVersion := flag.Bool("v", false, "print version and exit")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `go-js-runtime — a pure Go JavaScript runtime (powered by Goja)

Usage:
  go-js-runtime <file.js>            Run a JavaScript file
  go-js-runtime -e "<code>"          Run inline JavaScript
  echo "<code>" | go-js-runtime      Run JavaScript from stdin
  go-js-runtime                      Start interactive REPL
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

	js := engine.New()
	if *timeout > 0 {
		js.SetTimeout(*timeout)
	}

	// 1. Inline eval mode: go-js-runtime -e "console.log(1 + 2)"
	if *evalCode != "" {
		js.SetArgs(append([]string{"go-js-runtime"}, flag.Args()...))
		res, err := js.Run(*evalCode, "<eval>")
		printResult(res, true)
		handleExitError(err, true)
		return
	}

	// 2. File mode: go-js-runtime script.js [args...]
	if flag.NArg() > 0 {
		js.SetArgs(append([]string{"go-js-runtime"}, flag.Args()...))
		res, err := js.RunFile(flag.Arg(0))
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

		res, err := js.Run(string(data), "<stdin>")
		printResult(res, false)
		handleExitError(err, true)
		return
	}

	// 4. Interactive REPL mode
	runREPL(js)
}

func runREPL(js *engine.Engine) {
	fmt.Println("go-js-runtime REPL (type .help for commands, .exit to quit)")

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
