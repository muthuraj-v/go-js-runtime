// Built-in crypto, os, util, and path.parse/format demo.

const crypto = require("crypto");
const os = require("os");
const util = require("util");
const path = require("path");

const hash = crypto.createHash("sha256").update("go-js-runtime").digest("hex");
console.log("SHA-256:", hash.slice(0, 16) + "...");

const mac = crypto.createHmac("sha256", "secret").update("payload").digest("base64");
console.log("HMAC:", mac);

console.log("Random hex:", crypto.randomBytes(6).toString("hex"));
console.log("UUID:", crypto.randomUUID());

console.log("OS:", os.type(), os.arch(), "CPUs:", os.cpus().length);

const formatted = util.format("Hello %s, count=%d, meta=%j", "goja", 3, { ok: true });
console.log("util.format:", formatted);

const parsed = path.parse(path.join("src", "app", "index.js"));
console.log("path.parse:", parsed);
console.log("path.format:", path.format(parsed));

const asyncAdd = util.promisify((a, b, cb) => setTimeout(() => cb(null, a + b), 5));
const sum = await asyncAdd(19, 23);
console.log("util.promisify:", sum);
