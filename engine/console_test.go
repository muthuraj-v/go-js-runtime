package engine

import (
	"strings"
	"testing"
)

func TestConsoleExtras(t *testing.T) {
	js := New()
	res, err := js.Run(`
		console.dir({ a: 1, b: 2 });
		console.assert(true, "hidden");
		console.assert(false, "broken", 42);
		console.count("hits");
		console.count("hits");
		console.countReset("hits");
		console.count("hits");
		console.time("work");
		console.timeEnd("work");
		console.timeEnd("missing");
		console.table([{ name: "go", score: 10 }, { name: "js", score: 9 }]);
		console.table(["x", "y"]);

		function inner() {
			console.trace("here");
		}
		inner();
	`, "extras.js")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, want := range []string{
		"\"a\": 1",
		"[ASSERT] Assertion failed: broken 42",
		"hits: 1",
		"hits: 2",
		"work: ",
		"ms",
		"[WARN] Timer 'missing' does not exist",
		"(index) | name | score",
		"0       | go   | 10",
		"1       | js   | 9",
		"(index) | Value",
		"0       | x",
		"[TRACE] here",
		"at inner (extras.js:",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}
	if strings.Contains(res.Output, "hidden") {
		t.Fatalf("passing console.assert should not log, got:\n%s", res.Output)
	}
}
