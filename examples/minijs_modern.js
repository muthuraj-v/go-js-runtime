// Modern syntax that runs identically on both --engine goja and --engine mini!

const double = x => x * 2;
const add = (a, b) => a + b;
console.log(`arrows: ${double(7)}, ${add(10, 5)}`);

let total = 0;
for (let i = 0; i < 10; i = i + 1) {
  if (i === 3) continue;
  if (i === 7) break;
  total = total + i;
}
console.log(`for loop total: ${total}`);

let finalized = false;
try {
  throw "sample-error";
} catch (err) {
  console.log(`caught: ${err}`);
} finally {
  finalized = true;
}
console.log(`finally ran: ${finalized}`);
