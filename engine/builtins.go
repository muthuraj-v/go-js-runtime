package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/dop251/goja"
)

// ExitError is returned when JavaScript calls process.exit(code).
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("process exited with code %d", e.Code)
}

func setupProcess(e *Engine) {
	proc := e.buildProcessModule()
	e.builtins["process"] = proc
	e.vm.Set("process", proc)
}

func setupBuiltins(e *Engine) {
	e.builtins["path"] = e.buildPathModule()
	e.builtins["fs"] = e.buildFSModule()
	setupProcess(e)
}

func (e *Engine) buildPathModule() *goja.Object {
	vm := e.vm
	mod := vm.NewObject()

	toStrings := func(args []goja.Value) []string {
		parts := make([]string, 0, len(args))
		for _, a := range args {
			if a != nil && !goja.IsUndefined(a) && !goja.IsNull(a) {
				parts = append(parts, a.String())
			}
		}
		return parts
	}

	_ = mod.Set("sep", string(filepath.Separator))
	_ = mod.Set("join", func(call goja.FunctionCall) goja.Value {
		return vm.ToValue(filepath.Join(toStrings(call.Arguments)...))
	})
	_ = mod.Set("resolve", func(call goja.FunctionCall) goja.Value {
		joined := filepath.Join(toStrings(call.Arguments)...)
		abs, err := filepath.Abs(joined)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(abs)
	})
	_ = mod.Set("basename", func(call goja.FunctionCall) goja.Value {
		base := filepath.Base(call.Argument(0).String())
		if ext := call.Argument(1); ext != nil && !goja.IsUndefined(ext) && !goja.IsNull(ext) {
			base = strings.TrimSuffix(base, ext.String())
		}
		return vm.ToValue(base)
	})
	_ = mod.Set("dirname", func(call goja.FunctionCall) goja.Value {
		return vm.ToValue(filepath.Dir(call.Argument(0).String()))
	})
	_ = mod.Set("extname", func(call goja.FunctionCall) goja.Value {
		return vm.ToValue(filepath.Ext(call.Argument(0).String()))
	})
	_ = mod.Set("isAbsolute", func(call goja.FunctionCall) goja.Value {
		return vm.ToValue(filepath.IsAbs(call.Argument(0).String()))
	})
	_ = mod.Set("normalize", func(call goja.FunctionCall) goja.Value {
		return vm.ToValue(filepath.Clean(call.Argument(0).String()))
	})
	_ = mod.Set("relative", func(call goja.FunctionCall) goja.Value {
		rel, err := filepath.Rel(call.Argument(0).String(), call.Argument(1).String())
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(rel)
	})
	_ = mod.Set("parse", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		base := filepath.Base(p)
		ext := filepath.Ext(p)
		dir := filepath.Dir(p)
		if p == "" {
			base, ext, dir = "", "", ""
		}
		name := strings.TrimSuffix(base, ext)
		root := filepath.VolumeName(p)
		if strings.HasPrefix(p, string(filepath.Separator)) || strings.HasPrefix(p, "/") {
			root += string(filepath.Separator)
		}
		out := vm.NewObject()
		_ = out.Set("root", root)
		_ = out.Set("dir", dir)
		_ = out.Set("base", base)
		_ = out.Set("ext", ext)
		_ = out.Set("name", name)
		return out
	})
	_ = mod.Set("format", func(call goja.FunctionCall) goja.Value {
		obj, ok := call.Argument(0).(*goja.Object)
		if !ok {
			panic(vm.NewTypeError("path.format expects an object"))
		}
		str := func(k string) string {
			v := obj.Get(k)
			if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
				return ""
			}
			return v.String()
		}
		dir := str("dir")
		if dir == "" {
			dir = str("root")
		}
		base := str("base")
		if base == "" {
			base = str("name") + str("ext")
		}
		if dir == "" {
			return vm.ToValue(base)
		}
		return vm.ToValue(filepath.Join(dir, base))
	})

	return mod
}

func (e *Engine) buildFSModule() *goja.Object {
	vm := e.vm
	mod := vm.NewObject()

	_ = mod.Set("readFileSync", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanRead(p) {
			panic(newPermissionError(vm, "read", p))
		}
		data, err := os.ReadFile(p)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(string(data))
	})
	_ = mod.Set("writeFileSync", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanWrite(p) {
			panic(newPermissionError(vm, "write", p))
		}
		data := []byte(call.Argument(1).String())
		if err := os.WriteFile(p, data, 0o644); err != nil {
			panic(vm.NewGoError(err))
		}
		return goja.Undefined()
	})
	_ = mod.Set("appendFileSync", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanWrite(p) {
			panic(newPermissionError(vm, "write", p))
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		_, writeErr := f.WriteString(call.Argument(1).String())
		closeErr := f.Close()
		if writeErr != nil {
			panic(vm.NewGoError(writeErr))
		}
		if closeErr != nil {
			panic(vm.NewGoError(closeErr))
		}
		return goja.Undefined()
	})
	_ = mod.Set("existsSync", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanRead(p) {
			panic(newPermissionError(vm, "read", p))
		}
		_, err := os.Stat(p)
		return vm.ToValue(err == nil)
	})
	_ = mod.Set("unlinkSync", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanWrite(p) {
			panic(newPermissionError(vm, "write", p))
		}
		if err := os.Remove(p); err != nil {
			panic(vm.NewGoError(err))
		}
		return goja.Undefined()
	})
	_ = mod.Set("mkdirSync", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanWrite(p) {
			panic(newPermissionError(vm, "write", p))
		}
		recursive := false
		if opts, ok := call.Argument(1).(*goja.Object); ok {
			if r := opts.Get("recursive"); r != nil && !goja.IsUndefined(r) {
				recursive = r.ToBoolean()
			}
		}
		var err error
		if recursive {
			err = os.MkdirAll(p, 0o755)
		} else {
			err = os.Mkdir(p, 0o755)
		}
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return goja.Undefined()
	})
	_ = mod.Set("readdirSync", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanRead(p) {
			panic(newPermissionError(vm, "read", p))
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return vm.ToValue(names)
	})
	_ = mod.Set("statSync", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanRead(p) {
			panic(newPermissionError(vm, "read", p))
		}
		info, err := os.Stat(p)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		stat := vm.NewObject()
		_ = stat.Set("size", info.Size())
		_ = stat.Set("isFile", func(goja.FunctionCall) goja.Value {
			return vm.ToValue(!info.IsDir())
		})
		_ = stat.Set("isDirectory", func(goja.FunctionCall) goja.Value {
			return vm.ToValue(info.IsDir())
		})
		return stat
	})

	promises := vm.NewObject()
	_ = promises.Set("readFile", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanRead(p) {
			pr, _, reject := vm.NewPromise()
			_ = reject(newPermissionError(vm, "read", p))
			return vm.ToValue(pr)
		}
		return e.runAsyncFS(p, func(path string) (interface{}, error) {
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			return string(data), nil
		})
	})
	_ = promises.Set("writeFile", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanWrite(p) {
			pr, _, reject := vm.NewPromise()
			_ = reject(newPermissionError(vm, "write", p))
			return vm.ToValue(pr)
		}
		content := call.Argument(1).String()
		return e.runAsyncFS(p, func(path string) (interface{}, error) {
			return nil, os.WriteFile(path, []byte(content), 0o644)
		})
	})
	_ = promises.Set("appendFile", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanWrite(p) {
			pr, _, reject := vm.NewPromise()
			_ = reject(newPermissionError(vm, "write", p))
			return vm.ToValue(pr)
		}
		content := call.Argument(1).String()
		return e.runAsyncFS(p, func(path string) (interface{}, error) {
			f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
			if err != nil {
				return nil, err
			}
			_, wErr := f.WriteString(content)
			cErr := f.Close()
			if wErr != nil {
				return nil, wErr
			}
			return nil, cErr
		})
	})
	_ = promises.Set("stat", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanRead(p) {
			pr, _, reject := vm.NewPromise()
			_ = reject(newPermissionError(vm, "read", p))
			return vm.ToValue(pr)
		}
		return e.runAsyncFS(p, func(path string) (interface{}, error) {
			info, err := os.Stat(path)
			if err != nil {
				return nil, err
			}
			stat := map[string]interface{}{
				"size":        info.Size(),
				"isFile":      func() bool { return !info.IsDir() },
				"isDirectory": func() bool { return info.IsDir() },
			}
			return stat, nil
		})
	})
	_ = promises.Set("readdir", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanRead(p) {
			pr, _, reject := vm.NewPromise()
			_ = reject(newPermissionError(vm, "read", p))
			return vm.ToValue(pr)
		}
		return e.runAsyncFS(p, func(path string) (interface{}, error) {
			entries, err := os.ReadDir(path)
			if err != nil {
				return nil, err
			}
			names := make([]string, 0, len(entries))
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
			return names, nil
		})
	})
	_ = promises.Set("mkdir", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanWrite(p) {
			pr, _, reject := vm.NewPromise()
			_ = reject(newPermissionError(vm, "write", p))
			return vm.ToValue(pr)
		}
		recursive := false
		if opts, ok := call.Argument(1).(*goja.Object); ok {
			if r := opts.Get("recursive"); r != nil && !goja.IsUndefined(r) {
				recursive = r.ToBoolean()
			}
		}
		return e.runAsyncFS(p, func(path string) (interface{}, error) {
			if recursive {
				return nil, os.MkdirAll(path, 0o755)
			}
			return nil, os.Mkdir(path, 0o755)
		})
	})
	_ = promises.Set("unlink", func(call goja.FunctionCall) goja.Value {
		p := call.Argument(0).String()
		if !e.perms.CanWrite(p) {
			pr, _, reject := vm.NewPromise()
			_ = reject(newPermissionError(vm, "write", p))
			return vm.ToValue(pr)
		}
		return e.runAsyncFS(p, func(path string) (interface{}, error) {
			return nil, os.Remove(path)
		})
	})
	_ = mod.Set("promises", promises)

	return mod
}

func (e *Engine) runAsyncFS(path string, op func(string) (interface{}, error)) goja.Value {
	p, resolve, reject := e.vm.NewPromise()
	l := e.loop
	tasks := l.tasks
	done := l.ctx.Done()
	l.active++

	go func() {
		result, err := op(path)
		task := func() error {
			l.active--
			if err != nil {
				return reject(e.vm.NewGoError(err))
			}
			return resolve(result)
		}
		select {
		case tasks <- task:
		case <-done:
		}
	}()

	return e.vm.ToValue(p)
}

func (e *Engine) buildProcessModule() *goja.Object {
	vm := e.vm
	mod := vm.NewObject()

	env := vm.NewObject()
	if e.perms.AllowEnv {
		for _, entry := range os.Environ() {
			if k, v, ok := strings.Cut(entry, "="); ok && e.perms.CanEnv(k) {
				_ = env.Set(k, v)
			}
		}
	}

	argv := make([]string, len(e.args))
	copy(argv, e.args)

	_ = mod.Set("argv", argv)
	_ = mod.Set("env", env)
	_ = mod.Set("platform", runtime.GOOS)
	_ = mod.Set("arch", runtime.GOARCH)
	_ = mod.Set("pid", os.Getpid())
	_ = mod.Set("cwd", func(goja.FunctionCall) goja.Value {
		wd, err := os.Getwd()
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(wd)
	})
	_ = mod.Set("chdir", func(call goja.FunctionCall) goja.Value {
		if err := os.Chdir(call.Argument(0).String()); err != nil {
			panic(vm.NewGoError(err))
		}
		return goja.Undefined()
	})
	_ = mod.Set("exit", func(call goja.FunctionCall) goja.Value {
		code := 0
		if arg := call.Argument(0); arg != nil && !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			code = int(arg.ToInteger())
		}
		e.vm.Interrupt(&ExitError{Code: code})
		return goja.Undefined()
	})

	return mod
}
