package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/dop251/goja"
)

const maxFetchBodyBytes = 10 << 20 // 10 MB safety limit

func setupFetch(e *Engine) {
	e.vm.Set("fetch", e.fetch)
}

func (e *Engine) fetch(call goja.FunctionCall) goja.Value {
	promise, resolve, reject := e.vm.NewPromise()

	urlArg := call.Argument(0)
	if urlArg == nil || goja.IsUndefined(urlArg) || goja.IsNull(urlArg) {
		_ = reject(e.vm.NewTypeError("fetch requires a URL string"))
		return e.vm.ToValue(promise)
	}
	rawURL := strings.TrimSpace(urlArg.String())
	if rawURL == "" {
		_ = reject(e.vm.NewTypeError("fetch URL cannot be empty"))
		return e.vm.ToValue(promise)
	}
	if !e.perms.CanNet(rawURL) {
		_ = reject(newPermissionError(e.vm, "net", rawURL))
		return e.vm.ToValue(promise)
	}

	method, headers, body, signal := parseFetchOptions(call.Argument(1))

	var sigState *abortState
	if signal != nil {
		if st, ok := e.abortSignals[signal]; ok {
			sigState = st
			if sigState.aborted {
				abortErr := e.vm.NewGoError(fmt.Errorf("AbortError: %s", formatValue(sigState.reason, false)))
				_ = abortErr.Set("name", "AbortError")
				_ = reject(abortErr)
				return e.vm.ToValue(promise)
			}
		}
	}

	// Capture per-run values before spawning the HTTP goroutine so it never reads Engine fields concurrently.
	l := e.loop
	reqCtx, cancelReq := context.WithCancel(l.ctx)
	if sigState != nil {
		sigState.cancels = append(sigState.cancels, cancelReq)
	}
	tasks := l.tasks
	done := l.ctx.Done()
	client := e.httpClient
	l.active++

	go func() {
		defer cancelReq()

		var bodyReader io.Reader
		if body != "" {
			bodyReader = strings.NewReader(body)
		}

		req, err := http.NewRequestWithContext(reqCtx, method, rawURL, bodyReader)
		if err == nil {
			for k, v := range headers {
				req.Header.Set(k, v)
			}
		}

		var (
			resp     *http.Response
			respBody []byte
		)
		if err == nil {
			resp, err = client.Do(req)
			if err == nil {
				limited := io.LimitReader(resp.Body, maxFetchBodyBytes+1)
				respBody, err = io.ReadAll(limited)
				_ = resp.Body.Close()
				if err == nil && len(respBody) > maxFetchBodyBytes {
					err = fmt.Errorf("response body exceeded %d MB limit", maxFetchBodyBytes>>20)
				}
			}
		}

		task := func() error {
			l.active--
			if err != nil {
				if sigState != nil && sigState.aborted {
					abortErr := e.vm.NewGoError(fmt.Errorf("AbortError: %s", formatValue(sigState.reason, false)))
					_ = abortErr.Set("name", "AbortError")
					return reject(abortErr)
				}
				return reject(e.vm.NewGoError(err))
			}
			return resolve(buildResponseObj(e.vm, resp, respBody))
		}

		select {
		case tasks <- task:
		case <-done:
		}
	}()

	return e.vm.ToValue(promise)
}

func parseFetchOptions(v goja.Value) (method string, headers map[string]string, body string, signal *goja.Object) {
	method = http.MethodGet
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return method, nil, "", nil
	}
	obj, ok := v.(*goja.Object)
	if !ok {
		return method, nil, "", nil
	}

	if m := obj.Get("method"); m != nil && !goja.IsUndefined(m) && !goja.IsNull(m) {
		if s := strings.TrimSpace(m.String()); s != "" {
			method = strings.ToUpper(s)
		}
	}

	if h := obj.Get("headers"); h != nil && !goja.IsUndefined(h) && !goja.IsNull(h) {
		if hObj, ok := h.(*goja.Object); ok {
			headers = make(map[string]string)
			for _, key := range hObj.Keys() {
				val := hObj.Get(key)
				if val != nil && !goja.IsUndefined(val) && !goja.IsNull(val) {
					headers[key] = val.String()
				}
			}
		}
	}

	if b := obj.Get("body"); b != nil && !goja.IsUndefined(b) && !goja.IsNull(b) {
		body = b.String()
	}

	if s := obj.Get("signal"); s != nil && !goja.IsUndefined(s) && !goja.IsNull(s) {
		if sObj, ok := s.(*goja.Object); ok {
			signal = sObj
		}
	}

	return method, headers, body, signal
}

func buildResponseObj(vm *goja.Runtime, resp *http.Response, body []byte) *goja.Object {
	obj := vm.NewObject()
	_ = obj.Set("ok", resp.StatusCode >= 200 && resp.StatusCode < 300)
	_ = obj.Set("status", resp.StatusCode)
	_ = obj.Set("statusText", resp.Status)
	if resp.Request != nil && resp.Request.URL != nil {
		_ = obj.Set("url", resp.Request.URL.String())
	} else {
		_ = obj.Set("url", "")
	}

	headersObj := vm.NewObject()
	lowerHeaders := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		lk := strings.ToLower(k)
		joined := strings.Join(vals, ", ")
		lowerHeaders[lk] = joined
		_ = headersObj.Set(lk, joined)
	}
	_ = headersObj.Set("get", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Argument(0)) {
			return goja.Null()
		}
		if val, ok := lowerHeaders[strings.ToLower(call.Argument(0).String())]; ok {
			return vm.ToValue(val)
		}
		return goja.Null()
	})
	_ = obj.Set("headers", headersObj)

	_ = obj.Set("text", func(call goja.FunctionCall) goja.Value {
		p, resolve, _ := vm.NewPromise()
		_ = resolve(string(body))
		return vm.ToValue(p)
	})

	_ = obj.Set("json", func(call goja.FunctionCall) goja.Value {
		p, resolve, reject := vm.NewPromise()
		var parsed interface{}
		if err := json.Unmarshal(body, &parsed); err != nil {
			_ = reject(vm.NewGoError(err))
		} else {
			_ = resolve(parsed)
		}
		return vm.ToValue(p)
	})

	_ = obj.Set("arrayBuffer", func(call goja.FunctionCall) goja.Value {
		p, resolve, _ := vm.NewPromise()
		copied := make([]byte, len(body))
		copy(copied, body)
		_ = resolve(vm.NewArrayBuffer(copied))
		return vm.ToValue(p)
	})

	return obj
}
