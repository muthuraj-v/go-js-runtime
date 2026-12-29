// Runs identically on both --engine goja and --engine mini!

function makeCounter(start) {
  let count = start;
  return function () {
    count = count + 1;
    return count;
  };
}

const next = makeCounter(10);
console.log("counter:", next(), next(), next());

function fib(n) {
  if (n <= 1) return n;
  return fib(n - 1) + fib(n - 2);
}
console.log("fib(10):", fib(10));

const items = [10, 20, 30];
items[1] = 25;
const info = { engine: "shared", count: items.length };
console.log("data:", items, info);
console.log("eq:", 1 == "1", 1 === "1", typeof info);
