package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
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
	outputWriter io.Writer
	timeout      time.Duration
	httpClient   *http.Client
	loop         *eventLoop
	rejections   *rejectionTracker
	builtins     map[string]*goja.Object
	modules      map[string]*goja.Object
	abortSignals map[*goja.Object]*abortState
	loadedFiles  map[string]struct{}
	perms        Permissions
	seedSet      bool
	seed         int64
	nowSet       bool
	fixedNow     time.Time
	args         []string
}

// New creates a ready-to-use JavaScript runtime with all default capabilities enabled.
func New() *Engine {
	e := &Engine{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		perms:      AllPermissions(),
	}
	e.Reset()
	return e
}

// SetPermissions configures which host capabilities (net, read, write, env) scripts may use.
func (e *Engine) SetPermissions(p Permissions) {
	e.perms = p
	if e.vm != nil {
		setupProcess(e)
	}
}

// SetOutput configures an io.Writer that receives console output live as scripts run.
// Result.Output is still populated. Pass nil to disable live streaming.
func (e *Engine) SetOutput(w io.Writer) {
	e.outputWriter = w
}

// SetSeed configures a deterministic Math.random() source on the runtime.
func (e *Engine) SetSeed(seed int64) {
	e.seedSet = true
	e.seed = seed
	if e.vm != nil {
		rng := rand.New(rand.NewSource(seed))
		e.vm.SetRandSource(rng.Float64)
	}
}

// SetNow freezes Date.now() and new Date() to a fixed timestamp.
func (e *Engine) SetNow(t time.Time) {
	e.nowSet = true
	e.fixedNow = t
	if e.vm != nil {
		fixed := t
		e.vm.SetTimeSource(func() time.Time { return fixed })
	}
}

// SetArgs configures process.argv for scripts executed by this runtime.
func (e *Engine) SetArgs(args []string) {
	e.args = append([]string(nil), args...)
	if proc, ok := e.builtins["process"]; ok {
		_ = proc.Set("argv", e.args)
	}
}

// LoadedFiles returns the sorted absolute paths of the entry script and any require()d files.
func (e *Engine) LoadedFiles() []string {
	files := make([]string, 0, len(e.loadedFiles))
	for f := range e.loadedFiles {
		files = append(files, f)
	}
	sort.Strings(files)
	return files
}

func (e *Engine) recordLoadedFile(path string) {
	if e.loadedFiles == nil {
		e.loadedFiles = make(map[string]struct{})
	}
	e.loadedFiles[path] = struct{}{}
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
	e.loadedFiles = make(map[string]struct{})

	if e.seedSet {
		rng := rand.New(rand.NewSource(e.seed))
		e.vm.SetRandSource(rng.Float64)
	}
	if e.nowSet {
		fixed := e.fixedNow
		e.vm.SetTimeSource(func() time.Time { return fixed })
	}

	setupSourceMaps(e)
	setupConsole(e)
	setupTimers(e)
	setupRejectionTracker(e)
	setupWebGlobals(e)
	setupBuffer(e)
	setupFetch(e)
	setupBuiltins(e)
	setupStdlib(e)
	setupHTTPServer(e)
	setupEvents(e)
	setupAssert(e)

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

// CheckSyntax parses JavaScript (including ESM subset and top-level await)
// without executing any code.
func CheckSyntax(code, name string) error {
	if name == "" {
		name = "<eval>"
	}
	source := code
	isESM := false
	if transformed, ok := transformESMIfNeeded(name, code); ok {
		isESM = true
		source = "(function() {\nconst module = { exports: {} };\nconst exports = module.exports;\n" + transformed + "\nreturn module.exports;\n})()"
	}
	if !isESM {
		source, _ = prepareTopLevelAwait(name, source)
	}
	_, err := parser.ParseFile(nil, filepath.ToSlash(name), source, 0, sourceMapParserOption(source))
	return err
}

// RunProgram executes a pre-compiled *goja.Program (created via Compile) and
// waits for queued microtasks, timers, fetch requests, and promises to settle.
func (e *Engine) RunProgram(prog *goja.Program) (Result, error) {
	baseDir := "."
	if wd, err := os.Getwd(); err == nil {
		baseDir = wd
	}
	return e.runCompiled(prog, baseDir, "", false, false)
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
	info, err := os.Stat(absPath)
	if err != nil {
		return Result{}, err
	}
	e.recordLoadedFile(absPath)

	entry, err := compileCachedFile(absPath, "script", info, func() (*goja.Program, bool, bool, error) {
		data, err := os.ReadFile(absPath)
		if err != nil {
			return nil, false, false, err
		}
		prog, isESM, isTLA, err := compileScript(string(data), path)
		return prog, isESM, isTLA, err
	})
	if err != nil {
		return Result{}, err
	}
	return e.runCompiled(entry.prog, filepath.Dir(absPath), absPath, entry.isESM, entry.isTLA)
}

func compileScript(code, name string) (*goja.Program, bool, bool, error) {
	if name == "" {
		name = "<eval>"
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
	astProg, err := parser.ParseFile(nil, scriptName, source, 0, sourceMapParserOption(source))
	if err != nil {
		return nil, isESM, isTLA, err
	}
	prog, err := goja.CompileAST(astProg, false)
	if err != nil {
		return nil, isESM, isTLA, err
	}
	return prog, isESM, isTLA, nil
}

func (e *Engine) runWithBaseDir(code, name, baseDir, filename string) (Result, error) {
	prog, isESM, isTLA, err := compileScript(code, name)
	if err != nil {
		return Result{}, err
	}
	return e.runCompiled(prog, baseDir, filename, isESM, isTLA)
}

func (e *Engine) runCompiled(prog *goja.Program, baseDir, filename string, isESM, isTLA bool) (Result, error) {
	e.output.Reset()
	e.rejections.reset()
	e.loop.startRun(e.timeout)
	defer e.loop.cancelAll()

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

	val, err := e.vm.RunProgram(prog)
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
	if e.outputWriter != nil {
		_, _ = io.WriteString(e.outputWriter, text+"\n")
	}
}
