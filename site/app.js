(function () {
  const prefersReducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  const terminalDemos = {
    http: {
      cmd: "go-js-runtime examples/http_server.js",
      lines: [
        'Server replied: 200 {"method":"GET","ok":true,"path":"/hello"}',
        "Server closed cleanly.",
      ],
    },
    sandbox: {
      cmd: "go-js-runtime --sandbox examples/permissions_demo.js",
      lines: [
        "read README.md: BLOCKED (PermissionDenied)",
        "process.env keys visible: 0",
        "Permissions keep untrusted scripts locked down.",
      ],
    },
    compare: {
      cmd: "go-js-runtime --compare examples/minijs_modern.js",
      lines: [
        "=== goja (1.091ms) ===",
        "arrows: 14, 15",
        "for loop total: 18",
        "caught: sample-error",
        "finally ran: true",
        "=== mini (540µs) ===",
        "arrows: 14, 15",
        "for loop total: 18",
        "caught: sample-error",
        "finally ran: true",
        "Result: MATCH",
      ],
    },
    crypto: {
      cmd: "go-js-runtime examples/crypto_os_util.js",
      lines: [
        "SHA-256: 3cb697137a7e1ba7...",
        "HMAC: uC/LeRrOxXhZuYm0MKgmSIzi5Hn9+SMmvQoug3WkK6Q=",
        "Random hex: 4f18bcf8c3ce",
        "UUID: 2a106d98-08e2-4534-b2bc-d53706c10dab",
        "OS: Windows_NT amd64 CPUs: 8",
        'util.format: Hello goja, count=3, meta={"ok":true}',
        "util.promisify: 42",
      ],
    },
    seed: {
      cmd: "go-js-runtime --seed 42 --now 2026-01-01T00:00:00Z examples/determinism_demo.js",
      lines: [
        "rand 1: 0.3730283610466326",
        "rand 2: 0.06600049679351791",
        "iso:    2026-01-01T00:00:00.000Z",
        "epoch:  1767225600000",
      ],
    },
  };

  const featureDemos = {
    http: {
      file: "examples/http_server.js",
      cmd: "go-js-runtime examples/http_server.js",
      code: `const http = require("http");

const server = http.createServer((req, res) => {
  res.writeHead(200, { "Content-Type": "application/json" });
  res.end(JSON.stringify({ ok: true, method: req.method, path: req.url }));
});

server.listen(0, "127.0.0.1", async () => {
  const { port } = server.address();
  const resp = await fetch(\`http://127.0.0.1:\${port}/hello\`);
  console.log("Server replied:", resp.status, await resp.json());
  server.close(() => console.log("Server closed cleanly."));
});`,
      output: `Server replied: 200 {"method":"GET","ok":true,"path":"/hello"}\nServer closed cleanly.`,
    },
    perms: {
      file: "examples/permissions_demo.js",
      cmd: "go-js-runtime --allow-read=. --allow-env=PATH examples/permissions_demo.js",
      code: `const fs = require("fs");

try {
  const exists = fs.existsSync("README.md");
  console.log("read README.md: ALLOWED (exists=" + exists + ")");
} catch (e) {
  console.log("read README.md: BLOCKED (" + e.name + ")");
}

console.log("process.env keys visible:", Object.keys(process.env).length);
console.log("Permissions keep untrusted scripts locked down.");`,
      output: `# With --sandbox:\nread README.md: BLOCKED (PermissionDenied)\nprocess.env keys visible: 0\n\n# With --allow-read=. --allow-env=PATH:\nread README.md: ALLOWED (exists=true)\nprocess.env keys visible: 1`,
    },
    stdlib: {
      file: "examples/crypto_os_util.js",
      cmd: "go-js-runtime examples/crypto_os_util.js",
      code: `const crypto = require("crypto");
const os = require("os");
const util = require("util");

const hash = crypto.createHash("sha256").update("go-js-runtime").digest("hex");
console.log("SHA-256:", hash.slice(0, 16) + "...");
console.log("OS:", os.type(), os.arch(), "CPUs:", os.cpus().length);
console.log("util.format:", util.format("Hello %s, count=%d", "goja", 3));

const asyncAdd = util.promisify((a, b, cb) => setTimeout(() => cb(null, a + b), 5));
console.log("util.promisify:", await asyncAdd(19, 23));`,
      output: `SHA-256: 3cb697137a7e1ba7...\nOS: Windows_NT amd64 CPUs: 8\nutil.format: Hello goja, count=3\nutil.promisify: 42`,
    },
    fs: {
      file: "examples/async_fs_promises.js",
      cmd: "go-js-runtime examples/async_fs_promises.js",
      code: `const fs = require("fs");
const os = require("os");
const path = require("path");

const dir = path.join(os.tmpdir(), \`go-js-demo-\${crypto.randomUUID()}\`);
const file = path.join(dir, "notes.txt");

await fs.promises.mkdir(dir, { recursive: true });
await fs.promises.writeFile(file, "line 1\\n");
await fs.promises.appendFile(file, "line 2\\n");
console.log("Contents:\\n" + (await fs.promises.readFile(file)).trim());

await fs.promises.unlink(file);
fs.unlinkSync(dir);`,
      output: `File size: 14 isFile: true\nDirectory entries: ["notes.txt"]\nContents:\nline 1\nline 2\nCleaned up temp dir.`,
    },
    test: {
      file: "examples/tests/sample.test.js",
      cmd: "go-js-runtime --test examples/tests",
      code: `const assert = require("assert");

test("basic math and deep equality", () => {
  assert.strictEqual(2 + 2, 4);
  assert.notStrictEqual(1, "1");
  assert.deepStrictEqual({ a: [1, 2, 3] }, { a: [1, 2, 3] });
  assert.throws(() => { throw new Error("boom"); }, /boom/);
});

test("async promise works", async () => {
  const val = await new Promise((r) => setTimeout(() => r("ok"), 10));
  assert.strictEqual(val, "ok");
});`,
      output: `PASS basic math and deep equality (1ms)\nPASS async promise works (11ms)\n\n2 passed, 0 failed`,
    },
    mini: {
      file: "examples/minijs_modern.js",
      cmd: "go-js-runtime --compare examples/minijs_modern.js",
      code: `const double = x => x * 2;
const add = (a, b) => a + b;
console.log(\`arrows: \${double(7)}, \${add(10, 5)}\`);

let total = 0;
for (let i = 0; i < 10; i = i + 1) {
  if (i === 3) continue;
  if (i === 7) break;
  total = total + i;
}
console.log(\`for loop total: \${total}\`);

try { throw "sample-error"; }
catch (err) { console.log(\`caught: \${err}\`); }
finally { console.log("finally ran: true"); }`,
      output: `=== goja (1.091ms) ===\narrows: 14, 15\nfor loop total: 18\ncaught: sample-error\nfinally ran: true\n=== mini (540µs) ===\narrows: 14, 15\nfor loop total: 18\ncaught: sample-error\nfinally ran: true\nResult: MATCH`,
    },
  };

  const benchDatasets = {
    wins: {
      perRowScale: true,
      legend: [
        { label: "go-js-runtime (pure Go)", cls: "swatch-brand" },
        { label: "Node.js v24.14.0", cls: "swatch-node" },
      ],
      rows: [
        {
          name: "Cold startup (console.log('hi'))",
          note: "3.4x faster — median of 15 runs",
          bars: [
            { label: "Go", val: 17.68, text: "17.68 ms", cls: "bar-brand" },
            { label: "Node v24", val: 60.89, text: "60.89 ms", cls: "bar-node" },
          ],
        },
        {
          name: "Binary size (static executable)",
          note: "5.5x smaller — CGO_ENABLED=0",
          bars: [
            { label: "Go", val: 15.94, text: "15.94 MB", cls: "bar-brand" },
            { label: "Node v24", val: 87.15, text: "87.15 MB", cls: "bar-node" },
          ],
        },
        {
          name: "Peak memory (working set)",
          note: "3.1x lower RAM — 200ms timer script",
          bars: [
            { label: "Go", val: 10.56, text: "10.56 MB", cls: "bar-brand" },
            { label: "Node v24", val: 32.72, text: "32.72 MB", cls: "bar-node" },
          ],
        },
        {
          name: "16 parallel isolated VMs",
          note: "18.5x faster fresh (1.13 ms with engine.Pool)",
          bars: [
            { label: "Go", val: 7.84, text: "7.84 ms", cls: "bar-brand" },
            { label: "Node v24", val: 145.34, text: "145.34 ms", cls: "bar-node" },
          ],
        },
        {
          name: "SHA-256 on 4 MB Buffer",
          note: "Node OpenSSL wins ~1.27x (down from 333 ms!)",
          bars: [
            { label: "Go", val: 11.06, text: "11.06 ms", cls: "bar-brand" },
            { label: "Node v24", val: 8.68, text: "8.68 ms", cls: "bar-node" },
          ],
        },
      ],
      takeaway:
        "A pure-Go runtime won't outrun V8's JIT on hot loops — it wins on tiny single binaries, fast startup, low RAM, cheap parallel VMs on goroutines, and Go host calls. Each row scales to its own max bar.",
    },
    node: {
      legend: [
        { label: "Goja (pure Go)", cls: "swatch-brand" },
        { label: "Node.js v24 (V8 JIT)", cls: "swatch-node" },
      ],
      rows: [
        {
          name: "JSONRoundTrip (200 objects)",
          note: "~7.6x — Go stdlib handles JSON",
          bars: [
            { label: "Goja", val: 0.642, text: "0.642 ms", cls: "bar-brand" },
            { label: "Node v24", val: 0.084, text: "0.084 ms", cls: "bar-node" },
          ],
        },
        {
          name: "ArrayMapFilter (2,000 ints)",
          note: "~35x",
          bars: [
            { label: "Goja", val: 1.383, text: "1.383 ms", cls: "bar-brand" },
            { label: "Node v24", val: 0.039, text: "0.039 ms", cls: "bar-node" },
          ],
        },
        {
          name: "Fib20 (recursive)",
          note: "~47x — no JIT compiler",
          bars: [
            { label: "Goja", val: 3.697, text: "3.697 ms", cls: "bar-brand" },
            { label: "Node v24", val: 0.079, text: "0.079 ms", cls: "bar-node" },
          ],
        },
        {
          name: "ObjectAlloc (5,000 objects)",
          note: "~1000x — V8 eliminates dead allocs",
          bars: [
            { label: "Goja", val: 4.606, text: "4.606 ms", cls: "bar-brand" },
            { label: "Node v24", val: 0.005, text: "0.005 ms", cls: "bar-node" },
          ],
        },
      ],
      takeaway:
        "Goja is great when Go does the heavy work (HTTP, I/O, JSON) and JS handles glue logic. V8 wins easily on allocation-heavy tight loops.",
    },
    mini: {
      legend: [
        { label: "Goja (full runtime New())", cls: "swatch-brand" },
        { label: "minijs (tiny stdlib tree-walker)", cls: "swatch-amber" },
      ],
      rows: [
        {
          name: "Loop (fresh VM + 1,000 iterations)",
          note: "minijs starts lighter",
          bars: [
            { label: "Goja", val: 0.763, text: "0.763 ms", cls: "bar-brand" },
            { label: "minijs", val: 0.434, text: "0.434 ms", cls: "bar-amber" },
          ],
        },
        {
          name: "Fib15 (fresh VM + recursion)",
          note: "Goja bytecode pulls ahead",
          bars: [
            { label: "Goja", val: 0.786, text: "0.786 ms", cls: "bar-brand" },
            { label: "minijs", val: 1.214, text: "1.214 ms", cls: "bar-amber" },
          ],
        },
      ],
      takeaway:
        "Each benchmark iteration calls New() from scratch. minijs only registers console.log, so it beats Goja on a tiny loop, while Goja's bytecode VM wins comfortably once recursion heats up (~6x fewer allocations).",
    },
  };

  // Interactive hero terminal
  const termCmdEl = document.getElementById("term-cmd");
  const termOutEl = document.getElementById("term-output");
  const termTabs = Array.from(document.querySelectorAll(".term-tab"));
  const replayBtn = document.getElementById("term-replay");
  if (termCmdEl && termOutEl && replayBtn) {
    let activeTerm = "http";
    let timerIds = [];

    function clearTermTimers() {
      timerIds.forEach((id) => window.clearTimeout(id));
      timerIds = [];
    }

    function renderTerminal(key, instant) {
      activeTerm = key;
      const demo = terminalDemos[key];
      termCmdEl.textContent = demo.cmd;
      clearTermTimers();

      if (instant || prefersReducedMotion) {
        termOutEl.textContent = demo.lines.join("\n");
        return;
      }

      termOutEl.textContent = "";
      demo.lines.forEach((line, i) => {
        const id = window.setTimeout(() => {
          termOutEl.textContent += (i > 0 ? "\n" : "") + line;
        }, 90 * i);
        timerIds.push(id);
      });
    }

    termTabs.forEach((btn) => {
      btn.addEventListener("click", () => {
        termTabs.forEach((b) => {
          const selected = b === btn;
          b.classList.toggle("is-active", selected);
          b.setAttribute("aria-selected", String(selected));
        });
        renderTerminal(btn.dataset.term, false);
      });
    });

    replayBtn.addEventListener("click", () => renderTerminal(activeTerm, false));
    renderTerminal("http", true);
  }

  // Feature tabs
  const featFileEl = document.getElementById("feat-file");
  const featCmdEl = document.getElementById("feat-cmd");
  const featCodeEl = document.getElementById("feat-code");
  const featOutEl = document.getElementById("feat-output");
  const featTabs = Array.from(document.querySelectorAll(".feat-tab"));
  if (featFileEl && featCmdEl && featCodeEl && featOutEl) {
    function renderFeature(key) {
      const f = featureDemos[key];
      featFileEl.textContent = f.file;
      featCmdEl.textContent = f.cmd;
      featCodeEl.textContent = f.code;
      featOutEl.textContent = f.output;
    }

    featTabs.forEach((btn) => {
      btn.addEventListener("click", () => {
        featTabs.forEach((b) => {
          const selected = b === btn;
          b.classList.toggle("is-active", selected);
          b.setAttribute("aria-selected", String(selected));
        });
        renderFeature(btn.dataset.feat);
      });
    });
    renderFeature("http");
  }

  // Benchmarks
  const benchLegendEl = document.getElementById("bench-legend");
  const benchRowsEl = document.getElementById("bench-rows");
  const benchTakeawayEl = document.getElementById("bench-takeaway");
  const benchBtns = Array.from(document.querySelectorAll(".bench-btn"));
  if (benchLegendEl && benchRowsEl && benchTakeawayEl) {
    function renderBench(key) {
      const ds = benchDatasets[key];
      benchLegendEl.innerHTML = ds.legend
        .map(
          (item) =>
            `<span class="legend-item"><span class="swatch ${item.cls}"></span>${item.label}</span>`
        )
        .join("");

      const globalMax = Math.max(...ds.rows.flatMap((r) => r.bars.map((b) => b.val)));
      benchRowsEl.innerHTML = ds.rows
        .map((row) => {
          const maxVal = ds.perRowScale
            ? Math.max(...row.bars.map((b) => b.val))
            : globalMax;
          const barsHTML = row.bars
            .map((b) => {
              const pct = Math.max(1.2, (b.val / maxVal) * 100).toFixed(2);
              return `
                <div class="bar-line">
                  <span class="bar-label">${b.label}</span>
                  <div class="bar-track"><div class="bar-fill ${b.cls}" style="width: ${pct}%"></div></div>
                  <span class="bar-value">${b.text}</span>
                </div>
              `;
            })
            .join("");
          return `
            <div class="bench-row">
              <div class="bench-row-head">
                <span class="bench-row-name">${row.name}</span>
                <span class="bench-row-note">${row.note}</span>
              </div>
              ${barsHTML}
            </div>
          `;
        })
        .join("");
      benchTakeawayEl.textContent = ds.takeaway;
    }

    benchBtns.forEach((btn) => {
      btn.addEventListener("click", () => {
        benchBtns.forEach((b) => {
          const selected = b === btn;
          b.classList.toggle("is-active", selected);
          b.setAttribute("aria-selected", String(selected));
        });
        renderBench(btn.dataset.bench);
      });
    });
    renderBench("wins");
  }

  // Copy buttons
  document.querySelectorAll(".copy-btn").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const target = document.getElementById(btn.dataset.copyTarget);
      if (!target) return;
      try {
        await navigator.clipboard.writeText(target.textContent.trim());
        const prev = btn.textContent;
        btn.textContent = "Copied";
        btn.classList.add("is-copied");
        window.setTimeout(() => {
          btn.textContent = prev;
          btn.classList.remove("is-copied");
        }, 1400);
      } catch (_err) {
        btn.textContent = "Select & copy";
      }
    });
  });
})();
