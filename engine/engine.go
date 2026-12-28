package engine

import (
	"strings"

	"github.com/dop251/goja"
)

// Result holds what a script printed via console.* alongside its last expression value.
type Result struct {
	Output string
	Value  string
}

type Engine struct {
	vm     *goja.Runtime
	output strings.Builder
}

func New() *Engine {
	e := &Engine{
		vm: goja.New(),
	}

	setupConsole(e)

	return e
}

func (e *Engine) Run(code string) (Result, error) {
	e.output.Reset()

	val, err := e.vm.RunString(code)
	if err != nil {
		return Result{}, err
	}

	res := Result{Output: e.output.String()}
	if val != nil && !goja.IsUndefined(val) {
		res.Value = formatValue(val, true)
	}

	return res, nil
}

func (e *Engine) writeOutput(text string) {
	e.output.WriteString(text)
	e.output.WriteByte('\n')
}