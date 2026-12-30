// Local HTTP server + fetch() round-trip using pure Go net/http under the hood.

const http = require("http");

const server = http.createServer((req, res) => {
  res.writeHead(200, { "Content-Type": "application/json" });
  res.end(JSON.stringify({ ok: true, method: req.method, path: req.url }));
});

server.listen(0, "127.0.0.1", async () => {
  const { port } = server.address();
  const url = `http://127.0.0.1:${port}/hello`;
  try {
    const resp = await fetch(url);
    const data = await resp.json();
    console.log("Server replied:", resp.status, data);
  } finally {
    server.close(() => console.log("Server closed cleanly."));
  }
});
