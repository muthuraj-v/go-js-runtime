package minijs

import (
	"strings"
	"testing"
	"time"
)

func TestLexerTokensAndComments(t *testing.T) {
	src := `
		// line comment
		/* block comment */
		let x = 3.14;
		if (x === 3.14 && x !== 0) { console.log("hi\n"); }
	`
	l := NewLexer(src)
	var types []TokenType
	for {
		tok := l.NextToken()
		if tok.Type == EOF {
			break
		}
		if tok.Type == ILLEGAL {
			t.Fatalf("unexpected illegal token %q at %d:%d", tok.Literal, tok.Line, tok.Column)
		}
		types = append(types, tok.Type)
	}
	if len(types) == 0 || types[0] != LET {
		t.Fatalf("expected LET first, got %v", types)
	}
}

func TestPrecedenceAndOperators(t *testing.T) {
	js := New()
	tests := []struct {
		code string
		want string
	}{
		{"1 + 2 * 3", "7"},
		{"(1 + 2) * 3", "9"},
		{"10 - 3 - 2", "5"},
		{`"a" + 1 + 2`, `"a12"`},
		{`1 == "1"`, "true"},
		{`1 === "1"`, "false"},
		{`typeof "hi"`, `"string"`},
		{`typeof null`, `"object"`},
		{`1 / 0`, "Infinity"},
		{`0 / 0`, "NaN"},
	}
	for _, tc := range tests {
		res, err := js.Run(tc.code, "test.js")
		if err != nil {
			t.Fatalf("%q failed: %v", tc.code, err)
		}
		if res.Value != tc.want {
			t.Fatalf("%q: got %q, want %q", tc.code, res.Value, tc.want)
		}
	}
}

func TestClosuresRecursionAndControlFlow(t *testing.T) {
	js := New()
	res, err := js.Run(`
		function makeCounter(start) {
			let n = start;
			return function () {
				n = n + 1;
				return n;
			};
		}
		const inc = makeCounter(10);
		console.log("counter", inc(), inc());

		function fib(n) {
			if (n <= 1) return n;
			return fib(n - 1) + fib(n - 2);
		}
		console.log("fib", fib(10));

		let sum = 0;
		let i = 1;
		while (i <= 5) {
			sum = sum + i;
			i = i + 1;
		}
		console.log("sum", sum);
	`, "closures.js")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "counter 11 12\nfib 55\nsum 15\n"
	if res.Output != want {
		t.Fatalf("got %q, want %q", res.Output, want)
	}
}

func TestArraysObjectsAndErrors(t *testing.T) {
	js := New()
	res, err := js.Run(`
		const arr = [10, 20, 30];
		arr[1] = 25;
		const obj = { b: 2, a: 1 };
		obj.c = 3;
		console.log(arr, arr.length, obj, "hi".length);
	`, "data.js")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `[10,25,30] 3 {"a":1,"b":2,"c":3} 2` + "\n"
	if res.Output != want {
		t.Fatalf("got %q, want %q", res.Output, want)
	}

	if _, err := js.Run(`const k = 1; k = 2;`, "const.js"); err == nil || !strings.Contains(err.Error(), "constant") {
		t.Fatalf("expected const reassignment error, got %v", err)
	}

	if _, err := js.Run(`function f() { return f(); } f();`, "stack.js"); err == nil || !strings.Contains(err.Error(), "stack") {
		t.Fatalf("expected stack depth error, got %v", err)
	}

	js.SetTimeout(80 * time.Millisecond)
	if _, err := js.Run(`while (true) {}`, "loop.js"); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func TestPersistentStateAndReset(t *testing.T) {
	js := New()
	if _, err := js.Run("let a = 5;", "<repl>"); err != nil {
		t.Fatal(err)
	}
	res, err := js.Run("a * 4", "<repl>")
	if err != nil || res.Value != "20" {
		t.Fatalf("got val=%q err=%v", res.Value, err)
	}
	js.Reset()
	if _, err := js.Run("a", "<repl>"); err == nil {
		t.Fatal("expected ReferenceError after Reset()")
	}
}

func TestForBreakContinueArrowsTryCatchAndTemplates(t *testing.T) {
	js := New()
	res, err := js.Run(`
		const double = x => x * 2;
		const add = (a, b) => { return a + b; };
		const zero = () => 9;
		console.log(`+"`arrows:${double(4)},${add(2,3)},${zero()}`"+`);

		let sum = 0;
		for (let i = 0; i < 10; i = i + 1) {
			if (i === 2) continue;
			if (i === 6) break;
			sum = sum + i;
		}
		console.log(`+"`for:${sum}`"+`);

		let fin = false;
		try {
			throw "oops";
		} catch (e) {
			console.log(`+"`caught:${e}`"+`);
		} finally {
			fin = true;
		}
		console.log(`+"`fin:${fin}`"+`);

		// Nested try/finally inside a function must still run finally on return.
		function withFinally() {
			try {
				return 42;
			} finally {
				console.log("cleanup");
			}
		}
		console.log("ret:", withFinally());
	`, "modern.js")
	if err != nil {
		t.Fatalf("modern minijs test failed: %v\noutput:\n%s", err, res.Output)
	}
	want := "arrows:8,5,9\nfor:13\ncaught:oops\nfin:true\ncleanup\nret: 42\n"
	if res.Output != want {
		t.Fatalf("got %q, want %q", res.Output, want)
	}
}
