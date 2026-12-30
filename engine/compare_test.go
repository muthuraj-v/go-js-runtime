package engine

import (
	"testing"

	"github.com/muthuraj-v/go-js-runtime/minijs"
)

func TestCompareGojaAndMiniJSParity(t *testing.T) {
	cases := []struct {
		name string
		code string
	}{
		{"arithmetic", `1 + 2 * 3 - (4 / 2)`},
		{"string-concat", `"go" + "-" + 2026`},
		{"equality", `console.log(1 == "1", 1 === "1", null == undefined, null === undefined);`},
		{"typeof", `console.log(typeof 1, typeof "a", typeof true, typeof null, typeof undefined);`},
		{"closure", `
			function makeAdder(x) {
				return function (y) { return x + y; };
			}
			const add5 = makeAdder(5);
			add5(10);
		`},
		{"fib", `
			function fib(n) {
				if (n <= 1) return n;
				return fib(n - 1) + fib(n - 2);
			}
			fib(10);
		`},
		{"arrays-objects", `
			const a = [1, 2, 3];
			a[1] = 9;
			const o = { b: 2, a: 1 };
			o.c = a.length;
			console.log(a, o);
		`},
		{"while-loop", `
			let s = 0;
			let i = 1;
			while (i <= 10) {
				s = s + i;
				i = i + 1;
			}
			s;
		`},
		{"for-break-continue", `
			let total = 0;
			for (let i = 0; i < 10; i = i + 1) {
				if (i === 3) continue;
				if (i === 7) break;
				total = total + i;
			}
			total;
		`},
		{"arrow", `const f = (x) => x + 1; const d = n => n * 2; f(d(5));`},
		{"try-catch-finally-throw", `
			let fin = false;
			try {
				throw "boom";
			} catch (e) {
				console.log("caught", e);
			} finally {
				fin = true;
			}
			fin;
		`},
		{"template-literal", "const who = \"goja\"; `hello ${who}: ${2 + 3}`;"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := New()
			gRes, gErr := g.Run(tc.code, tc.name+".js")
			if gErr != nil {
				t.Fatalf("goja failed: %v", gErr)
			}

			m := minijs.New()
			mRes, mErr := m.Run(tc.code, tc.name+".js")
			if mErr != nil {
				t.Fatalf("minijs failed: %v", mErr)
			}

			if gRes.Output != mRes.Output || gRes.Value != mRes.Value {
				t.Fatalf("mismatch\ngoja:   out=%q val=%q\nminijs: out=%q val=%q",
					gRes.Output, gRes.Value, mRes.Output, mRes.Value)
			}
		})
	}
}

func TestCompareKnownDivergences(t *testing.T) {
	unsupportedInMini := []struct {
		name string
		code string
	}{
		{"class", `class A {} new A();`},
		{"promise", `Promise.resolve(1);`},
	}

	for _, tc := range unsupportedInMini {
		t.Run(tc.name, func(t *testing.T) {
			g := New()
			if _, err := g.Run(tc.code, tc.name+".js"); err != nil {
				t.Fatalf("expected Goja to support %s, got %v", tc.name, err)
			}
			m := minijs.New()
			if _, err := m.Run(tc.code, tc.name+".js"); err == nil {
				t.Fatalf("expected minijs not to support %s yet", tc.name)
			}
		})
	}
}

func BenchmarkCompareFib15Goja(b *testing.B) {
	src := `function fib(n) { if (n <= 1) return n; return fib(n - 1) + fib(n - 2); } fib(15);`
	for i := 0; i < b.N; i++ {
		g := New()
		if _, err := g.Run(src, "fib.js"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompareFib15Mini(b *testing.B) {
	src := `function fib(n) { if (n <= 1) return n; return fib(n - 1) + fib(n - 2); } fib(15);`
	for i := 0; i < b.N; i++ {
		m := minijs.New()
		if _, err := m.Run(src, "fib.js"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompareLoopGoja(b *testing.B) {
	src := `let s = 0; let i = 0; while (i < 1000) { s = s + i; i = i + 1; } s;`
	for i := 0; i < b.N; i++ {
		g := New()
		if _, err := g.Run(src, "loop.js"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompareLoopMini(b *testing.B) {
	src := `let s = 0; let i = 0; while (i < 1000) { s = s + i; i = i + 1; } s;`
	for i := 0; i < b.N; i++ {
		m := minijs.New()
		if _, err := m.Run(src, "loop.js"); err != nil {
			b.Fatal(err)
		}
	}
}
