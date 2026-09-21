package engine

import (
	"fmt"

	"github.com/dop251/goja"
)

func setupConsole(vm *goja.Runtime) {
	console := map[string]interface{}{
		"log": func(call goja.FunctionCall) goja.Value {
			for _, arg := range call.Arguments {
				fmt.Println(arg.String())
			}
			return goja.Undefined()
		},

		"error": func(call goja.FunctionCall) goja.Value {
			for _, arg := range call.Arguments {
				fmt.Println("[ERROR]", arg.String())
			}
			return goja.Undefined()
		},

		"warn": func(call goja.FunctionCall) goja.Value {
			for _, arg := range call.Arguments {
				fmt.Println("[WARN]", arg.String())
			}
			return goja.Undefined()
		},
	}

	vm.Set("console", console)
}
