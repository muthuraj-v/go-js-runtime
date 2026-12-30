// Try running with:
//   go-js-runtime examples/permissions_demo.js
//   go-js-runtime --sandbox examples/permissions_demo.js
//   go-js-runtime --allow-read=. --allow-env=PATH examples/permissions_demo.js

const fs = require("fs");

try {
  const exists = fs.existsSync("README.md");
  console.log("read README.md: ALLOWED (exists=" + exists + ")");
} catch (e) {
  console.log("read README.md: BLOCKED (" + e.name + ")");
}

try {
  const keys = Object.keys(process.env);
  console.log("process.env keys visible:", keys.length);
} catch (e) {
  console.log("process.env: BLOCKED (" + e.name + ")");
}

const msg = "Permissions keep untrusted scripts locked down.";
console.log(msg);
