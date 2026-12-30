package engine

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/dop251/goja"
)

func setupHTTPServer(e *Engine) {
	vm := e.vm
	mod := vm.NewObject()
	_ = mod.Set("createServer", func(call goja.FunctionCall) goja.Value {
		var handler goja.Callable
		if arg := call.Argument(0); arg != nil && !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			fn, ok := goja.AssertFunction(arg)
			if !ok {
				panic(vm.NewTypeError("http.createServer expects a request listener function"))
			}
			handler = fn
		}
		return e.buildHTTPServer(handler)
	})
	e.builtins["http"] = mod
}

func (e *Engine) buildHTTPServer(handler goja.Callable) *goja.Object {
	vm := e.vm
	srvObj := vm.NewObject()

	var (
		listener net.Listener
		httpSrv  *http.Server
		active   bool
		closed   bool
		mu       sync.Mutex
	)

	stopSocket := func() {
		mu.Lock()
		defer mu.Unlock()
		if httpSrv != nil {
			_ = httpSrv.Close()
		}
		if listener != nil {
			_ = listener.Close()
		}
	}

	_ = srvObj.Set("listen", func(call goja.FunctionCall) goja.Value {
		if active {
			panic(vm.NewTypeError("server is already listening"))
		}

		port := 0
		if pArg := call.Argument(0); pArg != nil && !goja.IsUndefined(pArg) && !goja.IsNull(pArg) {
			port = int(pArg.ToInteger())
		}

		host := "127.0.0.1"
		var onListen goja.Callable
		if arg1 := call.Argument(1); arg1 != nil && !goja.IsUndefined(arg1) && !goja.IsNull(arg1) {
			if fn, ok := goja.AssertFunction(arg1); ok {
				onListen = fn
			} else {
				host = arg1.String()
			}
		}
		if onListen == nil {
			if fn, ok := goja.AssertFunction(call.Argument(2)); ok {
				onListen = fn
			}
		}

		addr := fmt.Sprintf("%s:%d", host, port)
		if !e.perms.CanNet(addr) {
			panic(newPermissionError(vm, "net", addr))
		}

		ln, err := net.Listen("tcp", addr)
		if err != nil {
			panic(vm.NewGoError(err))
		}

		l := e.loop
		tasks := l.tasks
		loopCtx := l.ctx
		loopDone := loopCtx.Done()

		srv := &http.Server{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reqBody, _ := io.ReadAll(io.LimitReader(r.Body, maxFetchBodyBytes))
				_ = r.Body.Close()

				type respData struct {
					status  int
					headers map[string]string
					body    []byte
				}
				respCh := make(chan respData, 1)

				task := func() error {
					var (
						statusCode = http.StatusOK
						resHeaders = make(map[string]string)
						bodyBuf    bytes.Buffer
						once       sync.Once
					)

					finish := func() {
						once.Do(func() {
							respCh <- respData{
								status:  statusCode,
								headers: resHeaders,
								body:    bodyBuf.Bytes(),
							}
						})
					}

					if handler == nil {
						finish()
						return nil
					}

					reqObj := vm.NewObject()
					_ = reqObj.Set("method", r.Method)
					_ = reqObj.Set("url", r.URL.RequestURI())
					_ = reqObj.Set("body", string(reqBody))

					hObj := vm.NewObject()
					lower := make(map[string]string, len(r.Header))
					for k, vals := range r.Header {
						lk := strings.ToLower(k)
						joined := strings.Join(vals, ", ")
						lower[lk] = joined
						_ = hObj.Set(lk, joined)
					}
					_ = hObj.Set("get", func(fc goja.FunctionCall) goja.Value {
						if v, ok := lower[strings.ToLower(fc.Argument(0).String())]; ok {
							return vm.ToValue(v)
						}
						return goja.Null()
					})
					_ = reqObj.Set("headers", hObj)

					resObj := vm.NewObject()
					_ = resObj.Set("statusCode", statusCode)
					_ = resObj.Set("setHeader", func(fc goja.FunctionCall) goja.Value {
						resHeaders[fc.Argument(0).String()] = fc.Argument(1).String()
						return goja.Undefined()
					})
					_ = resObj.Set("writeHead", func(fc goja.FunctionCall) goja.Value {
						statusCode = int(fc.Argument(0).ToInteger())
						_ = resObj.Set("statusCode", statusCode)
						if hArg, ok := fc.Argument(1).(*goja.Object); ok {
							for _, k := range hArg.Keys() {
								resHeaders[k] = hArg.Get(k).String()
							}
						}
						return resObj
					})
					_ = resObj.Set("write", func(fc goja.FunctionCall) goja.Value {
						if arg := fc.Argument(0); arg != nil && !goja.IsUndefined(arg) && !goja.IsNull(arg) {
							bodyBuf.WriteString(arg.String())
						}
						return vm.ToValue(true)
					})
					_ = resObj.Set("end", func(fc goja.FunctionCall) goja.Value {
						if sc := resObj.Get("statusCode"); sc != nil && !goja.IsUndefined(sc) {
							statusCode = int(sc.ToInteger())
						}
						if arg := fc.Argument(0); arg != nil && !goja.IsUndefined(arg) && !goja.IsNull(arg) {
							bodyBuf.WriteString(arg.String())
						}
						finish()
						return goja.Undefined()
					})

					if _, err := handler(goja.Undefined(), reqObj, resObj); err != nil {
						statusCode = http.StatusInternalServerError
						bodyBuf.Reset()
						bodyBuf.WriteString(err.Error())
						finish()
						return err
					}
					return nil
				}

				select {
				case tasks <- task:
				case <-loopDone:
					http.Error(w, "server closed", http.StatusServiceUnavailable)
					return
				case <-r.Context().Done():
					return
				}

				select {
				case rd := <-respCh:
					for k, v := range rd.headers {
						w.Header().Set(k, v)
					}
					w.WriteHeader(rd.status)
					_, _ = w.Write(rd.body)
				case <-loopDone:
					http.Error(w, "server closed", http.StatusServiceUnavailable)
				case <-r.Context().Done():
				}
			}),
		}

		mu.Lock()
		listener = ln
		httpSrv = srv
		active = true
		closed = false
		mu.Unlock()

		l.active++
		l.onCancel(stopSocket)

		go func() {
			_ = srv.Serve(ln)
			_ = context.Background()
		}()

		if onListen != nil {
			l.enqueueMicrotask(func() error {
				_, err := onListen(srvObj)
				return err
			})
		}

		return srvObj
	})

	_ = srvObj.Set("address", func(goja.FunctionCall) goja.Value {
		mu.Lock()
		ln := listener
		mu.Unlock()
		if ln == nil {
			return goja.Null()
		}
		tcpAddr, ok := ln.Addr().(*net.TCPAddr)
		if !ok {
			return vm.ToValue(ln.Addr().String())
		}
		out := vm.NewObject()
		_ = out.Set("address", tcpAddr.IP.String())
		_ = out.Set("port", tcpAddr.Port)
		return out
	})

	_ = srvObj.Set("close", func(call goja.FunctionCall) goja.Value {
		mu.Lock()
		alreadyClosed := closed || !active
		if !alreadyClosed {
			closed = true
			active = false
		}
		mu.Unlock()

		if !alreadyClosed {
			stopSocket()
			e.loop.active--
		}

		if fn, ok := goja.AssertFunction(call.Argument(0)); ok {
			e.loop.enqueueMicrotask(func() error {
				_, err := fn(srvObj)
				return err
			})
		}
		return srvObj
	})

	return srvObj
}
