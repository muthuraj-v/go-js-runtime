package engine

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"
)

var errTimeout = errors.New("execution timed out")

// Result holds what a script printed via console.* alongside its last expression value.
type Result struct {
	Output string
	Value  string
}

// Engine wraps a Goja VM with no CLI or UI dependencies so both the CLI and a
// future Wails v3 editor can reuse it directly.
type Engine struct {
	vm      *goja.Runtime
	output  strings.Builder
	timeout time.Duration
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

// SetTimeout sets the maximum duration a single Run call may execute (0 disables it).
func (e *Engine) SetTimeout(d time.Duration) {
	e.timeout = d
}

// Run executes JavaScript source under the given script name (used in error stack traces).
func (e *Engine) Run(code, name string) (Result, error) {
	e.output.Reset()
	if name == "" {
		name = "<eval>"
	}

	var (
		timer    *time.Timer
		timedOut atomic.Bool
	)
	if e.timeout > 0 {
		timer = time.AfterFunc(e.timeout, func() {
			timedOut.Store(true)
			e.vm.Interrupt(errTimeout)
		})
		defer func() {
			timer.Stop()
			e.vm.ClearInterrupt()
		}()
	}

	val, err := e.vm.RunScript(name, code)
	res := Result{Output: e.output.String()}

	if err != nil {
		if timedOut.Load() {
			return res, fmt.Errorf("%w after %s", errTimeout, e.timeout)
		}
		return res, err
	}

	if val != nil && !goja.IsUndefined(val) {
		res.Value = formatValue(val, true)
	}

	return res, nil
}

// RunFile reads a JavaScript file from disk and executes it.
func (e *Engine) RunFile(path string) (Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{}, err
	}
	return e.Run(string(data), path)
}

func (e *Engine) writeOutput(text string) {
	e.output.WriteString(text)
	e.output.WriteByte('\n')
}
