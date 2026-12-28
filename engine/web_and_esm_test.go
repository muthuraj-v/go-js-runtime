package engine

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWebStandardGlobals(t *testing.T) {
	js := New()
	res, err := js.Run(`
		const u = new URL("/api/items?a=1&b=two&a=3#top", "https://example.com:8443");
		console.log("href", u.href);
		console.log("host", u.hostname, u.port, u.pathname, u.hash);
		console.log("params", u.searchParams.get("b"), u.searchParams.getAll("a").join(","), u.searchParams.size);
		u.searchParams.set("a", "9");
		u.searchParams.append("c", "ok");
		console.log("updated", u.searchParams.toString());

		const enc = new TextEncoder();
		const dec = new TextDecoder();
		const bytes = enc.encode("hello goja");
		console.log("text", bytes.length, dec.decode(bytes));

		const b64 = btoa("go-js-runtime");
		console.log("b64", b64, atob(b64));

		const t0 = performance.now();
		console.log("perf", typeof t0 === "number" && t0 >= 0);

		const id = crypto.randomUUID();
		console.log("uuid", /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(id));
		const rand = new Uint8Array(8);
		crypto.getRandomValues(rand);
		console.log("rand-len", rand.length);

		const orig = { nested: { x: 1 }, d: new Date(1000), re: /abc/i };
		orig.self = orig;
		const copy = structuredClone(orig);
		copy.nested.x = 99;
		console.log("clone", orig.nested.x, copy.nested.x, copy.d.getTime(), copy.re.test("ABC"), copy.self === copy);
	`, "web.js")
	if err != nil {
		t.Fatalf("web globals failed: %v\noutput:\n%s", err, res.Output)
	}

	for _, want := range []string{
		"href https://example.com:8443/api/items?a=1&b=two&a=3#top",
		"host example.com 8443 /api/items #top",
		"params two 1,3 3",
		"updated a=9&b=two&c=ok",
		"text 10 hello goja",
		"b64 Z28tanMtcnVudGltZQ== go-js-runtime",
		"perf true",
		"uuid true",
		"rand-len 8",
		"clone 1 99 1000 true true",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}
}

func TestAbortControllerWithFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
			_, _ = fmt.Fprint(w, "too-late")
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()

	js := New()
	res, err := js.Run(fmt.Sprintf(`
		const c1 = new AbortController();
		let fired = false;
		c1.signal.addEventListener("abort", () => { fired = true; });
		c1.abort("manual");
		console.log("aborted", c1.signal.aborted, c1.signal.reason, fired);

		const c2 = new AbortController();
		setTimeout(() => c2.abort("cancelled"), 30);
		fetch(%q, { signal: c2.signal }).catch((e) => {
			console.log("fetch-abort", e.name);
		});
	`, srv.URL), "abort.js")
	if err != nil {
		t.Fatalf("abort test failed: %v\noutput:\n%s", err, res.Output)
	}
	for _, want := range []string{
		"aborted true manual true",
		"fetch-abort AbortError",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}
}

func TestBufferAndEventEmitter(t *testing.T) {
	js := New()
	res, err := js.Run(`
		const { Buffer: B } = require("buffer");
		const EventEmitter = require("events");

		const b1 = Buffer.from("hello");
		const b2 = B.from(b1.toString("hex"), "hex");
		const b3 = B.concat([b1, B.from(" go")]);
		console.log("buf", B.isBuffer(b1), b1.equals(b2), b1.toString("base64"), b3.toString(), b3.slice(6).toString());

		const ee = new EventEmitter();
		const seen = [];
		const onMsg = (v) => seen.push("on:" + v);
		ee.on("msg", onMsg);
		ee.once("msg", (v) => seen.push("once:" + v));
		ee.emit("msg", 1);
		ee.emit("msg", 2);
		ee.off("msg", onMsg);
		console.log("ee", seen.join(","), ee.listenerCount("msg"));
	`, "buf_ee.js")
	if err != nil {
		t.Fatalf("buffer/events failed: %v\noutput:\n%s", err, res.Output)
	}
	for _, want := range []string{
		"buf true true aGVsbG8= hello go go",
		"ee on:1,once:1,on:2 0",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}
}

func TestESMImportExport(t *testing.T) {
	dir := t.TempDir()
	mustWrite := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("math.mjs", `
		export const PI = 3;
		export function add(a, b) { return a + b; }
		export default class Calc {
			mul(a, b) { return a * b; }
		}
	`)
	mustWrite("reexport.mjs", `
		export { add as sum } from "./math.mjs";
	`)
	mustWrite("entry.mjs", `
		import Calc, { PI, add } from "./math.mjs";
		import * as mathNS from "./math.mjs";
		import { sum } from "./reexport.mjs";

		const c = new Calc();
		console.log("esm", PI, add(2, 3), c.mul(4, 5), mathNS.PI, sum(10, 20));
	`)

	js := New()
	res, err := js.RunFile(filepath.Join(dir, "entry.mjs"))
	if err != nil {
		t.Fatalf("ESM test failed: %v\noutput:\n%s", err, res.Output)
	}
	if res.Output != "esm 3 5 20 3 30\n" {
		t.Fatalf("got %q, want %q", res.Output, "esm 3 5 20 3 30\n")
	}
}

func TestInlineSourceMapAndFormatError(t *testing.T) {
	dir := t.TempDir()
	smap := map[string]interface{}{
		"version":  3,
		"file":     "out.js",
		"sources":  []string{"original.ts"},
		"names":    []string{},
		"mappings": "AAAA,OAAO",
	}
	smapJSON, _ := json.Marshal(smap)
	dataURL := "data:application/json;base64," + base64.StdEncoding.EncodeToString(smapJSON)

	script := filepath.Join(dir, "out.js")
	content := "throw new Error(\"mapped-boom\");\n//# sourceMappingURL=" + dataURL
	if err := os.WriteFile(script, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	js := New()
	_, err := js.RunFile(script)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	formatted := FormatError(err)
	if !strings.Contains(formatted, "mapped-boom") {
		t.Fatalf("expected mapped-boom in formatted error:\n%s", formatted)
	}
	if !strings.Contains(formatted, "original.ts") {
		t.Fatalf("expected source map to remap stack frame to original.ts, got:\n%s", formatted)
	}

	// Verify code frame formatting for a normal file on disk.
	plain := filepath.Join(dir, "boom.js")
	if err := os.WriteFile(plain, []byte("const a = 1;\nthrow new Error('frame-check');\nconst b = 2;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = js.RunFile(plain)
	frame := FormatError(err)
	if !strings.Contains(frame, "> 2 | throw new Error('frame-check');") || !strings.Contains(frame, "^") {
		t.Fatalf("expected code frame with pointer, got:\n%s", frame)
	}
}
