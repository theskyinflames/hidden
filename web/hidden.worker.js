// hidden.worker.js — the Web Worker that runs the WASM module off the UI thread.
//
// Argon2id is ~7× slower in WASM than native (~1.3 s on desktop, more on mobile;
// see spike/wasm/README.md) and blocks whatever thread it runs on. Running it
// here keeps the UI thread responsive. This worker owns the wasm instance and
// speaks the request/response protocol documented in web/README.md; the
// Promise-returning API the UI imports lives in hidden.js.
//
// Classic (non-module) worker: wasm_exec.js is a global-installing script, so it
// is pulled in with importScripts rather than an ES import.

importScripts("./wasm_exec.js");

const go = new Go();

// boot loads and starts the wasm module, then waits until the Go side has
// registered its exports before announcing readiness.
async function boot() {
  let instance;
  try {
    // instantiateStreaming is fastest but needs the correct
    // application/wasm MIME type; fall back to a buffered instantiate when the
    // server mislabels it (common on static hosts / file://-style setups).
    ({ instance } = await WebAssembly.instantiateStreaming(
      fetch("./hidden.wasm"),
      go.importObject,
    ));
  } catch {
    const bytes = await (await fetch("./hidden.wasm")).arrayBuffer();
    ({ instance } = await WebAssembly.instantiate(bytes, go.importObject));
  }

  // Do not await: main() blocks on select{} to keep the exports callable.
  go.run(instance);
  while (!self.hiddenHide || !self.hiddenReveal) {
    await new Promise((r) => setTimeout(r, 10));
  }
  self.postMessage({ type: "ready" });
}

boot().catch((e) =>
  self.postMessage({ type: "error", message: String((e && e.message) || e) }),
);

// Request handler. Each request carries a numeric id the wrapper uses to
// correlate the response. The raw wasm exports already return the frozen
// { ok, data, deriveMs } / { ok:false, code, message } shape, so we forward it
// verbatim, transferring the result buffer back to avoid a copy.
self.onmessage = (ev) => {
  const msg = ev.data;
  if (!msg || typeof msg.id !== "number") return;
  const { id, op } = msg;

  let res;
  try {
    if (op === "hide") {
      res = self.hiddenHide(msg.image, msg.secret, msg.seed, msg.opts);
    } else if (op === "reveal") {
      res = self.hiddenReveal(msg.image, msg.seed);
    } else if (op === "capacity") {
      res = self.hiddenCapacity(msg.image, msg.opts);
    } else {
      res = { ok: false, code: "INVALID_ARGS", message: "unknown op: " + op };
    }
  } catch (e) {
    res = { ok: false, code: "INTERNAL", message: String((e && e.message) || e) };
  }

  const transfer = res.ok && res.data ? [res.data.buffer] : [];
  self.postMessage({ id, ...res }, transfer);
};
