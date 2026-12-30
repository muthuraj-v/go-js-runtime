package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
)

func (e *Engine) setRootRequire(baseDir string) {
	e.vm.Set("require", e.makeRequire(baseDir))
}

func (e *Engine) makeRequire(baseDir string) func(goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		specArg := call.Argument(0)
		if specArg == nil || goja.IsUndefined(specArg) || goja.IsNull(specArg) {
			panic(e.vm.NewTypeError("require() expects a module name string"))
		}
		spec := specArg.String()

		builtinName := strings.TrimPrefix(spec, "node:")
		if mod, ok := e.builtins[builtinName]; ok {
			return mod
		}

		resolved, err := resolveModulePath(baseDir, spec)
		if err != nil {
			if !e.perms.AllowRead {
				panic(newPermissionError(e.vm, "read", spec))
			}
			panic(e.vm.NewGoError(err))
		}
		if !e.perms.CanRead(resolved) {
			panic(newPermissionError(e.vm, "read", resolved))
		}

		e.recordLoadedFile(resolved)

		if cached, ok := e.modules[resolved]; ok {
			return cached.Get("exports")
		}

		if strings.EqualFold(filepath.Ext(resolved), ".json") {
			data, err := os.ReadFile(resolved)
			if err != nil {
				panic(e.vm.NewGoError(err))
			}
			var parsed interface{}
			if err := json.Unmarshal(data, &parsed); err != nil {
				panic(e.vm.NewGoError(fmt.Errorf("failed to parse JSON module %s: %w", resolved, err)))
			}
			val := e.vm.ToValue(parsed)
			mod := e.vm.NewObject()
			_ = mod.Set("exports", val)
			e.modules[resolved] = mod
			return val
		}

		info, err := os.Stat(resolved)
		if err != nil {
			panic(e.vm.NewGoError(err))
		}

		exports := e.vm.NewObject()
		mod := e.vm.NewObject()
		_ = mod.Set("exports", exports)
		_ = mod.Set("id", resolved)
		_ = mod.Set("filename", resolved)
		// Cache before executing so circular require() calls receive the partial exports object.
		e.modules[resolved] = mod

		entry, err := compileCachedFile(resolved, "module", info, func() (*goja.Program, bool, bool, error) {
			data, err := os.ReadFile(resolved)
			if err != nil {
				return nil, false, false, err
			}
			src, isESM := transformESMIfNeeded(resolved, string(data))
			wrapped := "(function(exports, require, module, __filename, __dirname) {\n" + src + "\n})"
			slashPath := filepath.ToSlash(resolved)
			astProg, err := parser.ParseFile(nil, slashPath, wrapped, 0, sourceMapParserOption(wrapped))
			if err != nil {
				return nil, isESM, false, err
			}
			prog, err := goja.CompileAST(astProg, false)
			if err != nil {
				return nil, isESM, false, err
			}
			return prog, isESM, false, nil
		})
		if err != nil {
			delete(e.modules, resolved)
			panic(e.vm.NewGoError(err))
		}

		fnVal, err := e.vm.RunProgram(entry.prog)
		if err != nil {
			delete(e.modules, resolved)
			panic(e.vm.NewGoError(err))
		}

		fn, ok := goja.AssertFunction(fnVal)
		if !ok {
			delete(e.modules, resolved)
			panic(e.vm.NewTypeError("module wrapper did not compile to a function"))
		}

		dir := filepath.Dir(resolved)
		_, err = fn(exports, exports, e.vm.ToValue(e.makeRequire(dir)), mod, e.vm.ToValue(resolved), e.vm.ToValue(dir))
		if err != nil {
			delete(e.modules, resolved)
			panic(err)
		}

		return mod.Get("exports")
	}
}

func resolveModulePath(baseDir, spec string) (string, error) {
	if !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../") && !filepath.IsAbs(spec) {
		return "", fmt.Errorf("cannot find module %q", spec)
	}

	candidate := spec
	if !filepath.IsAbs(spec) {
		candidate = filepath.Join(baseDir, spec)
	}
	abs, err := filepath.Abs(candidate)
	if err != nil {
		return "", err
	}

	tryPaths := []string{
		abs,
		abs + ".js",
		abs + ".mjs",
		abs + ".json",
		filepath.Join(abs, "index.js"),
		filepath.Join(abs, "index.mjs"),
		filepath.Join(abs, "index.json"),
	}
	for _, p := range tryPaths {
		info, err := os.Stat(p)
		if err == nil && !info.IsDir() {
			return p, nil
		}
	}

	return "", fmt.Errorf("cannot find module %q from %s", spec, baseDir)
}
