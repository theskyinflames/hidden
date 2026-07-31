// harness.cjs — Node measurement harness for the WASM spike.
//
// Runs app.wasm under Node (V8, the same engine as Chrome — a reasonable
// desktop proxy) and measures: hide/reveal wall-clock time, the Argon2
// derivation time the Go handler reports, round-trip correctness, and the peak
// WASM linear-memory size. Mobile numbers still require manual device testing.
//
// Usage: node harness.cjs   (after building app.wasm and generating testdata)

const fs = require("fs");
const path = require("path");

// wasm_exec.js assigns globalThis.Go; eval it in this CJS scope.
eval(fs.readFileSync(path.join(__dirname, "wasm_exec.js"), "utf8"));

(async () => {
  const go = new Go();
  const wasm = fs.readFileSync(path.join(__dirname, "app.wasm"));
  const { instance } = await WebAssembly.instantiate(wasm, go.importObject);
  go.run(instance); // do not await: main blocks on select{} to stay callable

  // Wait until the exported functions are registered.
  while (!globalThis.hiddenHide) {
    await new Promise((r) => setTimeout(r, 10));
  }

  const cover = new Uint8Array(
    fs.readFileSync(path.join(__dirname, "testdata", "cover.png")),
  );
  const secret = new TextEncoder().encode("spike wallet seed phrase");
  const seed = new TextEncoder().encode("correct horse battery staple");

  const memMB = () => instance.exports.mem.buffer.byteLength / (1024 * 1024);

  console.log(`carrier PNG:        ${cover.length} bytes`);
  console.log(`wasm mem (idle):    ${memMB().toFixed(0)} MiB`);

  let t = Date.now();
  const h = globalThis.hiddenHide(cover, secret, seed);
  const hideWall = Date.now() - t;
  if (!h.ok) throw new Error("hide failed: " + h.error);
  console.log(`hide wall-clock:    ${hideWall} ms  (Argon2 derive ${h.deriveMs} ms)`);
  console.log(`stego PNG:          ${h.data.length} bytes`);
  console.log(`wasm mem (peak):    ${memMB().toFixed(0)} MiB`);

  t = Date.now();
  const rev = globalThis.hiddenReveal(h.data, seed);
  const revWall = Date.now() - t;
  if (!rev.ok) throw new Error("reveal failed: " + rev.error);
  const got = new TextDecoder().decode(rev.data);
  console.log(`reveal wall-clock:  ${revWall} ms`);
  console.log(`round-trip ok:      ${got === "spike wallet seed phrase"}`);

  // Negative check: wrong seed must fail with the unified error (no oracle).
  const wrong = globalThis.hiddenReveal(h.data, new TextEncoder().encode("nope"));
  console.log(`wrong-seed rejected: ${!wrong.ok}  (${wrong.error || ""})`);

  process.exit(0);
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
