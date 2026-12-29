package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"
)

// TestCaseResult records the outcome of a single JS test() registration.
type TestCaseResult struct {
	File     string
	Name     string
	Passed   bool
	Duration time.Duration
	Err      error
}

// TestSummary aggregates results from RunTests.
type TestSummary struct {
	Passed  int
	Failed  int
	Results []TestCaseResult
}

type registeredTest struct {
	name string
	fn   goja.Callable
}

// DiscoverTestFiles expands file paths and walks directories for *.test.js / *.test.mjs.
func DiscoverTestFiles(targets []string) ([]string, error) {
	var files []string
	seen := make(map[string]struct{})
	add := func(p string) {
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = p
		}
		if _, ok := seen[abs]; !ok {
			seen[abs] = struct{}{}
			files = append(files, abs)
		}
	}

	for _, target := range targets {
		err := filepath.WalkDir(target, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" || d.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if target == path || strings.HasSuffix(path, ".test.js") || strings.HasSuffix(path, ".test.mjs") {
				add(path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	sort.Strings(files)
	return files, nil
}

// RunTests executes each discovered test file using a fresh VM configured with the
// receiver's permissions, timeout, seed, fixed time, and live output writer.
func (e *Engine) RunTests(targets []string) (TestSummary, error) {
	files, err := DiscoverTestFiles(targets)
	if err != nil {
		return TestSummary{}, err
	}
	if len(files) == 0 {
		return TestSummary{}, fmt.Errorf("no test files found")
	}

	var summary TestSummary
	for _, file := range files {
		e.Reset()
		var cases []registeredTest
		_ = e.vm.Set("test", func(call goja.FunctionCall) goja.Value {
			name := call.Argument(0).String()
			fn, ok := goja.AssertFunction(call.Argument(1))
			if !ok {
				panic(e.vm.NewTypeError("test() expects a callback function"))
			}
			cases = append(cases, registeredTest{name: name, fn: fn})
			return goja.Undefined()
		})

		if _, err := e.RunFile(file); err != nil {
			res := TestCaseResult{File: file, Name: "<load>", Passed: false, Err: err}
			summary.Failed++
			summary.Results = append(summary.Results, res)
			e.writeOutput(fmt.Sprintf("FAIL %s: %v", filepath.Base(file), err))
			continue
		}

		for _, tc := range cases {
			start := time.Now()
			testErr := e.runSingleTest(tc)
			dur := time.Since(start)
			res := TestCaseResult{
				File:     file,
				Name:     tc.name,
				Passed:   testErr == nil,
				Duration: dur,
				Err:      testErr,
			}
			summary.Results = append(summary.Results, res)
			if testErr != nil {
				summary.Failed++
				e.writeOutput(fmt.Sprintf("FAIL %s (%s): %v", tc.name, dur.Round(time.Millisecond), testErr))
			} else {
				summary.Passed++
				e.writeOutput(fmt.Sprintf("PASS %s (%s)", tc.name, dur.Round(time.Millisecond)))
			}
		}
	}

	e.writeOutput(fmt.Sprintf("\n%d passed, %d failed", summary.Passed, summary.Failed))
	return summary, nil
}

func (e *Engine) runSingleTest(tc registeredTest) error {
	e.rejections.reset()
	e.loop.startRun(e.timeout)
	defer e.loop.cancelAll()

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

	val, err := tc.fn(goja.Undefined())
	if err == nil {
		err = e.loop.drain()
	}
	if err == nil && val != nil {
		if p, ok := val.Export().(*goja.Promise); ok {
			delete(e.rejections.unhandled, p)
			if p.State() == goja.PromiseStateRejected {
				err = fmt.Errorf("%s", formatValue(p.Result(), false))
			}
		}
	}
	if err == nil {
		err = e.rejections.flush()
	}
	if err != nil && (timedOut.Load() || errors.Is(err, context.DeadlineExceeded)) {
		return fmt.Errorf("%w after %s", errTimeout, e.timeout)
	}
	return err
}
