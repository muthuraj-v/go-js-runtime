package engine

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dop251/goja"
)

func setupWebGlobals(e *Engine) {
	vm := e.vm
	start := time.Now()

	// performance.now()
	perf := vm.NewObject()
	_ = perf.Set("now", func(goja.FunctionCall) goja.Value {
		return vm.ToValue(float64(time.Since(start)) / float64(time.Millisecond))
	})
	_ = vm.Set("performance", perf)

	// crypto.randomUUID() & crypto.getRandomValues()
	cryptoObj := vm.NewObject()
	_ = cryptoObj.Set("randomUUID", func(goja.FunctionCall) goja.Value {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			panic(vm.NewGoError(err))
		}
		b[6] = (b[6] & 0x0f) | 0x40 // version 4
		b[8] = (b[8] & 0x3f) | 0x80 // variant 10
		uuid := fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
			b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
		return vm.ToValue(uuid)
	})
	_ = cryptoObj.Set("getRandomValues", func(call goja.FunctionCall) goja.Value {
		target := call.Argument(0)
		obj, ok := target.(*goja.Object)
		if !ok {
			panic(vm.NewTypeError("getRandomValues expects a TypedArray"))
		}
		length := int(obj.Get("length").ToInteger())
		if length <= 0 {
			return target
		}
		raw := make([]byte, length)
		if _, err := rand.Read(raw); err != nil {
			panic(vm.NewGoError(err))
		}
		for i, b := range raw {
			_ = obj.Set(strconv.Itoa(i), int(b))
		}
		return target
	})
	_ = vm.Set("crypto", cryptoObj)

	// atob / btoa
	_ = vm.Set("btoa", func(call goja.FunctionCall) goja.Value {
		return vm.ToValue(base64.StdEncoding.EncodeToString([]byte(call.Argument(0).String())))
	})
	_ = vm.Set("atob", func(call goja.FunctionCall) goja.Value {
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(call.Argument(0).String()))
		if err != nil {
			panic(vm.NewTypeError("Invalid base64 string: " + err.Error()))
		}
		return vm.ToValue(string(decoded))
	})

	// URLSearchParams
	_ = vm.Set("URLSearchParams", func(call goja.ConstructorCall) *goja.Object {
		return e.newURLSearchParams(call.Argument(0))
	})

	// URL
	_ = vm.Set("URL", func(call goja.ConstructorCall) *goja.Object {
		raw := call.Argument(0).String()
		parsed, err := url.Parse(raw)
		if err != nil {
			panic(vm.NewTypeError("Invalid URL: " + raw))
		}
		if baseArg := call.Argument(1); baseArg != nil && !goja.IsUndefined(baseArg) && !goja.IsNull(baseArg) {
			baseURL, err := url.Parse(baseArg.String())
			if err != nil {
				panic(vm.NewTypeError("Invalid base URL: " + baseArg.String()))
			}
			parsed = baseURL.ResolveReference(parsed)
		}
		if parsed.Scheme == "" || parsed.Host == "" {
			panic(vm.NewTypeError("Invalid URL: " + raw))
		}
		return e.buildURLObject(parsed)
	})

	// TextEncoder / TextDecoder
	_ = vm.Set("TextEncoder", func(call goja.ConstructorCall) *goja.Object {
		enc := vm.NewObject()
		_ = enc.Set("encoding", "utf-8")
		_ = enc.Set("encode", func(fc goja.FunctionCall) goja.Value {
			s := ""
			if arg := fc.Argument(0); arg != nil && !goja.IsUndefined(arg) {
				s = arg.String()
			}
			return e.bytesToUint8Array([]byte(s))
		})
		return enc
	})
	_ = vm.Set("TextDecoder", func(call goja.ConstructorCall) *goja.Object {
		dec := vm.NewObject()
		_ = dec.Set("encoding", "utf-8")
		_ = dec.Set("decode", func(fc goja.FunctionCall) goja.Value {
			arg := fc.Argument(0)
			if arg == nil || goja.IsUndefined(arg) || goja.IsNull(arg) {
				return vm.ToValue("")
			}
			return vm.ToValue(string(extractBytes(arg)))
		})
		return dec
	})

	// AbortController & AbortSignal (wired to fetch via engine.abortSignals map)
	e.abortSignals = make(map[*goja.Object]*abortState)
	setupAbortController(e)

	// structuredClone (JS implementation using WeakMap for full cycle & built-in fidelity)
	_, _ = vm.RunString(`
		globalThis.structuredClone = function structuredClone(value, seen = new WeakMap()) {
			if (value === null || typeof value !== "object") return value;
			if (seen.has(value)) return seen.get(value);
			if (value instanceof Date) return new Date(value.getTime());
			if (value instanceof RegExp) return new RegExp(value.source, value.flags);
			if (value instanceof ArrayBuffer) return value.slice(0);
			if (ArrayBuffer.isView(value)) {
				const copy = new value.constructor(value.buffer.slice(value.byteOffset, value.byteOffset + value.byteLength));
				return copy;
			}
			if (value instanceof Map) {
				const out = new Map();
				seen.set(value, out);
				value.forEach((v, k) => out.set(structuredClone(k, seen), structuredClone(v, seen)));
				return out;
			}
			if (value instanceof Set) {
				const out = new Set();
				seen.set(value, out);
				value.forEach((v) => out.add(structuredClone(v, seen)));
				return out;
			}
			if (Array.isArray(value)) {
				const out = [];
				seen.set(value, out);
				for (let i = 0; i < value.length; i++) {
					out[i] = structuredClone(value[i], seen);
				}
				return out;
			}
			const out = {};
			seen.set(value, out);
			for (const key of Object.keys(value)) {
				out[key] = structuredClone(value[key], seen);
			}
			return out;
		};
	`)
}

type paramPair struct {
	key string
	val string
}

func (e *Engine) newURLSearchParams(init goja.Value) *goja.Object {
	var pairs []paramPair

	if init != nil && !goja.IsUndefined(init) && !goja.IsNull(init) {
		if obj, ok := init.(*goja.Object); ok {
			for _, k := range obj.Keys() {
				pairs = append(pairs, paramPair{key: k, val: obj.Get(k).String()})
			}
		} else {
			raw := strings.TrimPrefix(init.String(), "?")
			if raw != "" {
				for _, part := range strings.Split(raw, "&") {
					if part == "" {
						continue
					}
					k, v, _ := strings.Cut(part, "=")
					dk, _ := url.QueryUnescape(k)
					dv, _ := url.QueryUnescape(v)
					pairs = append(pairs, paramPair{key: dk, val: dv})
				}
			}
		}
	}

	return e.buildURLSearchParamsObject(&pairs)
}

func (e *Engine) buildURLSearchParamsObject(pairs *[]paramPair) *goja.Object {
	vm := e.vm
	obj := vm.NewObject()

	_ = obj.Set("get", func(fc goja.FunctionCall) goja.Value {
		key := fc.Argument(0).String()
		for _, p := range *pairs {
			if p.key == key {
				return vm.ToValue(p.val)
			}
		}
		return goja.Null()
	})
	_ = obj.Set("getAll", func(fc goja.FunctionCall) goja.Value {
		key := fc.Argument(0).String()
		out := []string{}
		for _, p := range *pairs {
			if p.key == key {
				out = append(out, p.val)
			}
		}
		return vm.ToValue(out)
	})
	_ = obj.Set("has", func(fc goja.FunctionCall) goja.Value {
		key := fc.Argument(0).String()
		for _, p := range *pairs {
			if p.key == key {
				return vm.ToValue(true)
			}
		}
		return vm.ToValue(false)
	})
	_ = obj.Set("append", func(fc goja.FunctionCall) goja.Value {
		*pairs = append(*pairs, paramPair{key: fc.Argument(0).String(), val: fc.Argument(1).String()})
		return goja.Undefined()
	})
	_ = obj.Set("set", func(fc goja.FunctionCall) goja.Value {
		key, val := fc.Argument(0).String(), fc.Argument(1).String()
		next := make([]paramPair, 0, len(*pairs)+1)
		replaced := false
		for _, p := range *pairs {
			if p.key == key {
				if !replaced {
					next = append(next, paramPair{key: key, val: val})
					replaced = true
				}
				continue
			}
			next = append(next, p)
		}
		if !replaced {
			next = append(next, paramPair{key: key, val: val})
		}
		*pairs = next
		return goja.Undefined()
	})
	_ = obj.Set("delete", func(fc goja.FunctionCall) goja.Value {
		key := fc.Argument(0).String()
		next := make([]paramPair, 0, len(*pairs))
		for _, p := range *pairs {
			if p.key != key {
				next = append(next, p)
			}
		}
		*pairs = next
		return goja.Undefined()
	})
	_ = obj.Set("keys", func(goja.FunctionCall) goja.Value {
		out := make([]string, len(*pairs))
		for i, p := range *pairs {
			out[i] = p.key
		}
		return vm.ToValue(out)
	})
	_ = obj.Set("values", func(goja.FunctionCall) goja.Value {
		out := make([]string, len(*pairs))
		for i, p := range *pairs {
			out[i] = p.val
		}
		return vm.ToValue(out)
	})
	_ = obj.Set("entries", func(goja.FunctionCall) goja.Value {
		out := make([][]string, len(*pairs))
		for i, p := range *pairs {
			out[i] = []string{p.key, p.val}
		}
		return vm.ToValue(out)
	})
	_ = obj.Set("forEach", func(fc goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(fc.Argument(0))
		if !ok {
			panic(vm.NewTypeError("forEach callback must be a function"))
		}
		for _, p := range *pairs {
			if _, err := fn(goja.Undefined(), vm.ToValue(p.val), vm.ToValue(p.key), obj); err != nil {
				panic(err)
			}
		}
		return goja.Undefined()
	})
	_ = obj.Set("toString", func(goja.FunctionCall) goja.Value {
		parts := make([]string, len(*pairs))
		for i, p := range *pairs {
			parts[i] = url.QueryEscape(p.key) + "=" + url.QueryEscape(p.val)
		}
		return vm.ToValue(strings.Join(parts, "&"))
	})
	_ = obj.DefineAccessorProperty("size", vm.ToValue(func(goja.FunctionCall) goja.Value {
		return vm.ToValue(len(*pairs))
	}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)

	return obj
}

func (e *Engine) buildURLObject(u *url.URL) *goja.Object {
	vm := e.vm
	obj := vm.NewObject()

	pathname := u.Path
	if pathname == "" {
		pathname = "/"
	}
	search := ""
	if u.RawQuery != "" {
		search = "?" + u.RawQuery
	}
	hash := ""
	if u.Fragment != "" {
		hash = "#" + u.Fragment
	}
	pass, _ := u.User.Password()
	origin := u.Scheme + "://" + u.Host

	paramsObj := e.newURLSearchParams(vm.ToValue(search))

	_ = obj.Set("href", u.String())
	_ = obj.Set("protocol", u.Scheme+":")
	_ = obj.Set("host", u.Host)
	_ = obj.Set("hostname", u.Hostname())
	_ = obj.Set("port", u.Port())
	_ = obj.Set("pathname", pathname)
	_ = obj.Set("search", search)
	_ = obj.Set("hash", hash)
	_ = obj.Set("origin", origin)
	_ = obj.Set("username", u.User.Username())
	_ = obj.Set("password", pass)
	_ = obj.Set("searchParams", paramsObj)
	_ = obj.Set("toString", func(goja.FunctionCall) goja.Value {
		return vm.ToValue(u.String())
	})
	_ = obj.Set("toJSON", func(goja.FunctionCall) goja.Value {
		return vm.ToValue(u.String())
	})

	return obj
}

type abortState struct {
	aborted   bool
	reason    goja.Value
	listeners []goja.Callable
	cancels   []func()
}

func setupAbortController(e *Engine) {
	vm := e.vm

	makeAbortErr := func(reason goja.Value) *goja.Object {
		errObj := vm.NewGoError(fmt.Errorf("AbortError: %s", formatValue(reason, false)))
		_ = errObj.Set("name", "AbortError")
		return errObj
	}

	newSignal := func() (*goja.Object, *abortState) {
		sig := vm.NewObject()
		state := &abortState{reason: vm.ToValue("The operation was aborted.")}
		e.abortSignals[sig] = state

		_ = sig.Set("aborted", false)
		_ = sig.Set("reason", goja.Undefined())
		_ = sig.Set("addEventListener", func(fc goja.FunctionCall) goja.Value {
			if fc.Argument(0).String() != "abort" {
				return goja.Undefined()
			}
			fn, ok := goja.AssertFunction(fc.Argument(1))
			if !ok {
				return goja.Undefined()
			}
			if state.aborted {
				_, _ = fn(sig)
				return goja.Undefined()
			}
			state.listeners = append(state.listeners, fn)
			return goja.Undefined()
		})
		_ = sig.Set("removeEventListener", func(fc goja.FunctionCall) goja.Value {
			target := fc.Argument(1)
			next := state.listeners[:0]
			for _, l := range state.listeners {
				if !vm.ToValue(l).SameAs(target) {
					next = append(next, l)
				}
			}
			state.listeners = next
			return goja.Undefined()
		})
		_ = sig.Set("throwIfAborted", func(goja.FunctionCall) goja.Value {
			if state.aborted {
				panic(makeAbortErr(state.reason))
			}
			return goja.Undefined()
		})
		return sig, state
	}

	triggerAbort := func(sig *goja.Object, state *abortState, reason goja.Value) {
		if state.aborted {
			return
		}
		state.aborted = true
		if reason != nil && !goja.IsUndefined(reason) {
			state.reason = reason
		}
		_ = sig.Set("aborted", true)
		_ = sig.Set("reason", state.reason)
		for _, c := range state.cancels {
			c()
		}
		state.cancels = nil
		for _, fn := range state.listeners {
			_, _ = fn(sig)
		}
	}

	signalCtor := vm.ToValue(func(call goja.ConstructorCall) *goja.Object {
		panic(vm.NewTypeError("AbortSignal cannot be constructed directly"))
	}).(*goja.Object)
	_ = signalCtor.Set("abort", func(fc goja.FunctionCall) goja.Value {
		sig, state := newSignal()
		triggerAbort(sig, state, fc.Argument(0))
		return sig
	})
	_ = vm.Set("AbortSignal", signalCtor)

	_ = vm.Set("AbortController", func(call goja.ConstructorCall) *goja.Object {
		ctrl := vm.NewObject()
		sig, state := newSignal()
		_ = ctrl.Set("signal", sig)
		_ = ctrl.Set("abort", func(fc goja.FunctionCall) goja.Value {
			triggerAbort(sig, state, fc.Argument(0))
			return goja.Undefined()
		})
		return ctrl
	})
}

func (e *Engine) bytesToUint8Array(data []byte) goja.Value {
	ab := e.vm.NewArrayBuffer(data)
	u8, err := e.vm.New(e.vm.Get("Uint8Array"), e.vm.ToValue(ab))
	if err != nil {
		panic(err)
	}
	return u8
}

func extractBytes(v goja.Value) []byte {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	// Fast path for JS strings without calling Export().
	if s, ok := v.(goja.String); ok {
		return []byte(s.String())
	}
	if obj, ok := v.(*goja.Object); ok {
		// Fast path for TypedArrays / Buffer (views backed by an ArrayBuffer):
		// slice the backing Go byte slice directly in O(1) with zero per-byte lookups.
		if abVal := obj.Get("buffer"); abVal != nil && !goja.IsUndefined(abVal) && !goja.IsNull(abVal) {
			if ab, ok := abVal.Export().(goja.ArrayBuffer); ok {
				raw := ab.Bytes()
				offset := 0
				if ov := obj.Get("byteOffset"); ov != nil && !goja.IsUndefined(ov) {
					offset = int(ov.ToInteger())
				}
				length := len(raw) - offset
				if lv := obj.Get("byteLength"); lv != nil && !goja.IsUndefined(lv) {
					length = int(lv.ToInteger())
				}
				if offset >= 0 && length >= 0 && offset+length <= len(raw) {
					return raw[offset : offset+length]
				}
			}
		}
		if ab, ok := obj.Export().(goja.ArrayBuffer); ok {
			return ab.Bytes()
		}
		if lenVal := obj.Get("length"); lenVal != nil && !goja.IsUndefined(lenVal) {
			n := int(lenVal.ToInteger())
			out := make([]byte, n)
			for i := 0; i < n; i++ {
				out[i] = byte(obj.Get(strconv.Itoa(i)).ToInteger())
			}
			return out
		}
	}
	return []byte(v.String())
}
