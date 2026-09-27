// hddn.js — the main-thread API the UI imports (Layer 1 of WASM_API.md).
//
// It hides the Web Worker behind four Promise-returning members:
//
//   hddn.hide(image, secret, seed, opts?) -> Promise<{ data, deriveMs }>
//   hddn.reveal(image, seed)              -> Promise<{ data, deriveMs }>
//   hddn.capacity(image, opts?)           -> Promise<{ maxBytes }>
//   hddn.ready                            -> Promise<void>
//
// where image/secret/seed/data are Uint8Array. On failure the returned Promise
// rejects with an Error whose `.code` is the stable contract code (WRONG_SEED,
// UNKNOWN_FORMAT, CAPACITY, …) and whose `.message` is the human-readable text —
// for WRONG_SEED, always the unified "wrong seed or corrupted image" (no oracle).
//
// The UI never sees crypto, keys, or the worker protocol — only these Promises.

// import.meta.url resolves the worker/wasm relative to this module, so the
// bundle works wherever it is served from.
const workerURL = new URL("./hddn.worker.js", import.meta.url);

let worker;
let seq = 0;
const pending = new Map();

let resolveReady;
let rejectReady;
const readyPromise = new Promise((resolve, reject) => {
  resolveReady = resolve;
  rejectReady = reject;
});

function start() {
  if (worker) return;
  worker = new Worker(workerURL);

  worker.onmessage = (ev) => {
    const msg = ev.data;
    if (msg.type === "ready") {
      resolveReady();
      return;
    }
    if (msg.type === "error") {
      rejectReady(new Error(msg.message));
      return;
    }

    const entry = pending.get(msg.id);
    if (!entry) return;
    pending.delete(msg.id);

    if (msg.ok) {
      // Resolve with the result fields (hide/reveal: { data, deriveMs };
      // capacity: { maxBytes }), dropping the transport envelope.
      const { id, ok, ...result } = msg;
      entry.resolve(result);
    } else {
      const err = new Error(msg.message);
      err.code = msg.code;
      entry.reject(err);
    }
  };

  // A worker-level error (e.g. failed wasm fetch) fails readiness and any
  // in-flight calls, rather than leaving Promises hanging forever.
  worker.onerror = (e) => {
    const err = new Error(e.message || "hddn worker error");
    err.code = "INTERNAL";
    rejectReady(err);
    for (const { reject } of pending.values()) reject(err);
    pending.clear();
  };
}

// call boots the worker on first use, waits for readiness, then dispatches one
// request and resolves when its matching response returns. Inputs are passed by
// structured clone (copied, not transferred) so the caller's buffers are not
// detached; the response buffer is transferred back by the worker.
function call(op, payload) {
  start();
  return readyPromise.then(
    () =>
      new Promise((resolve, reject) => {
        const id = ++seq;
        pending.set(id, { resolve, reject });
        worker.postMessage({ id, op, ...payload });
      }),
  );
}

export function hide(image, secret, seed, opts) {
  return call("hide", { image, secret, seed, opts });
}

export function reveal(image, seed) {
  return call("reveal", { image, seed });
}

// capacity reports the largest secret (in bytes) that hide can embed in `image`
// after applying opts.maxDimension — resolves to { maxBytes }.
export function capacity(image, opts) {
  return call("capacity", { image, opts });
}

// ready resolves once the module is loaded and callable. Accessing it (or
// calling hide/reveal) starts the worker.
export const ready = (start(), readyPromise);

export default { hide, reveal, capacity, ready };
