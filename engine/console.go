package engine

import (
	"fmt"
	"strings"

	"github.com/dop251/goja"
)

func setupConsole(e *Engine) {
	logWithPrefix := func(prefix string) func(goja.FunctionCall) goja.Value {
		return func(call goja.FunctionCall) goja.Value {
			parts := make([]string, 0, len(call.Arguments))
			for _, arg := range call.Arguments {
				parts = append(parts, fmt.Sprint(arg.Export()))
			}

			line := strings.Join(parts, " ")
			if prefix != "" {
				line = prefix + " " + line
			}
			e.writeOutput(line)

			return goja.Undefined()
		}
	}

	console := map[string]interface{}{
		"log":   logWithPrefix(""),
		"warn":  logWithPrefix("[WARN]"),
		"error": logWithPrefix("[ERROR]"),
	}

	e.vm.Set("console", console)
}