// Demo of Web standard globals, Buffer, and EventEmitter in pure Go.

const { Buffer: Buf } = require("buffer");
const EventEmitter = require("events");

const url = new URL("/search?q=goja&tag=go", "https://example.com");
console.log("URL:", url.href, "| q =", url.searchParams.get("q"));

const enc = new TextEncoder();
const dec = new TextDecoder();
const bytes = enc.encode("pure Go JS!");
console.log("TextEncoder/Decoder:", bytes.length, "bytes ->", dec.decode(bytes));

console.log("Base64:", btoa("hello"), "->", atob(btoa("hello")));
console.log("UUID:", crypto.randomUUID());
console.log("perf.now():", performance.now().toFixed(3), "ms");

const buf = Buf.from("go-js-runtime");
console.log("Buffer hex:", buf.toString("hex"));

const clone = structuredClone({ nested: [1, 2, 3] });
clone.nested.push(4);
console.log("structuredClone:", clone);

const ctrl = new AbortController();
ctrl.signal.addEventListener("abort", () => console.log("AbortSignal fired:", ctrl.signal.reason));
ctrl.abort("done");

const ee = new EventEmitter();
ee.on("greet", (name) => console.log("EventEmitter greet:", name));
ee.emit("greet", "world");
