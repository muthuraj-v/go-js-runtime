package engine

import "github.com/dop251/goja"

const assertModuleSource = `
(() => {
	function makeAssertionError(msg) {
		const err = new Error(msg);
		err.name = "AssertionError";
		return err;
	}

	function deepEqual(a, b, seen = new WeakMap()) {
		if (Object.is(a, b)) return true;
		if (typeof a !== "object" || a === null || typeof b !== "object" || b === null) {
			return false;
		}
		if (a instanceof Date && b instanceof Date) {
			return Object.is(a.getTime(), b.getTime());
		}
		if (a instanceof RegExp && b instanceof RegExp) {
			return a.source === b.source && a.flags === b.flags;
		}
		if (Array.isArray(a) !== Array.isArray(b)) return false;
		if (seen.get(a) === b) return true;
		seen.set(a, b);
		if (Array.isArray(a)) {
			if (a.length !== b.length) return false;
			for (let i = 0; i < a.length; i++) {
				if (!deepEqual(a[i], b[i], seen)) return false;
			}
			return true;
		}
		const ka = Object.keys(a);
		const kb = Object.keys(b);
		if (ka.length !== kb.length) return false;
		for (const k of ka) {
			if (!Object.prototype.hasOwnProperty.call(b, k)) return false;
			if (!deepEqual(a[k], b[k], seen)) return false;
		}
		return true;
	}

	function assert(condition, message) {
		if (!condition) {
			throw makeAssertionError(message || "Assertion failed");
		}
	}

	assert.ok = assert;

	assert.strictEqual = function strictEqual(actual, expected, message) {
		if (!Object.is(actual, expected)) {
			throw makeAssertionError(
				message || ("Expected " + JSON.stringify(expected) + ", got " + JSON.stringify(actual))
			);
		}
	};

	assert.notStrictEqual = function notStrictEqual(actual, expected, message) {
		if (Object.is(actual, expected)) {
			throw makeAssertionError(
				message || ("Expected value not to strictly equal " + JSON.stringify(expected))
			);
		}
	};

	assert.deepStrictEqual = function deepStrictEqual(actual, expected, message) {
		if (!deepEqual(actual, expected)) {
			throw makeAssertionError(
				message || ("Expected " + JSON.stringify(expected) + ", got " + JSON.stringify(actual))
			);
		}
	};

	assert.throws = function throws(fn, expected, message) {
		if (typeof fn !== "function") {
			throw new TypeError("assert.throws expects a function");
		}
		let threw = false;
		let err;
		try {
			fn();
		} catch (e) {
			threw = true;
			err = e;
		}
		if (!threw) {
			throw makeAssertionError(message || "Expected function to throw");
		}
		if (expected !== undefined) {
			const text = err && err.message ? String(err.message) : String(err);
			if (expected instanceof RegExp && !expected.test(text)) {
				throw makeAssertionError(message || ("Error " + JSON.stringify(text) + " did not match " + expected));
			}
			if (typeof expected === "string" && text.indexOf(expected) === -1) {
				throw makeAssertionError(message || ("Error " + JSON.stringify(text) + " did not contain " + JSON.stringify(expected)));
			}
		}
	};

	return assert;
})();
`

func setupAssert(e *Engine) {
	val, err := e.vm.RunScript("<builtin:assert>", assertModuleSource)
	if err != nil {
		panic(err)
	}
	if obj, ok := val.(*goja.Object); ok {
		e.builtins["assert"] = obj
	}
}
