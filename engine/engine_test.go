package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConsoleSingleNewlineAndFormatting(t *testing.T) {
	js := New()
	res, err := js.Run(`
		console.log("hello", "world", 42);
		console.log({ a: 1, b: [2, 3] });
		console.log(null, undefined);
		console.info("info msg");
		console.warn("warn msg");
		console.error("err msg");
	`, "test.js")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := strings.Join([]string{
		"hello world 42",
		`{"a":1,"b":[2,3]}`,
		"null undefined",
		"[INFO] info msg",
		"[WARN] warn msg",
		"[ERROR] err msg",
		"",
	}, "\n")

	if res.Output != want {
		t.Fatalf("output mismatch\ngot:\n%q\nwant:\n%q", res.Output, want)
	}
	if res.Value != "" {
		t.Fatalf("expected empty value for undefined result, got %q", res.Value)
	}
}

func TestConsoleClearAndCircularObject(t *testing.T) {
	js := New()
	res, err := js.Run(`
		console.log("drop me");
		console.clear();
		const a = {};
		a.self = a;
		console.log("kept", a);
	`, "clear.js")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(res.Output, "drop me") {
		t.Fatalf("expected console.clear to drop prior output, got %q", res.Output)
	}
	if !strings.Contains(res.Output, "kept") {
		t.Fatalf("expected output after clear, got %q", res.Output)
	}
}

func TestExpressionReturnValue(t *testing.T) {
	js := New()
	tests := []struct {
		code string
		want string
	}{
		{"10 + 20", "30"},
		{`"hi"`, `"hi"`},
		{"({ ok: true })", `{"ok":true}`},
		{"null", "null"},
		{"const x = 1;", ""},
	}

	for _, tc := range tests {
		res, err := js.Run(tc.code, "<eval>")
		if err != nil {
			t.Fatalf("%q failed: %v", tc.code, err)
		}
		if res.Value != tc.want {
			t.Fatalf("%q: got value %q, want %q", tc.code, res.Value, tc.want)
		}
	}
}

func TestErrorIncludesScriptNameAndPreservesOutput(t *testing.T) {
	js := New()
	res, err := js.Run(`
		console.log("before crash");
		throw new Error("boom");
	`, "crash.js")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "crash.js") {
		t.Fatalf("expected error to include script name crash.js, got: %v", err)
	}
	if res.Output != "before crash\n" {
		t.Fatalf("expected output before error to be preserved, got %q", res.Output)
	}
}

func TestRunFileAndMissingFile(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "sample.js")
	if err := os.WriteFile(script, []byte(`console.log("from file");`), 0o600); err != nil {
		t.Fatal(err)
	}

	js := New()
	res, err := js.RunFile(script)
	if err != nil {
		t.Fatalf("RunFile failed: %v", err)
	}
	if res.Output != "from file\n" {
		t.Fatalf("got %q, want %q", res.Output, "from file\n")
	}

	if _, err := js.RunFile(filepath.Join(dir, "nope.js")); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestPersistentStateAndReset(t *testing.T) {
	js := New()
	if _, err := js.Run("const a = 5;", "<repl>"); err != nil {
		t.Fatal(err)
	}

	res, err := js.Run("a * 3", "<repl>")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Value != "15" {
		t.Fatalf("got %q, want %q", res.Value, "15")
	}

	js.Reset()
	if _, err := js.Run("a", "<repl>"); err == nil {
		t.Fatal("expected ReferenceError after Reset()")
	}
}

func TestTimeoutInterruptsInfiniteLoop(t *testing.T) {
	js := New()
	js.SetTimeout(100 * time.Millisecond)

	start := time.Now()
	_, err := js.Run("while (true) {}", "loop.js")
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout message, got: %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("timeout took too long: %s", elapsed)
	}
}
