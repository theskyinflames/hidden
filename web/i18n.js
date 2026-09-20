// i18n.js — bundled, offline-first localisation for the UI (en / ca / es).
//
// All UI copy lives in the LOCALES dictionaries below; nothing is fetched at
// runtime, so the app keeps its zero-network property. This module only
// translates *static UI strings* — the secret, seed, and image bytes are never
// touched. Values may contain our own trusted markup (used via data-i18n-html);
// no user input is ever interpolated into HTML.

const LOCALES = {
  en: {
    "app.title": "hidden — hide a secret in a photo",
    "header.tagline":
      "Hide an encrypted secret inside an ordinary photo — entirely in your browser. Nothing you type ever leaves this tab.",
    "status.loading": "Loading…",
    "status.ready": "Ready — runs entirely in this tab.",
    "status.failed": "Failed to load: {msg}",
    "lang.label": "Language",
    "nav.aria": "Choose an action",
    "tabs.hide": "Hide a secret",
    "tabs.reveal": "Reveal a secret",
    "tabs.spec": "Spec",
    "spec.loading": "Loading the specification…",
    "spec.failed": "The specification could not be loaded: {msg}",
    "tabs.about": "About the author",
    "about.loading": "Loading…",
    "about.failed": "This page could not be loaded: {msg}",

    "hide.step1": "1 — Carrier photo (PNG or JPEG)",
    "hide.drop.aria": "Choose or drop a carrier image",
    "hide.drop.prompt": "<strong>Drop an image here</strong> or click to choose",
    "hide.step2": "2 — Secret to hide",
    "hide.secret.placeholder": "e.g. your wallet seed phrase",
    "units.bytes": "bytes",
    "counter.choose": "· choose a carrier photo to see the maximum",
    "counter.measuring": "· measuring capacity…",
    "counter.unreadable": "· couldn't read this image",
    "counter.max": "/ {max} bytes max",
    "hide.step3": "3 — Passphrase (you'll need it to reveal)",
    "field.passphrase": "Passphrase",
    "field.passphraseConfirm": "Confirm passphrase",
    "advanced.summary": "Advanced options",
    "hide.maxdim.label": "Downscale so neither side exceeds (px)",
    "hide.maxdim.help.aria": "How does downscale work?",
    "hide.maxdim.help":
      "Shrinks the carrier photo before hiding — keeping its aspect ratio, so its longest side is capped to the size you pick. A PNG's file size grows with its pixel count, so a smaller carrier makes a much smaller output. The trade-off: fewer pixels means less room, so the <strong>maximum secret size drops</strong> (watch the counter above). Choose <strong>Original</strong> to keep the full size. Downscale too far and hiding will tell you the secret no longer fits.<br />Available sizes: <code>Original</code>, <code>2048</code>, <code>1024</code>, <code>512</code>, <code>256</code>, or <code>128</code> px. It only ever shrinks — sizes larger than your photo are greyed out.",
    "hide.maxdim.original": "Original size (no downscale)",
    "hide.argon.legend": "Argon2 cost (higher = slower, stronger)",
    "hide.argon.mem": "Memory (MiB)",
    "hide.argon.time": "Passes",
    "hide.argon.threads": "Threads",
    "hide.risk":
      "Provided as-is, with no warranty — you use it at your own risk. Keep another copy of anything you can't afford to lose.",
    "hide.run": "Hide secret",
    "action.clear": "Clear",
    "hide.busy": "Hiding…",
    "hide.result.ok":
      "✓ Done. Your photo now carries the secret — the change is invisible (±1 per pixel).",
    "hide.download": "Download PNG",
    "hide.result.note":
      "The output is always a <strong>PNG</strong> (saving as JPEG would destroy the hidden data). Keep this file — the same passphrase gets your secret back.",
    "hide.mismatch": "The two passphrases don't match.",
    "hide.derived": "Key derived in {s}s.",

    "reveal.step1": "1 — Stego PNG",
    "reveal.drop.aria": "Choose or drop a stego PNG",
    "reveal.drop.prompt": "<strong>Drop the PNG here</strong> or click to choose",
    "reveal.step2": "2 — Passphrase",
    "reveal.run": "Reveal secret",
    "reveal.busy": "Revealing…",
    "reveal.result.warn":
      "⚠ This is your secret. Anyone who sees it has it. Clear it when done.",
    "reveal.show": "Show secret",
    "reveal.hideSecret": "Hide secret",
    "reveal.mask": "•••••• hidden — click “Show secret”",
    "reveal.secret.aria": "recovered secret",
    "action.copy": "Copy",
    "reveal.downloadTxt": "Download .txt",
    "reveal.clearNow": "Clear now",

    "caveats.title": "What this does and doesn't guarantee",
    "caveats.local":
      "<strong>Local only.</strong> The crypto runs in your browser; the passphrase, secret, and image never touch a network.",
    "caveats.wiping":
      "<strong>Wiping is best-effort.</strong> In a browser we can't fully scrub memory the way a native tool can — treat this honestly.",
    "caveats.png":
      "<strong>PNG output only.</strong> Don't rename it to <code>.jpg</code>; lossy compression would destroy the hidden bits.",
    "caveats.scope":
      "<strong>Scope.</strong> This hides <em>where</em> the secret is and keeps it unreadable without the passphrase; it does not promise to hide that <em>something</em> is embedded from advanced steganalysis.",
    "caveats.unaudited":
      "<strong>Unaudited.</strong> No independent party has reviewed this code or its cryptography.",
    "caveats.warranty":
      "<strong>No warranty.</strong> <code>hidden</code> is free to use and provided as-is, with no guarantee that it works, is secure, or is fit for any purpose. You use it entirely at your own risk, and the author accepts no liability for any loss arising from its use — including lost or unrecoverable secrets, inaccessible funds, or damaged files. Never let this be the only copy of something you can't afford to lose.",
    "caveats.copyright": "© 2026 Jaume Arús. All rights reserved.",

    "err.capacity":
      "That carrier is too small for this secret. Use a larger image, or reduce the downscale size.",
    "err.decode.reveal": "That file isn't a valid PNG.",
    "err.decode.hide": "That file isn't a valid PNG or JPEG.",
    "err.tooLarge": "That image is too large to process.",
    "err.checkValues": "Please check the values you entered.",
    "err.generic": "Something went wrong. Please try again.",
    "err.revealGeneric":
      "Wrong passphrase, or the image is corrupted or not a hidden image.",
  },

  ca: {
    "app.title": "hidden — amaga un secret en una foto",
    "header.tagline":
      "Amaga un secret xifrat dins d'una foto corrent — completament al teu navegador. Res del que escrius surt d'aquesta pestanya.",
    "status.loading": "S'està carregant…",
    "status.ready": "A punt — s'executa completament en aquesta pestanya.",
    "status.failed": "No s'ha pogut carregar: {msg}",
    "lang.label": "Idioma",
    "nav.aria": "Trieu una acció",
    "tabs.hide": "Amaga un secret",
    "tabs.reveal": "Revela un secret",
    "tabs.spec": "Especificació",
    "spec.loading": "S’està carregant l’especificació…",
    "spec.failed": "No s’ha pogut carregar l’especificació: {msg}",
    "tabs.about": "Sobre l’autor",
    "about.loading": "S’està carregant…",
    "about.failed": "No s’ha pogut carregar aquesta pàgina: {msg}",

    "hide.step1": "1 — Foto portadora (PNG o JPEG)",
    "hide.drop.aria": "Trieu o deixeu anar una imatge portadora",
    "hide.drop.prompt":
      "<strong>Deixeu anar una imatge aquí</strong> o feu clic per triar-ne una",
    "hide.step2": "2 — Secret a amagar",
    "hide.secret.placeholder": "p. ex. la frase llavor de la teva cartera",
    "units.bytes": "bytes",
    "counter.choose": "· trieu una foto portadora per veure el màxim",
    "counter.measuring": "· s'està mesurant la capacitat…",
    "counter.unreadable": "· no s'ha pogut llegir aquesta imatge",
    "counter.max": "/ {max} bytes màx.",
    "hide.step3": "3 — Contrasenya (la necessitareu per revelar-lo)",
    "field.passphrase": "Contrasenya",
    "field.passphraseConfirm": "Confirmeu la contrasenya",
    "advanced.summary": "Opcions avançades",
    "hide.maxdim.label": "Redueix perquè cap costat superi (px)",
    "hide.maxdim.help.aria": "Com funciona la reducció?",
    "hide.maxdim.help":
      "Redueix la foto portadora abans d'amagar-hi res — mantenint-ne la proporció, de manera que el costat més llarg quedi limitat a la mida que triïs. La mida d'un PNG creix amb el nombre de píxels, així que una portadora més petita genera una sortida molt més petita. El compromís: menys píxels vol dir menys espai, de manera que la <strong>mida màxima del secret baixa</strong> (mireu el comptador de dalt). Trieu <strong>Original</strong> per mantenir la mida completa. Si reduïu massa, en amagar-lo se us avisarà que el secret ja no hi cap.<br />Mides disponibles: <code>Original</code>, <code>2048</code>, <code>1024</code>, <code>512</code>, <code>256</code> o <code>128</code> px. Només redueix — les mides més grans que la teva foto queden desactivades.",
    "hide.maxdim.original": "Mida original (sense reducció)",
    "hide.argon.legend": "Cost d'Argon2 (més alt = més lent i fort)",
    "hide.argon.mem": "Memòria (MiB)",
    "hide.argon.time": "Passades",
    "hide.argon.threads": "Fils",
    "hide.risk":
      "Es proporciona tal com és, sense cap garantia — l'utilitzes sota la teva responsabilitat. Guarda una altra còpia de tot allò que no et pots permetre perdre.",
    "hide.run": "Amaga el secret",
    "action.clear": "Neteja",
    "hide.busy": "S'està amagant…",
    "hide.result.ok":
      "✓ Fet. La teva foto ara porta el secret — el canvi és invisible (±1 per píxel).",
    "hide.download": "Baixa el PNG",
    "hide.result.note":
      "La sortida sempre és un <strong>PNG</strong> (desar-lo com a JPEG destruiria les dades amagades). Conserveu aquest fitxer — la mateixa contrasenya recupera el secret.",
    "hide.mismatch": "Les dues contrasenyes no coincideixen.",
    "hide.derived": "Clau derivada en {s}s.",

    "reveal.step1": "1 — PNG amb secret",
    "reveal.drop.aria": "Trieu o deixeu anar un PNG amb secret",
    "reveal.drop.prompt":
      "<strong>Deixeu anar el PNG aquí</strong> o feu clic per triar-lo",
    "reveal.step2": "2 — Contrasenya",
    "reveal.run": "Revela el secret",
    "reveal.busy": "S'està revelant…",
    "reveal.result.warn":
      "⚠ Aquest és el teu secret. Qui el vegi, el té. Neteja'l quan acabis.",
    "reveal.show": "Mostra el secret",
    "reveal.hideSecret": "Amaga el secret",
    "reveal.mask": "•••••• amagat — feu clic a «Mostra el secret»",
    "reveal.secret.aria": "secret recuperat",
    "action.copy": "Copia",
    "reveal.downloadTxt": "Baixa .txt",
    "reveal.clearNow": "Neteja ara",

    "caveats.title": "Què garanteix i què no",
    "caveats.local":
      "<strong>Només local.</strong> La criptografia s'executa al teu navegador; la contrasenya, el secret i la imatge no toquen mai cap xarxa.",
    "caveats.wiping":
      "<strong>L'esborrat és el millor possible.</strong> En un navegador no podem netejar la memòria del tot com ho faria una eina nativa — sigues-ne conscient.",
    "caveats.png":
      "<strong>Sortida només en PNG.</strong> No el reanomeneu a <code>.jpg</code>; la compressió amb pèrdua destruiria els bits amagats.",
    "caveats.scope":
      "<strong>Abast.</strong> Això amaga <em>on</em> és el secret i el manté illegible sense la contrasenya; no promet amagar que <em>hi ha</em> alguna cosa incrustada davant d'una esteganàlisi avançada.",
    "caveats.unaudited":
      "<strong>Sense auditar.</strong> Cap tercer independent no ha revisat aquest codi ni la seva criptografia.",
    "caveats.warranty":
      "<strong>Sense garantia.</strong> <code>hidden</code> és d'ús gratuït i es proporciona tal com és, sense cap garantia que funcioni, que sigui segur o que serveixi per a cap propòsit concret. L'utilitzes sota la teva responsabilitat, i l'autor no accepta cap responsabilitat per cap pèrdua derivada del seu ús — inclosos secrets perduts o irrecuperables, fons inaccessibles o fitxers malmesos. No deixis que això sigui l'única còpia d'alguna cosa que no et pots permetre perdre.",
    "caveats.copyright": "© 2026 Jaume Arús. Tots els drets reservats.",

    "err.capacity":
      "Aquesta portadora és massa petita per a aquest secret. Feu servir una imatge més gran o reduïu la mida de reducció.",
    "err.decode.reveal": "Aquest fitxer no és un PNG vàlid.",
    "err.decode.hide": "Aquest fitxer no és un PNG o JPEG vàlid.",
    "err.tooLarge": "Aquesta imatge és massa gran per processar-la.",
    "err.checkValues": "Reviseu els valors que heu introduït.",
    "err.generic": "Alguna cosa ha anat malament. Torneu-ho a provar.",
    "err.revealGeneric":
      "Contrasenya incorrecta, o la imatge està malmesa o no és una imatge amb secret.",
  },

  es: {
    "app.title": "hidden — oculta un secreto en una foto",
    "header.tagline":
      "Oculta un secreto cifrado dentro de una foto corriente — por completo en tu navegador. Nada de lo que escribes sale de esta pestaña.",
    "status.loading": "Cargando…",
    "status.ready": "Listo — se ejecuta por completo en esta pestaña.",
    "status.failed": "No se pudo cargar: {msg}",
    "lang.label": "Idioma",
    "nav.aria": "Elige una acción",
    "tabs.hide": "Ocultar un secreto",
    "tabs.reveal": "Revelar un secreto",
    "tabs.spec": "Especificación",
    "spec.loading": "Cargando la especificación…",
    "spec.failed": "No se ha podido cargar la especificación: {msg}",
    "tabs.about": "Sobre el autor",
    "about.loading": "Cargando…",
    "about.failed": "No se ha podido cargar esta página: {msg}",

    "hide.step1": "1 — Foto portadora (PNG o JPEG)",
    "hide.drop.aria": "Elige o suelta una imagen portadora",
    "hide.drop.prompt": "<strong>Suelta una imagen aquí</strong> o haz clic para elegir",
    "hide.step2": "2 — Secreto a ocultar",
    "hide.secret.placeholder": "p. ej. la frase semilla de tu cartera",
    "units.bytes": "bytes",
    "counter.choose": "· elige una foto portadora para ver el máximo",
    "counter.measuring": "· midiendo la capacidad…",
    "counter.unreadable": "· no se pudo leer esta imagen",
    "counter.max": "/ {max} bytes máx.",
    "hide.step3": "3 — Contraseña (la necesitarás para revelarlo)",
    "field.passphrase": "Contraseña",
    "field.passphraseConfirm": "Confirma la contraseña",
    "advanced.summary": "Opciones avanzadas",
    "hide.maxdim.label": "Reduce para que ningún lado supere (px)",
    "hide.maxdim.help.aria": "¿Cómo funciona la reducción?",
    "hide.maxdim.help":
      "Reduce la foto portadora antes de ocultar — manteniendo su proporción, de modo que su lado más largo quede limitado al tamaño que elijas. El tamaño de un PNG crece con su número de píxeles, así que una portadora más pequeña genera una salida mucho más pequeña. La contrapartida: menos píxeles significa menos espacio, así que el <strong>tamaño máximo del secreto baja</strong> (mira el contador de arriba). Elige <strong>Original</strong> para mantener el tamaño completo. Si reduces demasiado, al ocultar se te avisará de que el secreto ya no cabe.<br />Tamaños disponibles: <code>Original</code>, <code>2048</code>, <code>1024</code>, <code>512</code>, <code>256</code> o <code>128</code> px. Solo reduce — los tamaños mayores que tu foto quedan deshabilitados.",
    "hide.maxdim.original": "Tamaño original (sin reducción)",
    "hide.argon.legend": "Coste de Argon2 (más alto = más lento y fuerte)",
    "hide.argon.mem": "Memoria (MiB)",
    "hide.argon.time": "Pasadas",
    "hide.argon.threads": "Hilos",
    "hide.risk":
      "Se proporciona tal cual, sin ninguna garantía — lo usas bajo tu propia responsabilidad. Guarda otra copia de todo lo que no puedas permitirte perder.",
    "hide.run": "Ocultar el secreto",
    "action.clear": "Limpiar",
    "hide.busy": "Ocultando…",
    "hide.result.ok":
      "✓ Hecho. Tu foto ahora lleva el secreto — el cambio es invisible (±1 por píxel).",
    "hide.download": "Descargar PNG",
    "hide.result.note":
      "La salida siempre es un <strong>PNG</strong> (guardarlo como JPEG destruiría los datos ocultos). Conserva este archivo — la misma contraseña recupera tu secreto.",
    "hide.mismatch": "Las dos contraseñas no coinciden.",
    "hide.derived": "Clave derivada en {s}s.",

    "reveal.step1": "1 — PNG con secreto",
    "reveal.drop.aria": "Elige o suelta un PNG con secreto",
    "reveal.drop.prompt": "<strong>Suelta el PNG aquí</strong> o haz clic para elegir",
    "reveal.step2": "2 — Contraseña",
    "reveal.run": "Revelar el secreto",
    "reveal.busy": "Revelando…",
    "reveal.result.warn":
      "⚠ Este es tu secreto. Quien lo vea, lo tiene. Límpialo cuando termines.",
    "reveal.show": "Mostrar el secreto",
    "reveal.hideSecret": "Ocultar el secreto",
    "reveal.mask": "•••••• oculto — haz clic en «Mostrar el secreto»",
    "reveal.secret.aria": "secreto recuperado",
    "action.copy": "Copiar",
    "reveal.downloadTxt": "Descargar .txt",
    "reveal.clearNow": "Limpiar ahora",

    "caveats.title": "Qué garantiza y qué no",
    "caveats.local":
      "<strong>Solo local.</strong> La criptografía se ejecuta en tu navegador; la contraseña, el secreto y la imagen nunca tocan una red.",
    "caveats.wiping":
      "<strong>El borrado es el mejor posible.</strong> En un navegador no podemos limpiar la memoria del todo como lo haría una herramienta nativa — sé consciente de ello.",
    "caveats.png":
      "<strong>Salida solo en PNG.</strong> No lo renombres a <code>.jpg</code>; la compresión con pérdida destruiría los bits ocultos.",
    "caveats.scope":
      "<strong>Alcance.</strong> Esto oculta <em>dónde</em> está el secreto y lo mantiene ilegible sin la contraseña; no promete ocultar que <em>hay</em> algo incrustado ante un esteganálisis avanzado.",
    "caveats.unaudited":
      "<strong>Sin auditar.</strong> Ningún tercero independiente ha revisado este código ni su criptografía.",
    "caveats.warranty":
      "<strong>Sin garantía.</strong> <code>hidden</code> es de uso gratuito y se proporciona tal cual, sin ninguna garantía de que funcione, de que sea seguro o de que sirva para ningún propósito concreto. Lo usas bajo tu propia responsabilidad, y el autor no acepta ninguna responsabilidad por ninguna pérdida derivada de su uso — incluidos secretos perdidos o irrecuperables, fondos inaccesibles o archivos dañados. Nunca dejes que esta sea la única copia de algo que no puedas permitirte perder.",
    "caveats.copyright": "© 2026 Jaume Arús. Todos los derechos reservados.",

    "err.capacity":
      "Esa portadora es demasiado pequeña para este secreto. Usa una imagen más grande o reduce el tamaño de reducción.",
    "err.decode.reveal": "Ese archivo no es un PNG válido.",
    "err.decode.hide": "Ese archivo no es un PNG o JPEG válido.",
    "err.tooLarge": "Esa imagen es demasiado grande para procesarla.",
    "err.checkValues": "Revisa los valores que has introducido.",
    "err.generic": "Algo salió mal. Inténtalo de nuevo.",
    "err.revealGeneric":
      "Contraseña incorrecta, o la imagen está dañada o no es una imagen con secreto.",
  },
};

// Endonyms for the switcher — each language named in its own language, so they
// are intentionally not translated.
export const LANGUAGES = [
  { code: "en", name: "English" },
  { code: "ca", name: "Català" },
  { code: "es", name: "Español" },
];

const SUPPORTED = LANGUAGES.map((l) => l.code);
const FALLBACK = "en";
const STORAGE_KEY = "hidden.lang";

let current = FALLBACK;

// pickInitialLocale prefers a previously saved choice, then English.
//
// The browser's Accept-Language used to decide this. It no longer does:
// English is the default for everyone who has not chosen otherwise, so the
// page a first-time visitor sees does not depend on their browser's settings.
// An explicit choice still wins, and still persists -- that is the one signal
// that says something about this site rather than about the machine.
function pickInitialLocale() {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved && SUPPORTED.includes(saved)) return saved;
  } catch { /* storage unavailable */ }
  return FALLBACK;
}

export function getLocale() {
  return current;
}

// t looks up key in the current locale, falling back to English then the key
// itself, and interpolates {name} placeholders from params.
export function t(key, params) {
  const table = LOCALES[current] || LOCALES[FALLBACK];
  const raw = table[key] ?? LOCALES[FALLBACK][key] ?? key;
  if (!params) return raw;
  return raw.replace(/\{(\w+)\}/g, (m, name) =>
    name in params ? String(params[name]) : m,
  );
}

// applyStatic translates every tagged node under root and updates the document
// title and lang. Supported attributes: data-i18n (textContent), data-i18n-html
// (innerHTML, trusted markup), data-i18n-placeholder, data-i18n-aria-label.
export function applyStatic(root = document) {
  root.querySelectorAll("[data-i18n]").forEach((el) => {
    el.textContent = t(el.dataset.i18n);
  });
  root.querySelectorAll("[data-i18n-html]").forEach((el) => {
    el.innerHTML = t(el.dataset.i18nHtml);
  });
  root.querySelectorAll("[data-i18n-placeholder]").forEach((el) => {
    el.setAttribute("placeholder", t(el.dataset.i18nPlaceholder));
  });
  root.querySelectorAll("[data-i18n-aria-label]").forEach((el) => {
    el.setAttribute("aria-label", t(el.dataset.i18nAriaLabel));
  });
  document.title = t("app.title");
  document.documentElement.lang = current;
}

// setLocale switches language, persists the choice, and re-applies static
// translations. Callers should re-render any dynamic strings afterwards.
export function setLocale(locale) {
  if (!SUPPORTED.includes(locale)) return;
  current = locale;
  try {
    localStorage.setItem(STORAGE_KEY, locale);
  } catch { /* storage unavailable */ }
  applyStatic();
}

current = pickInitialLocale();
