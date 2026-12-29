package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

func TestGojaKnownCaveatsAndMissingAPIs(t *testing.T) {
	js := New()

	// 1. JSON.parse uses Go's UTF-8 decoder, so unpaired UTF-16 surrogates become U+FFFD.
	res, err := js.Run(`JSON.parse('"\\uD800"').charCodeAt(0).toString(16)`, "surrogate.js")
	if err != nil {
		t.Fatalf("surrogate probe failed: %v", err)
	}
	t.Logf("JSON.parse unpaired surrogate code unit: %s (ECMAScript expects d800)", res.Value)
	if res.Value != `"fffd"` && res.Value != `"d800"` {
		t.Fatalf("unexpected surrogate result: %s", res.Value)
	}

	// 2. Date.UTC overflow quirk documented by Goja.
	res, err = js.Run(`Date.UTC(1970, 0, 1, 80063993375, 29, 1, -288230376151711740)`, "date.js")
	if err != nil {
		t.Fatalf("date overflow probe failed: %v", err)
	}
	t.Logf("Date.UTC overflow result: %s (ECMAScript expects 29312)", res.Value)

	// 3. Probe ES/Web globals not present in this Goja version.
	probe, err := js.Run(`
		const names = ["Intl", "WeakRef", "FinalizationRegistry", "SharedArrayBuffer", "Atomics", "AggregateError"];
		const out = {};
		for (const n of names) {
			out[n] = typeof globalThis[n] !== "undefined";
		}
		JSON.stringify(out);
	`, "es_probe.js")
	if err != nil {
		t.Fatalf("es global probe failed: %v", err)
	}
	t.Logf("ES globals availability: %s", probe.Value)

	// 4. RegExp lookbehind support check.
	lookbehind, err := js.Run(`
		try {
			const re = new RegExp("(?<=a)b");
			String(re.test("ab"));
		} catch (e) {
			"unsupported: " + e.name;
		}
	`, "regex.js")
	if err != nil {
		t.Fatalf("regex probe failed: %v", err)
	}
	t.Logf("RegExp lookbehind: %s", lookbehind.Value)

	// 5. Native goja.Parse does not support ES module import/export syntax.
	if _, parseErr := goja.Parse("mod.mjs", `export const x = 1;`); parseErr == nil {
		t.Log("goja.Parse now supports native export syntax")
	} else {
		t.Logf("goja.Parse rejects native export syntax as expected: %v", parseErr)
	}

	// 6. Generator & BigInt check.
	gen, err := js.Run(`
		function* count() { yield 1; yield 2; yield 3; }
		JSON.stringify([...count()]);
	`, "gen.js")
	if err != nil {
		t.Fatalf("generator probe failed: %v", err)
	}
	if gen.Value != `"[1,2,3]"` {
		t.Fatalf("unexpected generator result: %s", gen.Value)
	}
}

func TestGojaMaxCallStackLimitAndRecovery(t *testing.T) {
	vm := goja.New()
	vm.SetMaxCallStackSize(64)

	_, err := vm.RunString(`function boom(n) { return boom(n + 1); } boom(0);`)
	if err == nil {
		t.Fatal("expected stack overflow error, got nil")
	}
	var stackErr *goja.StackOverflowError
	if !errors.As(err, &stackErr) && !strings.Contains(err.Error(), "stack") {
		t.Fatalf("expected stack overflow error, got %T: %v", err, err)
	}

	// VM stays usable after catching the overflow.
	val, err := vm.RunString(`2 + 2`)
	if err != nil || val.ToInteger() != 4 {
		t.Fatalf("VM did not recover after stack overflow: val=%v err=%v", val, err)
	}
}

func BenchmarkFib20(b *testing.B) {
	vm := goja.New()
	prog := goja.MustCompile("fib.js", `
		function fib(n) {
			if (n <= 1) return n;
			return fib(n - 1) + fib(n - 2);
		}
		fib(20);
	`, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := vm.RunProgram(prog); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkJSONRoundTrip(b *testing.B) {
	vm := goja.New()
	prog := goja.MustCompile("json.js", `
		(function () {
			const items = [];
			for (let i = 0; i < 200; i++) {
				items.push({ id: i, name: "item-" + i, ok: i % 2 === 0 });
			}
			return JSON.parse(JSON.stringify(items)).length;
		})();
	`, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := vm.RunProgram(prog); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkObjectAlloc(b *testing.B) {
	vm := goja.New()
	prog := goja.MustCompile("alloc.js", `
		(function () {
			let total = 0;
			for (let i = 0; i < 5000; i++) {
				const obj = { a: i, b: i + 1, c: i + 2 };
				total += obj.a + obj.b + obj.c;
			}
			return total;
		})();
	`, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := vm.RunProgram(prog); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkArrayMapFilter(b *testing.B) {
	vm := goja.New()
	prog := goja.MustCompile("arr.js", `
		(function () {
			const arr = [];
			for (let i = 0; i < 2000; i++) arr.push(i);
			return arr.filter(x => x % 2 === 0).map(x => x * 3).reduce((a, b) => a + b, 0);
		})();
	`, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := vm.RunProgram(prog); err != nil {
			b.Fatal(err)
		}
	}
}
