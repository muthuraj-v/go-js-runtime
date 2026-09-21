package engine

import (
	"fmt"

	"github.com/dop251/goja"
)

func setupConsole(e *Engine) {
	console := map[string]interface{}{

		"log": func(call goja.FunctionCall) goja.Value {

			values := make([]interface{}, 0, len(call.Arguments))

			for _, arg := range call.Arguments {
				values = append(values, arg.Export())
			}

			e.writeOutput(fmt.Sprintln(values...))

			return goja.Undefined()
		},

		"error": func(call goja.FunctionCall) goja.Value {

			values := make([]interface{}, 0, len(call.Arguments))

			for _, arg := range call.Arguments {
				values = append(values, arg.Export())
			}

			e.writeOutput("[ERROR] " + fmt.Sprintln(values...))

			return goja.Undefined()
		},

		"warn": func(call goja.FunctionCall) goja.Value {

			values := make([]interface{}, 0, len(call.Arguments))

			for _, arg := range call.Arguments {
				values = append(values, arg.Export())
			}

			e.writeOutput("[WARN] " + fmt.Sprintln(values...))

			return goja.Undefined()
		},
	}

	e.vm.Set("console", console)
}
