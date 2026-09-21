package engine

import "github.com/dop251/goja"

type Engine struct {
	vm *goja.Runtime
}

func New() *Engine {
	vm := goja.New()

	setupConsole(vm)

	return &Engine{
		vm: vm,
	}
}

func (e *Engine) Run(code string) (goja.Value, error) {
	return e.vm.RunString(code)
}
