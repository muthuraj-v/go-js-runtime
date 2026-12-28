package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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

// Engine wraps a Goja VM with no CLI or UI dependencies so it can be reused
// directly inside other Go applications.
type Engine struct {
	vm           *goja.Runtime
	output       strings.Builder
	timeout      time.Duration
	httpClient   *http.Client
	loop         *eventLoop
	rejections   *rejectionTracker
	builtins     map[string]*goja.Object
	modules      map[string]*goja.Object
	abortSignals map[*goja.Object]*abortState
	args         []string
}

// New creates a ready-to-use JavaScript runtime with console, timers, fetch,
// Web globals, Buffer, EventEmitter, process, fs, path, require, ESM, and source maps.
func New() *Engine {
	e := &Engine{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
	e.Reset()
	return e
}

// SetArgs configures process.argv for scripts executed by this runtime.
func (e *Engine) SetArgs(args []string) {
	e.args = append([]string(nil), args...)
	if proc, ok := e.builtins["process"]; ok {
		_ = proc.Set("argv", e.args)
	}
}

// Reset replaces the underlying VM with a fresh state and clears buffered output.
func (e *Engine) Reset() {
	if e.loop != nil {
		e.loop.cancelAll()
	}
	if e.httpClient == nil {
		e.httpClient = &http.Client{Timeout: 30 * time.Second}
	}

	e.vm = goja.New()
	e.output.Reset()
	e.loop = newEventLoop(e)
	e.rejections = newRejectionTracker()
	e.builtins = make(map[string]*goja.Object)
	e.modules = make(map[string]*goja.Object)
	e.abortSignals = make(map[*goja.Object]*abortState)

	setupSourceMaps(e)
	setupConsole(e)
	setupTimers(e)
	setupRejectionTracker(e)
	setupWebGlobals(e)
	setupBuffer(e)
	setupFetch(e)
	setupBuiltins(e)
	setupEvents(e)

	if wd, err := os.Getwd(); err == nil {
		e.setRootRequire(wd)
	} else {
		e.setRootRequire(".")
	}
}

// SetTimeout sets the maximum duration a single Run call may execute (0 disables it).
func (e *Engine) SetTimeout(d time.Duration) {
	e.timeout = d
}

// Run executes JavaScript source under the given script name (used in error stack traces)
// and waits for queued microtasks, timers, fetch requests, and top-level await to settle.
func (e *Engine) Run(code, name string) (Result, error) {
	baseDir := "."
	if wd, err := os.Getwd(); err == nil {
		baseDir = wd
	}
	return e.runWithBaseDir(code, name, baseDir, "")
}

// RunFile reads a JavaScript file from disk and executes it with require()
// resolving relative imports from the file's directory.
func (e *Engine) RunFile(path string) (Result, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return Result{}, err
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return Result{}, err
	}
	return e.runWithBaseDir(string(data), path, filepath.Dir(absPath), absPath)
}

func (e *Engine) runWithBaseDir(code, name, baseDir, filename string) (Result, error) {
	e.output.Reset()
	e.rejections.reset()
	e.loop.startRun(e.timeout)
	defer e.loop.cancelAll()

	if name == "" {
		name = "<eval>"
	}
	e.setRootRequire(baseDir)
	if filename != "" {
		_ = e.vm.Set("__filename", filename)
		_ = e.vm.Set("__dirname", baseDir)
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

	source := code
	isESM := false
	if transformed, ok := transformESMIfNeeded(name, code); ok {
		isESM = true
		source = "(function() {\nconst module = { exports: {} };\nconst exports = module.exports;\n" + transformed + "\nreturn module.exports;\n})()"
	}

	isTLA := false
	if !isESM {
		source, isTLA = prepareTopLevelAwait(name, source)
	}

	// Pass forward slashes so go-sourcemap's url.Parse doesn't fail on Windows backslashes.
	scriptName := filepath.ToSlash(name)
	val, err := e.vm.RunScript(scriptName, source)
	if err == nil {
		err = e.loop.drain()
	}

	var topPromise *goja.Promise
	if err == nil && isTLA && val != nil {
		if p, ok := val.Export().(*goja.Promise); ok {
			topPromise = p
			delete(e.rejections.unhandled, p)
			if p.State() == goja.PromiseStateRejected {
				err = fmt.Errorf("%s", formatValue(p.Result(), false))
			}
		}
	}

	if err == nil {
		err = e.rejections.flush()
	}

	res := Result{Output: e.output.String()}
	if err != nil {
		var exitErr *ExitError
		if errors.As(err, &exitErr) {
			return res, exitErr
		}
		var interrupted *goja.InterruptedError
		if errors.As(err, &interrupted) {
			if inner, ok := interrupted.Value().(*ExitError); ok {
				return res, inner
			}
		}
		if timedOut.Load() || errors.Is(err, context.DeadlineExceeded) {
			return res, fmt.Errorf("%w after %s", errTimeout, e.timeout)
		}
		return res, err
	}

	if isTLA {
		if topPromise != nil && topPromise.State() == goja.PromiseStateFulfilled {
			if pv := topPromise.Result(); pv != nil && !goja.IsUndefined(pv) {
				res.Value = formatValue(pv, true)
			}
		}
		return res, nil
	}

	if isESM {
		return res, nil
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
