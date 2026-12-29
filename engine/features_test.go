package engine

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPermissionsSandboxAndSelectiveAllow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, "ok")
	}))
	defer srv.Close()

	dir := t.TempDir()
	sampleFile := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(sampleFile, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Full sandbox denies net, read, write, env, and local require().
	js := New()
	js.SetPermissions(NoPermissions())

	res, err := js.Run(fmt.Sprintf(`
		const fs = require("fs");
		function check(name, fn) {
			try { fn(); console.log(name, "ALLOWED"); }
			catch (e) { console.log(name, e.name); }
		}
		check("read", () => fs.readFileSync(%q));
		check("exists", () => fs.existsSync(%q));
		check("write", () => fs.writeFileSync(%q, "x"));
		check("require", () => require("./something.js"));
		console.log("env-keys", Object.keys(process.env).length);
		await fetch(%q).catch((e) => console.log("net", e.name));
	`, sampleFile, sampleFile, filepath.Join(dir, "out.txt"), srv.URL), "sandbox.js")
	if err != nil {
		t.Fatalf("sandbox test failed: %v\noutput:\n%s", err, res.Output)
	}
	for _, want := range []string{
		"read PermissionDenied",
		"exists PermissionDenied",
		"write PermissionDenied",
		"require PermissionDenied",
		"env-keys 0",
		"net PermissionDenied",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}

	// Selective AllowRead permits reading only; write and net stay denied.
	js.SetPermissions(Permissions{AllowRead: true})
	res2, err := js.Run(fmt.Sprintf(`
		const fs = require("fs");
		console.log("read-ok", fs.readFileSync(%q));
		try { fs.writeFileSync(%q, "nope"); } catch (e) { console.log("write", e.name); }
	`, sampleFile, filepath.Join(dir, "out.txt")), "allow_read.js")
	if err != nil {
		t.Fatalf("allow-read test failed: %v", err)
	}
	if !strings.Contains(res2.Output, "read-ok hello") || !strings.Contains(res2.Output, "write PermissionDenied") {
		t.Fatalf("unexpected allow-read output:\n%s", res2.Output)
	}

	// Selective AllowNet permits fetch while fs stays blocked.
	js.SetPermissions(Permissions{AllowNet: true})
	res3, err := js.Run(fmt.Sprintf(`
		const r = await fetch(%q);
		console.log("net-ok", await r.text());
	`, srv.URL), "allow_net.js")
	if err != nil || !strings.Contains(res3.Output, "net-ok ok") {
		t.Fatalf("allow-net failed: out=%q err=%v", res3.Output, err)
	}
}

func TestDeterministicSeedAndNow(t *testing.T) {
	js := New()
	js.SetSeed(42)
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	js.SetNow(fixed)

	run := func() string {
		js.Reset()
		res, err := js.Run(`console.log(Math.random(), Math.random(), new Date().toISOString(), Date.now());`, "det.js")
		if err != nil {
			t.Fatal(err)
		}
		return res.Output
	}

	first := run()
	second := run()
	if first != second {
		t.Fatalf("expected deterministic output across resets\n1: %q\n2: %q", first, second)
	}
	if !strings.Contains(first, "2026-01-02T03:04:05.000Z") {
		t.Fatalf("expected frozen timestamp, got %q", first)
	}
}

func TestStreamingOutput(t *testing.T) {
	var buf bytes.Buffer
	js := New()
	js.SetOutput(&buf)

	res, err := js.Run(`
		console.log("first");
		setTimeout(() => console.log("second"), 10);
	`, "stream.js")
	if err != nil {
		t.Fatal(err)
	}
	if buf.String() != "first\nsecond\n" || res.Output != "first\nsecond\n" {
		t.Fatalf("mismatch buf=%q res=%q", buf.String(), res.Output)
	}
}

func TestCheckSyntaxAndLoadedFiles(t *testing.T) {
	if err := CheckSyntax(`const x = 1 + 2;`, "ok.js"); err != nil {
		t.Fatalf("expected valid JS, got %v", err)
	}
	if err := CheckSyntax(`const r = await Promise.resolve(1);`, "tla.js"); err != nil {
		t.Fatalf("expected valid top-level await, got %v", err)
	}
	if err := CheckSyntax(`export const answer = 42;`, "mod.mjs"); err != nil {
		t.Fatalf("expected valid ESM, got %v", err)
	}
	if err := CheckSyntax(`const broken = (`, "bad.js"); err == nil {
		t.Fatal("expected syntax error, got nil")
	}

	dir := t.TempDir()
	dep := filepath.Join(dir, "dep.js")
	entry := filepath.Join(dir, "entry.js")
	_ = os.WriteFile(dep, []byte(`module.exports = 7;`), 0o600)
	_ = os.WriteFile(entry, []byte(`require("./dep");`), 0o600)

	js := New()
	if _, err := js.RunFile(entry); err != nil {
		t.Fatal(err)
	}
	loaded := js.LoadedFiles()
	if len(loaded) != 2 {
		t.Fatalf("expected 2 loaded files (entry + dep), got %v", loaded)
	}
}

func TestAssertModuleAndTestRunner(t *testing.T) {
	dir := t.TempDir()
	testFile := filepath.Join(dir, "math.test.js")
	content := `
		const assert = require("assert");
		test("sync pass", () => {
			assert.ok(true);
			assert.strictEqual(2 + 2, 4);
			assert.notStrictEqual(1, "1");
			assert.deepStrictEqual({ a: [1, 2] }, { a: [1, 2] });
			assert.throws(() => { throw new Error("kaboom"); }, /kaboom/);
		});
		test("async pass", async () => {
			const v = await Promise.resolve(42);
			assert.strictEqual(v, 42);
		});
		test("expected fail", () => {
			assert.strictEqual(1, 2);
		});
	`
	if err := os.WriteFile(testFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	js := New()
	js.SetOutput(&out)
	summary, err := js.RunTests([]string{dir})
	if err != nil {
		t.Fatalf("RunTests failed: %v", err)
	}
	if summary.Passed != 2 || summary.Failed != 1 {
		t.Fatalf("got passed=%d failed=%d, want 2/1\noutput:\n%s", summary.Passed, summary.Failed, out.String())
	}
	if !strings.Contains(out.String(), "PASS sync pass") ||
		!strings.Contains(out.String(), "PASS async pass") ||
		!strings.Contains(out.String(), "FAIL expected fail") {
		t.Fatalf("unexpected test runner output:\n%s", out.String())
	}
}
