// Try running twice with the same seed and frozen time:
//   go-js-runtime --seed 42 --now 2026-01-01T00:00:00Z examples/determinism_demo.js

console.log("rand 1:", Math.random());
console.log("rand 2:", Math.random());
console.log("iso:   ", new Date().toISOString());
console.log("epoch: ", Date.now());
