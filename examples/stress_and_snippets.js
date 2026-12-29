// Bigger pure-JS snippets & stress patterns run directly on go-js-runtime.

function assertEq(label, got, want) {
  const gs = JSON.stringify(got);
  const ws = JSON.stringify(want);
  if (gs !== ws) {
    throw new Error(`${label} mismatch: got ${gs}, want ${ws}`);
  }
}

// 1. LRU cache backed by Map insertion order.
class LRUCache {
  constructor(limit) {
    this.limit = limit;
    this.map = new Map();
  }
  get(key) {
    if (!this.map.has(key)) return undefined;
    const val = this.map.get(key);
    this.map.delete(key);
    this.map.set(key, val);
    return val;
  }
  set(key, val) {
    if (this.map.has(key)) this.map.delete(key);
    this.map.set(key, val);
    if (this.map.size > this.limit) {
      const oldest = this.map.keys().next().value;
      this.map.delete(oldest);
    }
  }
  keys() {
    return Array.from(this.map.keys());
  }
}

const lru = new LRUCache(3);
lru.set("a", 1);
lru.set("b", 2);
lru.set("c", 3);
lru.get("a"); // refresh "a"
lru.set("d", 4); // evicts "b"
assertEq("lru", lru.keys(), ["c", "a", "d"]);
console.log("LRU OK:", lru.keys());

// 2. Mini CSV parser handling quoted fields and escaped quotes.
function parseCSV(text) {
  const rows = [];
  let row = [];
  let field = "";
  let inQuotes = false;

  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (inQuotes) {
      if (ch === '"' && text[i + 1] === '"') {
        field += '"';
        i++;
      } else if (ch === '"') {
        inQuotes = false;
      } else {
        field += ch;
      }
    } else if (ch === '"') {
      inQuotes = true;
    } else if (ch === ",") {
      row.push(field);
      field = "";
    } else if (ch === "\n") {
      row.push(field);
      rows.push(row);
      row = [];
      field = "";
    } else if (ch !== "\r") {
      field += ch;
    }
  }
  if (field.length > 0 || row.length > 0) {
    row.push(field);
    rows.push(row);
  }
  return rows;
}

const csv = parseCSV('name,note\n"goja","fast, ""pure"" go"\nnode,v8');
assertEq("csv", csv, [
  ["name", "note"],
  ["goja", 'fast, "pure" go'],
  ["node", "v8"],
]);
console.log("CSV OK:", csv.length, "rows");

// 3. Deep object diff helper.
function diffObjects(a, b, prefix = "") {
  const changes = {};
  const keys = new Set([...Object.keys(a), ...Object.keys(b)]);
  for (const key of keys) {
    const full = prefix ? `${prefix}.${key}` : key;
    const va = a[key];
    const vb = b[key];
    if (
      va && vb &&
      typeof va === "object" && typeof vb === "object" &&
      !Array.isArray(va) && !Array.isArray(vb)
    ) {
      Object.assign(changes, diffObjects(va, vb, full));
    } else if (JSON.stringify(va) !== JSON.stringify(vb)) {
      changes[full] = { from: va, to: vb };
    }
  }
  return changes;
}

const diff = diffObjects(
  { host: "localhost", port: 8080, flags: { tls: false, debug: true } },
  { host: "localhost", port: 9090, flags: { tls: true, debug: true } }
);
assertEq("diff", Object.keys(diff).sort(), ["flags.tls", "port"]);
console.log("Diff OK:", Object.keys(diff).sort());

// 4. Memoized Fibonacci + matrix multiplication.
function memoize(fn) {
  const cache = new Map();
  return (x) => {
    if (cache.has(x)) return cache.get(x);
    const val = fn(x);
    cache.set(x, val);
    return val;
  };
}

const fastFib = memoize((n) => (n <= 1 ? n : fastFib(n - 1) + fastFib(n - 2)));
assertEq("fib(35)", fastFib(35), 9227465);

function matMul(A, B) {
  const n = A.length;
  const out = Array.from({ length: n }, () => Array(n).fill(0));
  for (let i = 0; i < n; i++) {
    for (let k = 0; k < n; k++) {
      for (let j = 0; j < n; j++) {
        out[i][j] += A[i][k] * B[k][j];
      }
    }
  }
  return out;
}

const size = 20;
const mA = Array.from({ length: size }, (_, i) =>
  Array.from({ length: size }, (__, j) => (i + j) % 7)
);
const mC = matMul(mA, mA);
console.log("MatMul OK:", size + "x" + size, "corner =", mC[0][0]);

// 5. Async promise pool limiting concurrency to 2.
async function runPool(items, limit, worker) {
  const results = new Array(items.length);
  let next = 0;
  let active = 0;
  let maxSeen = 0;

  async function runWorker() {
    while (next < items.length) {
      const idx = next++;
      active++;
      if (active > maxSeen) maxSeen = active;
      results[idx] = await worker(items[idx]);
      active--;
    }
  }

  await Promise.all(Array.from({ length: limit }, runWorker));
  return { results, maxSeen };
}

const poolOut = await runPool([1, 2, 3, 4, 5], 2, (n) =>
  new Promise((resolve) => setTimeout(() => resolve(n * 10), 5))
);
assertEq("pool-results", poolOut.results, [10, 20, 30, 40, 50]);
if (poolOut.maxSeen > 2) {
  throw new Error(`pool exceeded limit: ${poolOut.maxSeen}`);
}
console.log("Pool OK:", poolOut.results, "maxConcurrent =", poolOut.maxSeen);
