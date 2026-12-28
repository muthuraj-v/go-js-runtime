// Closures, array transforms, recursion, and JSON round-trip.

function makeCounter(start = 0) {
  let count = start;
  return {
    inc() {
      count += 1;
      return count;
    },
    value() {
      return count;
    },
  };
}

const counter = makeCounter(10);
console.log("Counter:", counter.inc(), counter.inc(), counter.value());

const nums = [5, 1, 8, 3, 10, 2];
const evenDoubled = nums
  .filter((n) => n % 2 === 0)
  .sort((a, b) => a - b)
  .map((n) => n * 2);
const total = evenDoubled.reduce((acc, n) => acc + n, 0);
console.log("Even doubled:", evenDoubled, "| total:", total);

function fib(n) {
  if (n <= 1) return n;
  return fib(n - 1) + fib(n - 2);
}
console.log("fib(10):", fib(10));

const raw = JSON.stringify({ ok: true, items: [1, 2, 3] });
const parsed = JSON.parse(raw);
console.log("JSON round-trip:", parsed);
