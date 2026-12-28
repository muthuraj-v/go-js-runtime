package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"go-js-runtime/engine"
)

var version = "dev"

func main() {
	evalCode := flag.String("e", "", "run inline JavaScript code")
	timeout := flag.Duration("t", 0, "execution timeout (e.g. 5s, 200ms; 0 disables)")
	showVersion := flag.Bool("v", false, "print version and exit")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `go-js-runtime — a pure Go JavaScript runtime (powered by Goja)

Usage:
  go-js-runtime <file.js>            Run a JavaScript file
  go-js-runtime -e "<code>"          Run inline JavaScript
  echo "<code>" | go-js-runtime      Run JavaScript from stdin
  go-js-runtime                      Start interactive REPL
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

	js := engine.New()
	if *timeout > 0 {
		js.SetTimeout(*timeout)
	}

	// 1. Inline eval mode: go-js-runtime -e "console.log(1 + 2)"
	if *evalCode != "" {
		res, err := js.Run(*evalCode, "<eval>")
		printResult(res, true)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		return
	}

	// 2. File mode: go-js-runtime script.js
	if flag.NArg() > 0 {
		res, err := js.RunFile(flag.Arg(0))
		printResult(res, false)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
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
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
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
			fmt.Fprintln(os.Stderr, "Error:", err)
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "Input error:", err)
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
