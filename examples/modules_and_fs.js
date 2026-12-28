// Demo of CommonJS require(), path, process, fs, and console extras.

const fs = require("fs");
const path = require("path");

console.time("inspect");

const helloPath = path.join(__dirname, "hello.js");
console.log("Platform:", process.platform, process.arch);
console.log("File exists:", fs.existsSync(helloPath));

const lines = fs.readFileSync(helloPath, "utf8").trim().split(/\r?\n/);
console.table([
  { item: "hello.js", lines: lines.length, ext: path.extname(helloPath) },
  { item: "platform", lines: 1, ext: process.platform },
]);

function showTrace() {
  console.trace("inside showTrace");
}
showTrace();

console.timeEnd("inspect");
