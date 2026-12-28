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

// New creates a ready-to-use JavaScript runtime with console helpers registered.
func New() *Engine {
	e := &Engine{}
	e.Reset()
	return e
}

// Reset replaces the underlying VM with a fresh state and clears buffered output.
func (e *Engine) Reset() {
	e.vm = goja.New()
	e.output.Reset()
	setupConsole(e)
}

// Run executes JavaScript source under the given script name (used in error stack traces).
func (e *Engine) Run(code, name string) (Result, error) {
	e.output.Reset()
	if name == "" {
		name = "<eval>"
	}

	val, err := e.vm.RunScript(name, code)
	res := Result{Output: e.output.String()}
	if err != nil {
		return res, err
	}

	if val != nil && !goja.IsUndefined(val) {
		res.Value = formatValue(val, true)
	}

	return res, nil
}

func (e *Engine) writeOutput(text string) {
	e.output.WriteString(text)
	e.output.WriteByte('\n')
}