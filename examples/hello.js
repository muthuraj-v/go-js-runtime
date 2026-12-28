const name = "go-js-runtime";
const nums = [1, 2, 3, 4, 5];

function sum(list) {
  return list.reduce((acc, n) => acc + n, 0);
}

console.log(`Hello from ${name}!`);
console.log("Sum:", sum(nums));
console.log("Info object:", { runtime: "Go + Goja", browser: false });
console.info("This runs with pure Go — no Chromium or Node.");
console.warn("No setTimeout or fetch yet — those come in Phase 2!");
console.error("Errors just print with a tag for now.");
