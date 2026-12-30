package engine

import (
	"sync"

	"github.com/dop251/goja"
)

const eventEmitterSource = `
(() => {
class EventEmitter {
	constructor() {
		this._events = new Map();
	}

	on(event, fn) {
		if (typeof fn !== "function") {
			throw new TypeError("listener must be a function");
		}
		if (!this._events.has(event)) {
			this._events.set(event, []);
		}
		this._events.get(event).push(fn);
		return this;
	}

	once(event, fn) {
		if (typeof fn !== "function") {
			throw new TypeError("listener must be a function");
		}
		const wrapper = (...args) => {
			this.off(event, wrapper);
			fn.apply(this, args);
		};
		wrapper._orig = fn;
		return this.on(event, wrapper);
	}

	off(event, fn) {
		const list = this._events.get(event);
		if (!list) return this;
		const filtered = list.filter((l) => l !== fn && l._orig !== fn);
		if (filtered.length === 0) {
			this._events.delete(event);
		} else {
			this._events.set(event, filtered);
		}
		return this;
	}

	removeListener(event, fn) {
		return this.off(event, fn);
	}

	removeAllListeners(event) {
		if (event === undefined) {
			this._events.clear();
		} else {
			this._events.delete(event);
		}
		return this;
	}

	emit(event, ...args) {
		const list = this._events.get(event);
		if (!list || list.length === 0) return false;
		const snapshot = list.slice();
		for (const fn of snapshot) {
			fn.apply(this, args);
		}
		return true;
	}

	listeners(event) {
		const list = this._events.get(event);
		return list ? list.slice() : [];
	}

	listenerCount(event) {
		const list = this._events.get(event);
		return list ? list.length : 0;
	}

	eventNames() {
		return Array.from(this._events.keys());
	}
}
EventEmitter.EventEmitter = EventEmitter;
return EventEmitter;
})();
`

var (
	eventEmitterOnce    sync.Once
	eventEmitterProgram *goja.Program
)

func setupEvents(e *Engine) {
	eventEmitterOnce.Do(func() {
		eventEmitterProgram = goja.MustCompile("<builtin:events>", eventEmitterSource, false)
	})
	val, err := e.vm.RunProgram(eventEmitterProgram)
	if err != nil {
		panic(err)
	}
	if obj, ok := val.(*goja.Object); ok {
		e.builtins["events"] = obj
	}
}
