// Safe probe showing which JS/runtime APIs exist in Goja right now
// and which ones are missing (our roadmap for Phase 2+).

const globalsToCheck = [
  "console",
  "Promise",
  "Proxy",
  "BigInt",
  "WeakMap",
  "Intl",
  "setTimeout",
  "setInterval",
  "queueMicrotask",
  "fetch",
  "require",
  "fs",
  "process",
  "Buffer",
  "crypto",
  "structuredClone",
];

const available = [];
const missing = [];

for (const name of globalsToCheck) {
  const present = typeof globalThis[name] !== "undefined";
  if (present) {
    available.push(name);
  } else {
    missing.push(name);
  }
}

console.log("Available:", available.join(", "));
console.log("Missing:  ", missing.join(", "));

// Check basic Promise behavior without an event loop yet.
if (typeof Promise !== "undefined") {
  let ran = false;
  Promise.resolve("ok").then((val) => {
    ran = true;
    console.log("Promise.then fired:", val);
  });
  console.log("Promise.then ran synchronously?", ran);
}
