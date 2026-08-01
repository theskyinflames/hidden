// app.js — the UI layer (Step 2, UI.md). Presentation only: it collects bytes,
// calls the hidden.* API, and renders results. No crypto or steganography lives
// here — that's all behind hidden.hide / hidden.reveal (see WASM_API.md).

import hidden from "./hidden.js";

const $ = (id) => document.getElementById(id);
const enc = new TextEncoder();
const dec = new TextDecoder();

// --- friendly, no-oracle error copy -----------------------------------------

// Reveal must not leak *why* it failed: a wrong passphrase, a tampered image,
// and an unrecognised format all collapse to one generic message (WASM_API.md).
// Only the actionable, non-secret failures get specific copy.
const GENERIC_REVEAL = "Wrong passphrase, or the image is corrupted or not a hidden image.";

function friendlyError(err, flow) {
  switch (err.code) {
    case "CAPACITY":
      return "That carrier is too small for this secret. Use a larger image, or reduce the downscale size.";
    case "DECODE":
      return flow === "reveal"
        ? "That file isn't a valid PNG."
        : "That file isn't a valid PNG or JPEG.";
    case "IMAGE_TOO_LARGE":
      return "That image is too large to process.";
    case "INVALID_ARGS":
      return err.message || "Please check the values you entered.";
    case "WRONG_SEED":
    case "UNKNOWN_FORMAT":
    case "UNSUPPORTED_VERSION":
      return GENERIC_REVEAL;
    default:
      return "Something went wrong. Please try again.";
  }
}

// --- small DOM helpers -------------------------------------------------------

function showMsg(el, text, kind) {
  el.textContent = text;
  el.className = "msg msg--" + kind;
  el.hidden = false;
}
function hideEl(el) { el.hidden = true; }

function fmtBytes(n) {
  if (n < 1024) return n + " B";
  if (n < 1024 * 1024) return (n / 1024).toFixed(0) + " KB";
  return (n / (1024 * 1024)).toFixed(1) + " MB";
}

function readFile(file) {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(new Uint8Array(r.result));
    r.onerror = () => reject(r.error);
    r.readAsArrayBuffer(file);
  });
}

async function withBusy(btn, label, fn) {
  const prev = btn.textContent;
  btn.disabled = true;
  btn.classList.add("is-busy");
  btn.setAttribute("aria-label", label);
  try {
    return await fn();
  } finally {
    btn.classList.remove("is-busy");
    btn.textContent = prev;
    btn.disabled = false;
    btn.removeAttribute("aria-label");
  }
}

// Wire a dropzone <div> + hidden <input type=file> to a callback(file).
function wireDropzone(zone, input, onFile) {
  const pick = () => input.click();
  zone.addEventListener("click", pick);
  zone.addEventListener("keydown", (e) => {
    if (e.key === "Enter" || e.key === " ") { e.preventDefault(); pick(); }
  });
  input.addEventListener("change", () => { if (input.files[0]) onFile(input.files[0]); });
  ["dragenter", "dragover"].forEach((ev) =>
    zone.addEventListener(ev, (e) => { e.preventDefault(); zone.classList.add("is-dragover"); }));
  ["dragleave", "drop"].forEach((ev) =>
    zone.addEventListener(ev, (e) => { e.preventDefault(); zone.classList.remove("is-dragover"); }));
  zone.addEventListener("drop", (e) => {
    const f = e.dataTransfer.files[0];
    if (f) { input.files = e.dataTransfer.files; onFile(f); }
  });
}

// --- hide flow ---------------------------------------------------------------

const hideState = { file: null, url: null, dims: null, capacities: null };
let hideBusy = false;

function buildOpts() {
  const opts = {};
  const maxDim = parseInt($("hide-maxdim").value, 10);
  if (Number.isFinite(maxDim) && maxDim > 0) opts.maxDimension = maxDim;

  const argon = {};
  const mem = parseInt($("hide-argon-mem").value, 10);
  const time = parseInt($("hide-argon-time").value, 10);
  const threads = parseInt($("hide-argon-threads").value, 10);
  if (Number.isFinite(mem)) argon.memoryMiB = mem;
  if (Number.isFinite(time)) argon.time = time;
  if (Number.isFinite(threads)) argon.threads = threads;
  if (Object.keys(argon).length) opts.argon = argon;

  return Object.keys(opts).length ? opts : undefined;
}

function secretBytes() {
  return enc.encode($("hide-secret").value).length;
}

// imageDims decodes just enough to read the carrier's pixel dimensions.
async function imageDims(file) {
  try {
    const bmp = await createImageBitmap(file);
    const d = { w: bmp.width, h: bmp.height };
    bmp.close();
    return d;
  } catch {
    return null;
  }
}

// currentMax returns the max secret bytes for the currently selected downscale
// size, or null if it isn't known yet (no carrier, or capacities still pending
// / failed).
function currentMax() {
  const caps = hideState.capacities;
  if (!caps || typeof caps !== "object") return null;
  const v = parseInt($("hide-maxdim").value, 10);
  return v in caps ? caps[v] : null;
}

// updateCounter shows how many bytes the secret uses and, once a carrier is
// measured, the maximum that fits — turning red when the secret is too big.
function updateCounter() {
  const used = secretBytes();
  const max = currentMax();
  $("hide-secret-used").textContent = used;
  const maxEl = $("hide-secret-max");
  if (!hideState.file) {
    maxEl.textContent = "· choose a carrier photo to see the maximum";
  } else if (hideState.capacities === "pending") {
    maxEl.textContent = "· measuring capacity…";
  } else if (max === null) {
    maxEl.textContent = "· couldn't read this image";
  } else {
    maxEl.textContent = `/ ${max} bytes max`;
  }
  $("hide-secret-counter").classList.toggle("counter--over", max !== null && used > max);
}

function overCapacity() {
  const max = currentMax();
  return max !== null && secretBytes() > max;
}

function updateHideReady() {
  $("hide-run").disabled = hideBusy || !(
    hideState.file && $("hide-secret").value && $("hide-seed").value && !overCapacity()
  );
}

// computeCapacities asks the WASM module, once per carrier, for the max secret
// each downscale preset can hold. Capacities depend only on the image (not the
// secret), so they are cached and reused as the secret changes. "Original" (0)
// is computed first so no-op (upscale) presets can reuse it.
async function computeCapacities(file, dims) {
  const image = await readFile(file);
  const longest = dims ? Math.max(dims.w, dims.h) : Infinity;
  const caps = {};
  for (const opt of $("hide-maxdim").options) {
    const s = parseInt(opt.value, 10);
    if (s > 0 && s >= longest) { caps[s] = caps[0]; continue; } // no downscale happens
    const { maxBytes } = await hidden.capacity(image, s > 0 ? { maxDimension: s } : undefined);
    caps[s] = maxBytes;
  }
  return caps;
}

// refreshDownscaleUI disables preset sizes the current state can't use — an
// upscale (>= the photo's longest side; we never upscale) or one whose capacity
// can't hold the whole secret — then refreshes the counter and Hide button.
// "Original" is never disabled; if the selected size becomes disabled we fall
// back to it.
function refreshDownscaleUI() {
  const sel = $("hide-maxdim");
  const caps = typeof hideState.capacities === "object" ? hideState.capacities : null;
  const longest = hideState.dims ? Math.max(hideState.dims.w, hideState.dims.h) : Infinity;
  const need = secretBytes();
  for (const opt of sel.options) {
    const v = parseInt(opt.value, 10);
    if (v === 0) { opt.disabled = false; continue; }
    const cap = caps && v in caps ? caps[v] : undefined;
    opt.disabled = v >= longest || (cap !== undefined && cap < need);
  }
  if (sel.selectedOptions[0] && sel.selectedOptions[0].disabled) sel.value = "0";
  updateCounter();
  updateHideReady();
}

async function runHide() {
  hideEl($("hide-result"));
  const secretText = $("hide-secret").value;
  const seedText = $("hide-seed").value;

  if (seedText !== $("hide-seed-confirm").value) {
    showMsg($("hide-msg"), "The two passphrases don't match.", "error");
    return;
  }
  hideEl($("hide-msg"));

  hideBusy = true;
  updateHideReady();
  try {
    const image = await readFile(hideState.file);
    const secret = enc.encode(secretText);
    const seed = enc.encode(seedText);
    const result = await withBusy($("hide-run"), "Hiding…", () =>
      hidden.hide(image, secret, seed, buildOpts()));

    if (hideState.url) URL.revokeObjectURL(hideState.url);
    const blob = new Blob([result.data], { type: "image/png" });
    hideState.url = URL.createObjectURL(blob);
    const dl = $("hide-download");
    dl.href = hideState.url;
    dl.download = (hideState.file.name.replace(/\.[^.]+$/, "") || "hidden") + "-hidden.png";
    showMsg($("hide-msg"), `Key derived in ${(result.deriveMs / 1000).toFixed(1)}s.`, "info");
    $("hide-result").hidden = false;
  } catch (err) {
    showMsg($("hide-msg"), friendlyError(err, "hide"), "error");
  } finally {
    hideBusy = false;
    updateHideReady();
  }
}

function clearHide() {
  $("hide-secret").value = "";
  $("hide-seed").value = "";
  $("hide-seed-confirm").value = "";
  $("hide-file").value = "";
  $("hide-maxdim").value = "0";
  hideState.file = null;
  hideState.dims = null;
  hideState.capacities = null;
  $("hide-file-info").hidden = true;
  $("hide-drop").querySelector(".dropzone__prompt").hidden = false;
  if (hideState.url) { URL.revokeObjectURL(hideState.url); hideState.url = null; }
  hideEl($("hide-msg"));
  hideEl($("hide-result"));
  refreshDownscaleUI(); // re-enable every preset, refresh counter + button
}

// --- reveal flow -------------------------------------------------------------

const revealState = { file: null, secret: "" };
let revealBusy = false;

const MASK_PLACEHOLDER = "•••••• hidden — click “Show secret”";

function updateRevealReady() {
  $("reveal-run").disabled = revealBusy || !(revealState.file && $("reveal-seed").value);
}

// renderSecret shows the recovered secret only when `shown`; otherwise a fixed
// masked placeholder (fixed so it doesn't even leak the secret's length). The
// plaintext lives in revealState.secret, not the DOM, until Show is pressed.
function renderSecret(shown) {
  const pre = $("reveal-secret");
  const btn = $("reveal-toggle");
  pre.dataset.shown = shown ? "1" : "0";
  pre.classList.toggle("secret--masked", !shown);
  pre.textContent = shown ? revealState.secret : MASK_PLACEHOLDER;
  btn.textContent = shown ? "Hide secret" : "Show secret";
  btn.setAttribute("aria-expanded", String(shown));
}

async function runReveal() {
  hideEl($("reveal-result"));
  hideEl($("reveal-msg"));

  revealBusy = true;
  updateRevealReady();
  try {
    const image = await readFile(revealState.file);
    const seed = enc.encode($("reveal-seed").value);
    const result = await withBusy($("reveal-run"), "Revealing…", () =>
      hidden.reveal(image, seed));
    revealState.secret = dec.decode(result.data);
    renderSecret(false); // masked by default — the user opts in to seeing it
    $("reveal-result").hidden = false;
  } catch (err) {
    showMsg($("reveal-msg"), friendlyError(err, "reveal"), "error");
  } finally {
    revealBusy = false;
    updateRevealReady();
  }
}

function clearRevealSecret() {
  revealState.secret = "";
  renderSecret(false);
  hideEl($("reveal-result"));
}

function clearReveal() {
  $("reveal-seed").value = "";
  $("reveal-file").value = "";
  revealState.file = null;
  $("reveal-file-info").hidden = true;
  $("reveal-drop").querySelector(".dropzone__prompt").hidden = false;
  hideEl($("reveal-msg"));
  clearRevealSecret();
  updateRevealReady();
}

// --- tabs --------------------------------------------------------------------

function selectTab(tabId) {
  for (const tab of document.querySelectorAll(".tab")) {
    const on = tab.id === tabId;
    tab.setAttribute("aria-selected", String(on));
    $(tab.dataset.panel).hidden = !on;
  }
  // Switching away from a flow clears its sensitive state.
  if (tabId === "tab-hide") clearReveal();
  else clearHide();
}

// --- bootstrap ---------------------------------------------------------------

function setFileInfo(infoEl, dropEl, file, dims) {
  const dimStr = dims ? ` · ${dims.w}×${dims.h}` : "";
  infoEl.textContent = `${file.name} — ${fmtBytes(file.size)}${dimStr}`;
  infoEl.hidden = false;
  dropEl.querySelector(".dropzone__prompt").hidden = true;
}

function init() {
  // Hide flow wiring.
  let carrierSeq = 0;
  wireDropzone($("hide-drop"), $("hide-file"), async (f) => {
    const seq = ++carrierSeq;
    hideState.file = f;
    hideState.dims = null;
    hideState.capacities = "pending";
    setFileInfo($("hide-file-info"), $("hide-drop"), f);
    updateCounter();
    updateHideReady();

    const dims = await imageDims(f);
    if (seq !== carrierSeq) return; // superseded by a newer carrier
    hideState.dims = dims;
    setFileInfo($("hide-file-info"), $("hide-drop"), f, dims);

    let caps;
    try { caps = await computeCapacities(f, dims); }
    catch { caps = "error"; }
    if (seq !== carrierSeq) return;
    hideState.capacities = caps;
    refreshDownscaleUI();
  });
  // Typing may push the secret past a preset's capacity, so re-evaluate which
  // downscale sizes are allowed as well as the counter.
  $("hide-secret").addEventListener("input", refreshDownscaleUI);
  $("hide-seed").addEventListener("input", updateHideReady);
  // Choosing a different size doesn't change which options are valid, only the
  // reported max — so just refresh the counter and button.
  $("hide-maxdim").addEventListener("change", () => { updateCounter(); updateHideReady(); });
  $("hide-run").addEventListener("click", runHide);
  $("hide-clear").addEventListener("click", clearHide);

  // Reveal flow wiring.
  wireDropzone($("reveal-drop"), $("reveal-file"), (f) => {
    revealState.file = f;
    setFileInfo($("reveal-file-info"), $("reveal-drop"), f);
    updateRevealReady();
  });
  $("reveal-seed").addEventListener("input", updateRevealReady);
  $("reveal-run").addEventListener("click", runReveal);
  $("reveal-clear").addEventListener("click", clearReveal);
  $("reveal-toggle").addEventListener("click", () => {
    renderSecret($("reveal-secret").dataset.shown !== "1");
  });
  $("reveal-hide-secret").addEventListener("click", clearRevealSecret);
  $("reveal-copy").addEventListener("click", async () => {
    try { await navigator.clipboard.writeText(revealState.secret); } catch { /* clipboard blocked */ }
  });
  $("reveal-download-secret").addEventListener("click", () => {
    const blob = new Blob([revealState.secret], { type: "text/plain" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url; a.download = "secret.txt"; a.click();
    URL.revokeObjectURL(url);
  });

  // Inline help: each (?) toggle shows/hides the element named by aria-controls.
  for (const btn of document.querySelectorAll(".help-toggle")) {
    btn.addEventListener("click", () => {
      const target = $(btn.getAttribute("aria-controls"));
      const willShow = target.hidden;
      target.hidden = !willShow;
      btn.setAttribute("aria-expanded", String(willShow));
    });
  }

  // Tabs.
  for (const tab of document.querySelectorAll(".tab")) {
    tab.addEventListener("click", () => selectTab(tab.id));
  }

  // Best-effort: drop sensitive fields if the page is being unloaded.
  window.addEventListener("beforeunload", () => { clearHide(); clearReveal(); });

  // Gate the UI on the wasm module being ready.
  hidden.ready.then(
    () => { $("status").textContent = "Ready — runs entirely in this tab."; $("status").className = "status status--ready"; },
    (err) => { $("status").textContent = "Failed to load: " + (err.message || err); $("status").className = "status status--error"; },
  );
}

init();
