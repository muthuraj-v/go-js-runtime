package engine

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestProgramCacheInvalidatesOnChange(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "cache_test.js")

	if err := os.WriteFile(script, []byte(`"v1"`), 0644); err != nil {
		t.Fatal(err)
	}
	e1 := New()
	res1, err := e1.RunFile(script)
	if err != nil {
		t.Fatal(err)
	}
	if res1.Value != `"v1"` {
		t.Fatalf("expected v1, got %q", res1.Value)
	}

	// Ensure a distinct size and mtime so cache key invalidates cleanly even on coarse FS clocks.
	future := time.Now().Add(2 * time.Second)
	if err := os.WriteFile(script, []byte(`"v2-updated"`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(script, future, future); err != nil {
		t.Fatal(err)
	}

	e2 := New()
	res2, err := e2.RunFile(script)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Value != `"v2-updated"` {
		t.Fatalf("expected v2-updated after edit, got %q", res2.Value)
	}
}

func TestPoolReuseAndCancelTimers(t *testing.T) {
	pool := NewPool(nil)
	e := pool.Acquire()
	e.SetTimeout(50 * time.Millisecond)
	res, err := e.Run(`
		setTimeout(() => console.log("should-not-leak"), 5000);
		console.log("ran");
	`, "pool.js")
	if err == nil {
		t.Fatalf("expected timeout error from pending 5s timer")
	}
	if strings.TrimSpace(res.Output) != "ran" {
		t.Fatalf("unexpected output: %q", res.Output)
	}
	pool.Release(e)

	e2 := pool.Acquire()
	e2.SetTimeout(0)
	res2, err := e2.Run(`1 + 41`, "pool2.js")
	if err != nil {
		t.Fatal(err)
	}
	if res2.Value != "42" || res2.Output != "" {
		t.Fatalf("expected 42 with empty output, got val=%q out=%q", res2.Value, res2.Output)
	}
	pool.Release(e2)
}

func TestExtractBytesFastPathsAndBufferMutation(t *testing.T) {
	e := New()
	res, err := e.Run(`
		const dec = new TextDecoder();
		const strBuf = Buffer.from("hello");
		strBuf[0] = 72; // 'H'
		const fromMut = strBuf.toString();

		const base = new Uint8Array([10, 65, 66, 67, 20]);
		const sub = base.subarray(1, 4); // non-zero byteOffset = 1, byteLength = 3
		const subText = dec.decode(sub);
		const arrText = dec.decode([120, 121, 122]);
		const abText = dec.decode(new Uint8Array([111, 107]).buffer);
		const sliced = Buffer.from("abcdef").slice(1, 4).toString();
		const hash = require("crypto").createHash("sha256").update(sub).digest("hex");

		JSON.stringify({ fromMut, subText, arrText, abText, sliced, hashLen: hash.length, hashMatches: hash === require("crypto").createHash("sha256").update("ABC").digest("hex") });
	`, "bytes.js")
	if err != nil {
		t.Fatal(err)
	}
	expected := `{"fromMut":"Hello","subText":"ABC","arrText":"xyz","abText":"ok","sliced":"bcd","hashLen":64,"hashMatches":true}`
	if !strings.Contains(res.Value, strings.Trim(expected, "\"")) && res.Value != `"`+strings.ReplaceAll(expected, `"`, `\"`)+`"` {
		t.Fatalf("unexpected bytes result: %s", res.Value)
	}
}

func TestCompileAndRunProgram(t *testing.T) {
	prog, err := Compile(`const out = 6 * 7; console.log(out); out;`, "compiled.js")
	if err != nil {
		t.Fatal(err)
	}
	e := New()
	res, err := e.RunProgram(prog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(res.Output) != "42" || res.Value != "42" {
		t.Fatalf("unexpected result: output=%q val=%q", res.Output, res.Value)
	}
}

func BenchmarkEngineNew(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = New()
	}
}

func BenchmarkPoolReuse(b *testing.B) {
	pool := NewPool(nil)
	prog, err := Compile(`1 + 2`, "noop.js")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e := pool.Acquire()
		if _, err := e.RunProgram(prog); err != nil {
			b.Fatal(err)
		}
		pool.Release(e)
	}
}

func BenchmarkRunFileRepeated(b *testing.B) {
	dir := b.TempDir()
	helper := filepath.Join(dir, "helper.js")
	entry := filepath.Join(dir, "entry.js")
	if err := os.WriteFile(helper, []byte(`exports.add = (a, b) => a + b; exports.mul = (a, b) => a * b;`), 0644); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(entry, []byte(`const h = require("./helper.js"); h.add(20, 22) + h.mul(2, 3);`), 0644); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e := New()
		if _, err := e.RunFile(entry); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBufferAndExtractBytes(b *testing.B) {
	e := New()
	script := `
	(() => {
		const buf = Buffer.alloc(4096, 65);
		const slice = buf.slice(100, 3100);
		const eq = slice.equals(slice);
		const s = slice.toString("hex");
		return eq && s.length === 6000;
	})()`
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := e.Run(script, "buf_bench.js")
		if err != nil || res.Value != "true" {
			b.Fatalf("unexpected result: val=%q err=%v", res.Value, err)
		}
	}
}

func BenchmarkCryptoSHA256_4MB(b *testing.B) {
	e := New()
	_, err := e.Run(`
		const crypto = require("crypto");
		const bigBuf = Buffer.alloc(4 * 1024 * 1024, 97);
	`, "setup.js")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := e.Run(`crypto.createHash("sha256").update(bigBuf).digest("hex")`, "hash.js")
		if err != nil || len(res.Value) < 64 {
			b.Fatalf("unexpected hash: val=%q err=%v", res.Value, err)
		}
	}
}

func BenchmarkMultiVMParallel16(b *testing.B) {
	pool := NewPool(nil)
	prog, err := Compile(`(() => { let s = 0; for (let i = 0; i < 1000; i++) s += i; return s; })()`, "work.js")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var wg sync.WaitGroup
		wg.Add(16)
		for g := 0; g < 16; g++ {
			go func() {
				defer wg.Done()
				e := pool.Acquire()
				defer pool.Release(e)
				if _, err := e.RunProgram(prog); err != nil {
					b.Error(err)
				}
			}()
		}
		wg.Wait()
	}
}

func BenchmarkMultiVMFresh16(b *testing.B) {
	prog, err := Compile(`(() => { let s = 0; for (let i = 0; i < 1000; i++) s += i; return s; })()`, "work.js")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var wg sync.WaitGroup
		wg.Add(16)
		for g := 0; g < 16; g++ {
			go func() {
				defer wg.Done()
				e := New()
				if _, err := e.RunProgram(prog); err != nil {
					b.Error(err)
				}
			}()
		}
		wg.Wait()
	}
}
