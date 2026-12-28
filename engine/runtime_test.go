package engine

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTopLevelAwait(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srv.Close()

	js := New()
	res, err := js.Run(fmt.Sprintf(`
		const resp = await fetch(%q);
		const data = await resp.json();
		console.log("tla", data.ok);
	`, srv.URL), "tla.js")
	if err != nil {
		t.Fatalf("top-level await failed: %v\noutput:\n%s", err, res.Output)
	}
	if res.Output != "tla true\n" {
		t.Fatalf("got %q, want %q", res.Output, "tla true\n")
	}

	// Rejected top-level await should return a single clean error (no double report).
	_, err = js.Run(`await Promise.reject(new Error("tla-boom"));`, "tla_err.js")
	if err == nil || !strings.Contains(err.Error(), "tla-boom") {
		t.Fatalf("expected tla-boom error, got %v", err)
	}

	// Real syntax error containing "await" should still fail cleanly.
	_, err = js.Run(`const await = (`, "bad.js")
	if err == nil {
		t.Fatal("expected syntax error")
	}

	// Normal REPL declarations remain unaffected.
	js.Reset()
	if _, err := js.Run("const keep = 7;", "<repl>"); err != nil {
		t.Fatal(err)
	}
	res2, err := js.Run("keep * 6", "<repl>")
	if err != nil || res2.Value != "42" {
		t.Fatalf("REPL state broke: val=%q err=%v", res2.Value, err)
	}
}

func TestPathAndProcessBuiltins(t *testing.T) {
	js := New()
	js.SetArgs([]string{"go-js-runtime", "app.js", "--flag"})

	res, err := js.Run(`
		const path = require("path");
		const proc = require("node:process");
		console.log("base", path.basename("/tmp/demo.js", ".js"));
		console.log("ext", path.extname("/tmp/demo.js"));
		console.log("dir", path.dirname("/tmp/demo.js"));
		console.log("joined", path.join("a", "b", "c.txt"));
		console.log("platform", process.platform, proc === process);
		console.log("argv", process.argv[2]);
		console.log("cwd-ok", process.cwd().length > 0);
	`, "builtins.js")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, want := range []string{
		"base demo",
		"ext .js",
		"dir " + filepath.Dir("/tmp/demo.js"),
		"joined " + filepath.Join("a", "b", "c.txt"),
		"platform " + runtime.GOOS + " true",
		"argv --flag",
		"cwd-ok true",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}

	// process.exit(code) must not be catchable by JS try/catch.
	_, err = js.Run(`
		try {
			process.exit(7);
		} catch (e) {
			console.log("should-not-catch");
		}
	`, "exit.js")
	var exitErr *ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 7 {
		t.Fatalf("expected ExitError{Code: 7}, got %v", err)
	}
}

func TestFSModuleSyncAndPromises(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "sub", "note.txt")

	js := New()
	res, err := js.Run(fmt.Sprintf(`
		const fs = require("fs");
		const path = require("path");
		const file = %q;
		const sub = path.dirname(file);

		fs.mkdirSync(sub, { recursive: true });
		fs.writeFileSync(file, "hello ");
		fs.appendFileSync(file, "goja");
		console.log("exists", fs.existsSync(file));
		console.log("read", fs.readFileSync(file, "utf8"));
		console.log("stat", fs.statSync(file).isFile(), fs.statSync(sub).isDirectory());
		console.log("dir", fs.readdirSync(sub));

		await fs.promises.writeFile(file, "async-ok");
		console.log("async", await fs.promises.readFile(file));

		fs.unlinkSync(file);
		console.log("after-unlink", fs.existsSync(file));
	`, target), "fs_test.js")
	if err != nil {
		t.Fatalf("fs test failed: %v\noutput:\n%s", err, res.Output)
	}

	for _, want := range []string{
		"exists true",
		"read hello goja",
		"stat true true",
		`dir ["note.txt"]`,
		"async async-ok",
		"after-unlink false",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}
}

func TestRequireLocalJSONNestedCircularAndCache(t *testing.T) {
	dir := t.TempDir()
	mustWrite := func(rel, content string) {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("counter.js", `
		let n = 0;
		module.exports = { inc: () => ++n };
	`)
	mustWrite("sub/helper.js", `
		const data = require("./data.json");
		module.exports = { label: data.name + "!" };
	`)
	mustWrite("sub/data.json", `{"name":"goja"}`)
	mustWrite("pkg/index.js", `exports.value = 99;`)
	mustWrite("a.js", `
		exports.started = true;
		const b = require("./b");
		exports.fromB = b.sawA;
	`)
	mustWrite("b.js", `
		const a = require("./a");
		exports.sawA = a.started;
	`)
	mustWrite("main.js", `
		const c1 = require("./counter");
		const c2 = require("./counter");
		console.log("cache", c1.inc(), c2.inc());
		console.log("nested", require("./sub/helper").label);
		console.log("index", require("./pkg").value);
		console.log("circular", require("./a").fromB);
		console.log("has-meta", typeof __filename === "string" && typeof __dirname === "string");
	`)

	js := New()
	res, err := js.RunFile(filepath.Join(dir, "main.js"))
	if err != nil {
		t.Fatalf("require test failed: %v\noutput:\n%s", err, res.Output)
	}

	for _, want := range []string{
		"cache 1 2",
		"nested goja!",
		"index 99",
		"circular true",
		"has-meta true",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}

	if _, err := js.Run(`require("./does-not-exist");`, "missing.js"); err == nil {
		t.Fatal("expected error for missing module")
	}
}
