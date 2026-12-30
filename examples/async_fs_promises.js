// Async fs.promises workflow inside os.tmpdir() — cleans up after itself.

const fs = require("fs");
const os = require("os");
const path = require("path");

const dir = path.join(os.tmpdir(), `go-js-demo-${crypto.randomUUID()}`);
const file = path.join(dir, "notes.txt");

await fs.promises.mkdir(dir, { recursive: true });
await fs.promises.writeFile(file, "line 1\n");
await fs.promises.appendFile(file, "line 2\n");

const info = await fs.promises.stat(file);
console.log("File size:", info.size, "isFile:", info.isFile());

const entries = await fs.promises.readdir(dir);
console.log("Directory entries:", entries);

const text = await fs.promises.readFile(file);
console.log("Contents:\n" + text.trim());

await fs.promises.unlink(file);
fs.unlinkSync(dir);
console.log("Cleaned up temp dir.");
