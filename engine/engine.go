package engine

import (
	"strings"

	"github.com/dop251/goja"
)

type Engine struct {
	vm     *goja.Runtime
	output strings.Builder
}

func New() *Engine {
	vm := goja.New()

	setupConsole(vm)

	return &Engine{
		vm: vm,
	}
}

func (e *Engine) Run(code string) (string, error) {
	e.output.Reset()

	_, err := e.vm.RunString(code)
	if err != nil {
		return "", err
	}

	return e.output.String(), nil
}

func (e *Engine) writeOutput(text string) {
	e.output.WriteString(text)
	e.output.WriteByte('\n')
}
