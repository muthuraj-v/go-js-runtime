package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/muthuraj-v/go-js-runtime/engine"
)

func runREPL(js jsRunner, engineName string) {
	fmt.Printf("go-js-runtime REPL [%s] (type .help for commands, .exit to quit)\n", engineName)

	scanner := bufio.NewScanner(os.Stdin)
	var buf strings.Builder

	for {
		if buf.Len() == 0 {
			fmt.Print("> ")
		} else {
			fmt.Print("... ")
		}
		if !scanner.Scan() {
			fmt.Println()
			break
		}

		raw := scanner.Text()
		trimmed := strings.TrimSpace(raw)

		if buf.Len() == 0 {
			if trimmed == "" {
				continue
			}
			switch trimmed {
			case ".exit", "exit":
				return
			case ".reset":
				js.Reset()
				fmt.Println("VM reset.")
				continue
			case ".help":
				fmt.Println("Commands: .help, .reset, .cancel, .exit")
				continue
			}
		} else if trimmed == ".cancel" {
			buf.Reset()
			fmt.Println("Input cancelled.")
			continue
		}

		if buf.Len() > 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString(raw)

		src := buf.String()
		if !isCompleteInput(src) {
			continue
		}
		buf.Reset()

		res, err := js.Run(src, "<repl>")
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

// isCompleteInput returns false when brackets/parens/braces, strings, or block
// comments remain open so the REPL continues prompting with "... ".
func isCompleteInput(src string) bool {
	var (
		parens   int
		brackets int
		braces   int
		quote    byte
		inLine   bool
		inBlock  bool
		escaped  bool
	)

	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inLine {
			if ch == '\n' {
				inLine = false
			}
			continue
		}
		if inBlock {
			if ch == '*' && i+1 < len(src) && src[i+1] == '/' {
				inBlock = false
				i++
			}
			continue
		}
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}

		if ch == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				inLine = true
				i++
				continue
			}
			if src[i+1] == '*' {
				inBlock = true
				i++
				continue
			}
		}

		switch ch {
		case '"', '\'', '`':
			quote = ch
		case '(':
			parens++
		case ')':
			if parens > 0 {
				parens--
			}
		case '[':
			brackets++
		case ']':
			if brackets > 0 {
				brackets--
			}
		case '{':
			braces++
		case '}':
			if braces > 0 {
				braces--
			}
		}
	}

	if quote != 0 || inBlock || parens > 0 || brackets > 0 || braces > 0 {
		return false
	}
	return !strings.HasSuffix(strings.TrimRight(src, " \t\r\n"), "\\")
}
