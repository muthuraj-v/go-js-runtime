package engine

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"os"
	"runtime"
	"strings"

	"github.com/dop251/goja"
)

func setupStdlib(e *Engine) {
	e.builtins["crypto"] = e.buildCryptoModule()
	e.builtins["os"] = e.buildOSModule()
	e.builtins["util"] = e.buildUtilModule()
}

func newHashByAlgo(algo string) (hash.Hash, error) {
	switch strings.ToLower(strings.TrimSpace(algo)) {
	case "md5":
		return md5.New(), nil
	case "sha1":
		return sha1.New(), nil
	case "sha256":
		return sha256.New(), nil
	case "sha512":
		return sha512.New(), nil
	default:
		return nil, fmt.Errorf("unsupported hash algorithm %q", algo)
	}
}

func newHashFactory(algo string) (func() hash.Hash, error) {
	switch strings.ToLower(strings.TrimSpace(algo)) {
	case "md5":
		return md5.New, nil
	case "sha1":
		return sha1.New, nil
	case "sha256":
		return sha256.New, nil
	case "sha512":
		return sha512.New, nil
	default:
		return nil, fmt.Errorf("unsupported hash algorithm %q", algo)
	}
}

func (e *Engine) buildCryptoModule() *goja.Object {
	vm := e.vm
	mod := vm.NewObject()

	wrapHasher := func(h hash.Hash) *goja.Object {
		obj := vm.NewObject()
		_ = obj.Set("update", func(fc goja.FunctionCall) goja.Value {
			_, _ = h.Write(extractBytes(fc.Argument(0)))
			return obj
		})
		_ = obj.Set("digest", func(fc goja.FunctionCall) goja.Value {
			sum := h.Sum(nil)
			enc := ""
			if arg := fc.Argument(0); arg != nil && !goja.IsUndefined(arg) && !goja.IsNull(arg) {
				enc = strings.ToLower(arg.String())
			}
			switch enc {
			case "hex":
				return vm.ToValue(hex.EncodeToString(sum))
			case "base64":
				return vm.ToValue(base64.StdEncoding.EncodeToString(sum))
			default:
				bufObj := vm.Get("Buffer").(*goja.Object)
				fromFn, _ := goja.AssertFunction(bufObj.Get("from"))
				val, _ := fromFn(bufObj, vm.ToValue(vm.NewArrayBuffer(sum)))
				return val
			}
		})
		return obj
	}

	_ = mod.Set("createHash", func(fc goja.FunctionCall) goja.Value {
		h, err := newHashByAlgo(fc.Argument(0).String())
		if err != nil {
			panic(vm.NewTypeError(err.Error()))
		}
		return wrapHasher(h)
	})

	_ = mod.Set("createHmac", func(fc goja.FunctionCall) goja.Value {
		factory, err := newHashFactory(fc.Argument(0).String())
		if err != nil {
			panic(vm.NewTypeError(err.Error()))
		}
		key := extractBytes(fc.Argument(1))
		return wrapHasher(hmac.New(factory, key))
	})

	_ = mod.Set("randomBytes", func(fc goja.FunctionCall) goja.Value {
		n := int(fc.Argument(0).ToInteger())
		if n < 0 {
			panic(vm.NewTypeError("randomBytes size must be non-negative"))
		}
		raw := make([]byte, n)
		if _, err := rand.Read(raw); err != nil {
			panic(vm.NewGoError(err))
		}
		bufObj := vm.Get("Buffer").(*goja.Object)
		fromFn, _ := goja.AssertFunction(bufObj.Get("from"))
		val, _ := fromFn(bufObj, vm.ToValue(vm.NewArrayBuffer(raw)))
		return val
	})

	_ = mod.Set("randomUUID", func(goja.FunctionCall) goja.Value {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			panic(vm.NewGoError(err))
		}
		b[6] = (b[6] & 0x0f) | 0x40
		b[8] = (b[8] & 0x3f) | 0x80
		return vm.ToValue(fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
			b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]))
	})

	return mod
}

func (e *Engine) buildOSModule() *goja.Object {
	vm := e.vm
	mod := vm.NewObject()

	eol := "\n"
	if runtime.GOOS == "windows" {
		eol = "\r\n"
	}
	osType := runtime.GOOS
	switch osType {
	case "windows":
		osType = "Windows_NT"
	case "darwin":
		osType = "Darwin"
	case "linux":
		osType = "Linux"
	}

	_ = mod.Set("EOL", eol)
	_ = mod.Set("platform", func(goja.FunctionCall) goja.Value { return vm.ToValue(runtime.GOOS) })
	_ = mod.Set("arch", func(goja.FunctionCall) goja.Value { return vm.ToValue(runtime.GOARCH) })
	_ = mod.Set("type", func(goja.FunctionCall) goja.Value { return vm.ToValue(osType) })
	_ = mod.Set("tmpdir", func(goja.FunctionCall) goja.Value { return vm.ToValue(os.TempDir()) })
	_ = mod.Set("homedir", func(goja.FunctionCall) goja.Value {
		dir, err := os.UserHomeDir()
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(dir)
	})
	_ = mod.Set("hostname", func(goja.FunctionCall) goja.Value {
		host, err := os.Hostname()
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(host)
	})
	_ = mod.Set("cpus", func(goja.FunctionCall) goja.Value {
		count := runtime.NumCPU()
		list := make([]map[string]interface{}, count)
		for i := 0; i < count; i++ {
			list[i] = map[string]interface{}{"model": runtime.GOARCH, "speed": 0}
		}
		return vm.ToValue(list)
	})

	return mod
}

func (e *Engine) buildUtilModule() *goja.Object {
	vm := e.vm
	mod := vm.NewObject()

	_ = mod.Set("inspect", func(fc goja.FunctionCall) goja.Value {
		arg := fc.Argument(0)
		if arg != nil && !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			if data, err := json.MarshalIndent(arg.Export(), "", "  "); err == nil {
				return vm.ToValue(string(data))
			}
		}
		return vm.ToValue(formatValue(arg, true))
	})

	_ = mod.Set("format", func(fc goja.FunctionCall) goja.Value {
		if len(fc.Arguments) == 0 {
			return vm.ToValue("")
		}
		tmpl := fc.Argument(0).String()
		argIdx := 1
		var b strings.Builder
		for i := 0; i < len(tmpl); i++ {
			if tmpl[i] == '%' && i+1 < len(tmpl) && argIdx < len(fc.Arguments) {
				next := tmpl[i+1]
				switch next {
				case 's':
					b.WriteString(formatValue(fc.Arguments[argIdx], false))
					argIdx++
					i++
					continue
				case 'd':
					b.WriteString(fmt.Sprint(fc.Arguments[argIdx].ToFloat()))
					argIdx++
					i++
					continue
				case 'j', 'o', 'O':
					b.WriteString(formatValue(fc.Arguments[argIdx], true))
					argIdx++
					i++
					continue
				case '%':
					b.WriteByte('%')
					i++
					continue
				}
			}
			b.WriteByte(tmpl[i])
		}
		for ; argIdx < len(fc.Arguments); argIdx++ {
			b.WriteByte(' ')
			b.WriteString(formatValue(fc.Arguments[argIdx], false))
		}
		return vm.ToValue(b.String())
	})

	_ = mod.Set("promisify", func(fc goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(fc.Argument(0))
		if !ok {
			panic(vm.NewTypeError("util.promisify expects a function"))
		}
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			p, resolve, reject := vm.NewPromise()
			cb := vm.ToValue(func(cbCall goja.FunctionCall) goja.Value {
				errArg := cbCall.Argument(0)
				if errArg != nil && !goja.IsUndefined(errArg) && !goja.IsNull(errArg) {
					_ = reject(errArg)
				} else {
					_ = resolve(cbCall.Argument(1))
				}
				return goja.Undefined()
			})
			args := append([]goja.Value(nil), call.Arguments...)
			args = append(args, cb)
			if _, err := fn(call.This, args...); err != nil {
				_ = reject(err)
			}
			return vm.ToValue(p)
		})
	})

	return mod
}
