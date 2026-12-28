package engine

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEventLoopOrder(t *testing.T) {
	js := New()
	res, err := js.Run(`
		console.log("sync-1");
		setTimeout(() => console.log("timeout-30"), 30);
		setTimeout(() => console.log("timeout-0"), 0);
		Promise.resolve().then(() => console.log("promise-then"));
		queueMicrotask(() => console.log("microtask"));
		console.log("sync-2");
	`, "order.js")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := strings.Split(strings.TrimSpace(res.Output), "\n")
	if len(got) != 6 {
		t.Fatalf("expected 6 lines, got %d: %q", len(got), res.Output)
	}
	// Sync lines must run first, then microtasks/promises, then timeouts.
	if got[0] != "sync-1" || got[1] != "sync-2" {
		t.Fatalf("sync lines out of order: %v", got)
	}
	if !((got[2] == "promise-then" && got[3] == "microtask") || (got[2] == "microtask" && got[3] == "promise-then")) {
		t.Fatalf("microtasks out of order: %v", got)
	}
	if got[4] != "timeout-0" || got[5] != "timeout-30" {
		t.Fatalf("timeouts out of order: %v", got)
	}
}

func TestSetTimeoutArgsAndClearTimeout(t *testing.T) {
	js := New()
	res, err := js.Run(`
		const cancelled = setTimeout(() => console.log("should-not-run"), 10);
		clearTimeout(cancelled);
		setTimeout((a, b) => console.log("sum", a + b), 5, 20, 22);
	`, "timeout.js")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Output != "sum 42\n" {
		t.Fatalf("got %q, want %q", res.Output, "sum 42\n")
	}
}

func TestSetIntervalAndClearInterval(t *testing.T) {
	js := New()
	res, err := js.Run(`
		let count = 0;
		const id = setInterval(() => {
			count += 1;
			console.log("tick", count);
			if (count === 3) {
				clearInterval(id);
			}
		}, 10);
	`, "interval.js")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "tick 1\ntick 2\ntick 3\n"
	if res.Output != want {
		t.Fatalf("got %q, want %q", res.Output, want)
	}
}

func TestTimeoutAbortsInterval(t *testing.T) {
	js := New()
	js.SetTimeout(100 * time.Millisecond)

	start := time.Now()
	_, err := js.Run(`setInterval(() => console.log("tick"), 5000);`, "hang.js")
	elapsed := time.Since(start)

	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("timeout took too long: %s", elapsed)
	}
}

func TestUnhandledPromiseRejection(t *testing.T) {
	js := New()
	_, err := js.Run(`Promise.reject(new Error("boom"));`, "reject.js")
	if err == nil {
		t.Fatal("expected unhandled promise rejection error, got nil")
	}
	if !strings.Contains(err.Error(), "unhandled promise rejection") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestHandledPromiseRejectionIsIgnored(t *testing.T) {
	js := New()
	res, err := js.Run(`
		const p = Promise.reject(new Error("handled"));
		p.catch((e) => console.log("caught", e.message));
	`, "handled.js")
	if err != nil {
		t.Fatalf("expected no error when rejection is caught, got %v", err)
	}
	if res.Output != "caught handled\n" {
		t.Fatalf("got %q, want %q", res.Output, "caught handled\n")
	}
}

func TestFetchGetPostAndErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"msg":"hello"}`)
		case "/echo":
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("X-Method", r.Method)
			w.Header().Set("X-Custom", r.Header.Get("X-Custom"))
			_, _ = w.Write(body)
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = fmt.Fprint(w, "nope")
		case "/slow":
			time.Sleep(500 * time.Millisecond)
			_, _ = fmt.Fprint(w, "late")
		}
	}))
	defer srv.Close()

	js := New()
	script := fmt.Sprintf(`
		fetch(%q).then((res) => {
			console.log("status", res.status, res.ok, res.headers.get("Content-Type"));
			return res.json();
		}).then((data) => console.log("json", data.msg));

		fetch(%q, {
			method: "POST",
			headers: { "X-Custom": "goja" },
			body: "ping",
		}).then((res) => {
			console.log("echo", res.headers.get("x-method"), res.headers.get("x-custom"));
			return res.text();
		}).then((txt) => console.log("body", txt));

		fetch(%q).then((res) => res.arrayBuffer()).then((buf) => {
			console.log("bytes", buf.byteLength);
		});

		fetch(%q).then((res) => console.log("404", res.status, res.ok));
	`, srv.URL+"/json", srv.URL+"/echo", srv.URL+"/json", srv.URL+"/missing")

	res, err := js.Run(script, "fetch.js")
	if err != nil {
		t.Fatalf("fetch script failed: %v\noutput:\n%s", err, res.Output)
	}

	for _, want := range []string{
		"status 200 true application/json",
		"json hello",
		"echo POST goja",
		"body ping",
		"bytes 15",
		"404 404 false",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}

	// Empty URL should reject cleanly and be catchable.
	res2, err := js.Run(`fetch("").catch((e) => console.log("caught-empty", e.name));`, "empty.js")
	if err != nil {
		t.Fatalf("expected catch to handle empty URL, got %v", err)
	}
	if !strings.Contains(res2.Output, "caught-empty TypeError") {
		t.Fatalf("unexpected output: %q", res2.Output)
	}

	// Slow fetch should abort cleanly when SetTimeout triggers.
	jsSlow := New()
	jsSlow.SetTimeout(100 * time.Millisecond)
	_, err = jsSlow.Run(fmt.Sprintf(`fetch(%q).then((r) => r.text());`, srv.URL+"/slow"), "slow.js")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout on slow fetch, got %v", err)
	}
}
