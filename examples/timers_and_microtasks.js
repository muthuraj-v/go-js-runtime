// Demo of the Phase 2 event loop: sync -> microtasks/promises -> timers -> interval.

console.log("1. sync start");
fetch("https://httpbin.org/json")
  .then((r) => r.json())
  .then((d) => console.log(d));

setTimeout(() => {
  console.log("5. setTimeout(20ms)");
}, 20);

setTimeout(() => {
  console.log("4. setTimeout(0ms)");
}, 0);

Promise.resolve("from promise").then((msg) => {
  console.log("3. Promise.then:", msg);
});

queueMicrotask(() => {
  console.log("3. queueMicrotask");
});

let ticks = 0;
const id = setInterval(() => {
  ticks += 1;
  console.log(`6. setInterval tick ${ticks}/3`);
  if (ticks === 3) {
    clearInterval(id);
    console.log("7. interval cleared — event loop exits cleanly!");
  }
}, 15);

console.log("2. sync end");
