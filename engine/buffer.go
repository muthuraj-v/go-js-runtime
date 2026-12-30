package engine

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/dop251/goja"
)

func (e *Engine) wrapBuffer(owned []byte) *goja.Object {
	vm := e.vm
	u8 := e.bytesToUint8Array(owned).(*goja.Object)
	_ = u8.Set("_isBuffer", true)
	_ = u8.Set("toString", func(fc goja.FunctionCall) goja.Value {
		enc := "utf8"
		if arg := fc.Argument(0); arg != nil && !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			enc = strings.ToLower(arg.String())
		}
		switch enc {
		case "hex":
			return vm.ToValue(hex.EncodeToString(owned))
		case "base64":
			return vm.ToValue(base64.StdEncoding.EncodeToString(owned))
		default:
			return vm.ToValue(string(owned))
		}
	})
	_ = u8.Set("equals", func(fc goja.FunctionCall) goja.Value {
		other := fc.Argument(0)
		return vm.ToValue(bytes.Equal(owned, extractBytes(other)))
	})
	_ = u8.Set("slice", func(fc goja.FunctionCall) goja.Value {
		start := 0
		end := len(owned)
		if s := fc.Argument(0); s != nil && !goja.IsUndefined(s) {
			start = int(s.ToInteger())
			if start < 0 {
				start = len(owned) + start
			}
		}
		if en := fc.Argument(1); en != nil && !goja.IsUndefined(en) {
			end = int(en.ToInteger())
			if end < 0 {
				end = len(owned) + end
			}
		}
		if start < 0 {
			start = 0
		}
		if end > len(owned) {
			end = len(owned)
		}
		if start > end {
			start = end
		}
		copied := make([]byte, end-start)
		copy(copied, owned[start:end])
		return e.wrapBuffer(copied)
	})
	return u8
}

func setupBuffer(e *Engine) {
	vm := e.vm

	makeBuffer := func(data []byte) *goja.Object {
		copied := make([]byte, len(data))
		copy(copied, data)
		return e.wrapBuffer(copied)
	}

	bufObj := vm.NewObject()
	_ = bufObj.Set("from", func(fc goja.FunctionCall) goja.Value {
		input := fc.Argument(0)
		if input == nil || goja.IsUndefined(input) || goja.IsNull(input) {
			panic(vm.NewTypeError("Buffer.from requires input"))
		}
		if encArg := fc.Argument(1); encArg != nil && !goja.IsUndefined(encArg) && !goja.IsNull(encArg) {
			enc := strings.ToLower(encArg.String())
			switch enc {
			case "hex":
				b, err := hex.DecodeString(input.String())
				if err != nil {
					panic(vm.NewTypeError("Invalid hex string: " + err.Error()))
				}
				return makeBuffer(b)
			case "base64":
				b, err := base64.StdEncoding.DecodeString(input.String())
				if err != nil {
					panic(vm.NewTypeError("Invalid base64 string: " + err.Error()))
				}
				return makeBuffer(b)
			}
		}
		return makeBuffer(extractBytes(input))
	})
	_ = bufObj.Set("alloc", func(fc goja.FunctionCall) goja.Value {
		size := int(fc.Argument(0).ToInteger())
		if size < 0 {
			panic(vm.NewTypeError("Buffer size must be non-negative"))
		}
		data := make([]byte, size)
		if fillArg := fc.Argument(1); fillArg != nil && !goja.IsUndefined(fillArg) && !goja.IsNull(fillArg) {
			fill := byte(fillArg.ToInteger())
			for i := range data {
				data[i] = fill
			}
		}
		return makeBuffer(data)
	})
	_ = bufObj.Set("concat", func(fc goja.FunctionCall) goja.Value {
		var combined []byte
		if list, ok := fc.Argument(0).(*goja.Object); ok {
			n := int(list.Get("length").ToInteger())
			for i := 0; i < n; i++ {
				combined = append(combined, extractBytes(list.Get(strconv.Itoa(i)))...)
			}
		}
		return makeBuffer(combined)
	})
	_ = bufObj.Set("isBuffer", func(fc goja.FunctionCall) goja.Value {
		obj, ok := fc.Argument(0).(*goja.Object)
		if !ok {
			return vm.ToValue(false)
		}
		flag := obj.Get("_isBuffer")
		return vm.ToValue(flag != nil && flag.ToBoolean())
	})

	_ = vm.Set("Buffer", bufObj)

	mod := vm.NewObject()
	_ = mod.Set("Buffer", bufObj)
	e.builtins["buffer"] = mod
}
