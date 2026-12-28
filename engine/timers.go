package engine

import (
	"math"
	"time"

	"github.com/dop251/goja"
)

func setupTimers(e *Engine) {
	e.vm.Set("setTimeout", func(call goja.FunctionCall) goja.Value {
		return e.scheduleTimer(call, false)
	})
	e.vm.Set("setInterval", func(call goja.FunctionCall) goja.Value {
		return e.scheduleTimer(call, true)
	})
	e.vm.Set("clearTimeout", e.clearTimer)
	e.vm.Set("clearInterval", e.clearTimer)
	e.vm.Set("queueMicrotask", e.queueMicrotask)
}

func (e *Engine) scheduleTimer(call goja.FunctionCall, interval bool) goja.Value {
	fn, ok := goja.AssertFunction(call.Argument(0))
	if !ok {
		panic(e.vm.NewTypeError("timer callback must be a function"))
	}

	delay := parseDelay(call.Argument(1))
	var args []goja.Value
	if len(call.Arguments) > 2 {
		args = append([]goja.Value(nil), call.Arguments[2:]...)
	}

	l := e.loop
	l.nextID++
	id := l.nextID
	entry := &timerEntry{
		interval: interval,
		delay:    delay,
	}
	l.timers[id] = entry
	l.active++

	tasks := l.tasks
	done := l.ctx.Done()

	var arm func()
	arm = func() {
		entry.timer = time.AfterFunc(delay, func() {
			task := func() error {
				if _, stillActive := l.timers[id]; !stillActive {
					return nil
				}
				if !entry.interval {
					delete(l.timers, id)
					l.active--
				}

				if _, err := fn(goja.Undefined(), args...); err != nil {
					return err
				}

				if entry.interval {
					if _, stillActive := l.timers[id]; stillActive {
						arm()
					}
				}
				return nil
			}

			select {
			case tasks <- task:
			case <-done:
			}
		})
	}
	arm()

	return e.vm.ToValue(id)
}

func (e *Engine) clearTimer(call goja.FunctionCall) goja.Value {
	arg := call.Argument(0)
	if arg == nil || goja.IsUndefined(arg) || goja.IsNull(arg) {
		return goja.Undefined()
	}

	id := arg.ToInteger()
	l := e.loop
	if entry, ok := l.timers[id]; ok {
		entry.timer.Stop()
		delete(l.timers, id)
		l.active--
	}
	return goja.Undefined()
}

func (e *Engine) queueMicrotask(call goja.FunctionCall) goja.Value {
	fn, ok := goja.AssertFunction(call.Argument(0))
	if !ok {
		panic(e.vm.NewTypeError("microtask callback must be a function"))
	}

	e.loop.enqueueMicrotask(func() error {
		_, err := fn(goja.Undefined())
		return err
	})
	return goja.Undefined()
}

func parseDelay(v goja.Value) time.Duration {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return 0
	}
	ms := v.ToFloat()
	if math.IsNaN(ms) || ms <= 0 {
		return 0
	}
	return time.Duration(ms * float64(time.Millisecond))
}
