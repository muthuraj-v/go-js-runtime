package engine

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScopedPermissionsAllowlists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, "allowed-host-ok")
	}))
	defer srv.Close()

	dir := t.TempDir()
	allowedDir := filepath.Join(dir, "allowed")
	blockedDir := filepath.Join(dir, "blocked")
	_ = os.MkdirAll(allowedDir, 0o755)
	_ = os.MkdirAll(blockedDir, 0o755)

	okFile := filepath.Join(allowedDir, "ok.txt")
	badFile := filepath.Join(blockedDir, "secret.txt")
	_ = os.WriteFile(okFile, []byte("public"), 0o600)
	_ = os.WriteFile(badFile, []byte("secret"), 0o600)

	t.Setenv("GOJS_ALLOWED_VAR", "yes")
	t.Setenv("GOJS_HIDDEN_VAR", "nope")

	js := New()
	js.SetPermissions(Permissions{
		AllowNet:   true,
		NetHosts:   []string{"127.0.0.1"},
		AllowRead:  true,
		ReadPaths:  []string{allowedDir},
		AllowWrite: true,
		WritePaths: []string{allowedDir},
		AllowEnv:   true,
		EnvVars:    []string{"GOJS_ALLOWED_VAR"},
	})

	traversal := filepath.Join(allowedDir, "..", "blocked", "secret.txt")
	res, err := js.Run(fmt.Sprintf(`
		const fs = require("fs");
		console.log("read-ok", fs.readFileSync(%q));
		try { fs.readFileSync(%q); console.log("traversal ALLOWED"); } catch (e) { console.log("traversal", e.name); }
		fs.writeFileSync(%q, "saved");
		console.log("write-ok", fs.readFileSync(%q));
		try { fs.writeFileSync(%q, "bad"); console.log("write-bad ALLOWED"); } catch (e) { console.log("write-bad", e.name); }
		console.log("env", process.env.GOJS_ALLOWED_VAR, typeof process.env.GOJS_HIDDEN_VAR);
		const r1 = await fetch(%q);
		console.log("net-ok", await r1.text());
		await fetch("https://blocked.example.com").catch((e) => console.log("net-bad", e.name));
	`, okFile, traversal, filepath.Join(allowedDir, "new.txt"), filepath.Join(allowedDir, "new.txt"), badFile, srv.URL), "scoped.js")
	if err != nil {
		t.Fatalf("scoped perms test failed: %v\noutput:\n%s", err, res.Output)
	}

	for _, want := range []string{
		"read-ok public",
		"traversal PermissionDenied",
		"write-ok saved",
		"write-bad PermissionDenied",
		"env yes undefined",
		"net-ok allowed-host-ok",
		"net-bad PermissionDenied",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}
}

func TestHTTPCreateServer(t *testing.T) {
	js := New()
	res, err := js.Run(`
		const http = require("http");
		const server = http.createServer((req, res) => {
			res.setHeader("X-Test", "goja");
			res.writeHead(201, { "Content-Type": "application/json" });
			res.write('{"method":"');
			res.end(req.method + '","body":"' + req.body + '"}');
		});

		server.listen(0, "127.0.0.1", async () => {
			const addr = server.address();
			const resp = await fetch("http://127.0.0.1:" + addr.port + "/item", {
				method: "POST",
				body: "ping",
			});
			console.log("http", resp.status, resp.headers.get("x-test"), await resp.text());
			server.close(() => console.log("closed"));
		});
	`, "srv.js")
	if err != nil {
		t.Fatalf("http server test failed: %v\noutput:\n%s", err, res.Output)
	}
	for _, want := range []string{
		`http 201 goja {"method":"POST","body":"ping"}`,
		"closed",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}

	// Server listen respects AllowNet permission.
	js.SetPermissions(NoPermissions())
	_, err = js.Run(`require("http").createServer(() => {}).listen(0, "127.0.0.1");`, "blocked_srv.js")
	if err == nil || !strings.Contains(err.Error(), "PermissionDenied") {
		t.Fatalf("expected PermissionDenied for blocked server.listen, got %v", err)
	}
}

func TestCryptoOSUtilPathAndFSPromises(t *testing.T) {
	dir := t.TempDir()
	js := New()
	res, err := js.Run(fmt.Sprintf(`
		const crypto = require("crypto");
		const os = require("os");
		const util = require("util");
		const path = require("path");
		const fs = require("fs");

		const sha = crypto.createHash("sha256").update("hello").digest("hex");
		console.log("sha256", sha);
		const mac = crypto.createHmac("sha256", "key").update("msg").digest("hex");
		console.log("hmac-len", mac.length);
		console.log("rand-len", crypto.randomBytes(12).length);
		console.log("uuid-ok", /^[0-9a-f-]{36}$/.test(crypto.randomUUID()));
		console.log("os-ok", os.tmpdir().length > 0 && os.cpus().length > 0 && os.EOL.length > 0);
		console.log("fmt", util.format("a=%%s b=%%d %%%%", "x", 5));
		console.log("inspect-ok", util.inspect({ k: 1 }).indexOf('"k": 1') >= 0);

		const asyncFn = util.promisify((v, cb) => setTimeout(() => cb(null, v * 2), 5));
		console.log("promisify", await asyncFn(21));

		const parsed = path.parse("/a/b/file.js");
		console.log("parse", parsed.name, parsed.ext, path.format({ name: "x", ext: ".mjs" }));

		const sub = path.join(%q, "nested");
		const fp = path.join(sub, "f.txt");
		await fs.promises.mkdir(sub, { recursive: true });
		await fs.promises.writeFile(fp, "a");
		await fs.promises.appendFile(fp, "b");
		const st = await fs.promises.stat(fp);
		console.log("stat", st.size, st.isFile(), st.isDirectory());
		console.log("readdir", await fs.promises.readdir(sub));
		await fs.promises.unlink(fp);
		console.log("exists-after", fs.existsSync(fp));
	`, dir), "stdlib.js")
	if err != nil {
		t.Fatalf("stdlib test failed: %v\noutput:\n%s", err, res.Output)
	}

	for _, want := range []string{
		"sha256 2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
		"hmac-len 64",
		"rand-len 12",
		"uuid-ok true",
		"os-ok true",
		"fmt a=x b=5 %",
		"inspect-ok true",
		"promisify 42",
		"parse file .js x.mjs",
		"stat 2 true false",
		`readdir ["f.txt"]`,
		"exists-after false",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("missing %q in output:\n%s", want, res.Output)
		}
	}
}
