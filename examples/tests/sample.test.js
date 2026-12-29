const assert = require("assert");

test("basic math and deep equality", () => {
  assert.strictEqual(2 + 2, 4);
  assert.notStrictEqual(1, "1");
  assert.deepStrictEqual({ a: [1, 2, 3] }, { a: [1, 2, 3] });
  assert.throws(() => {
    throw new Error("boom");
  }, /boom/);
});

test("async promise works", async () => {
  const val = await new Promise((resolve) => setTimeout(() => resolve("ok"), 10));
  assert.strictEqual(val, "ok");
});
