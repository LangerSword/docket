/* Docket local-first store. No account, no server-side session.
 *
 *   profiles   localStorage   name, Flagsmith base URL, environment key, events URL
 *   drafts     localStorage   the release TOML being edited
 *   vault      localStorage   admin token + signing key, AES-GCM under a passphrase
 *   runs       IndexedDB      every check, so a decision has history
 *   records    IndexedDB      every signed record, re-verifiable offline
 *   share      URL hash       non-secret config, deflate + base64url
 *   workspace  a JSON file    everything above except secrets, portable across devices
 *
 * Secrets are never written in the clear and never leave the browser except
 * inside a request to the Docket API (and from there only to your Flagsmith).
 */

const LS = { profiles: "docket.profiles.v1", active: "docket.active.v1", draft: "docket.draft.v1", vault: "docket.vault.v1." };
const enc = new TextEncoder();
const dec = new TextDecoder();

/* ---------- base64url ---------- */
export function b64u(bytes) {
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}
export function unb64u(str) {
  const p = str.replace(/-/g, "+").replace(/_/g, "/");
  const bin = atob(p + "=".repeat((4 - (p.length % 4)) % 4));
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

/* ---------- vault: passphrase -> PBKDF2 -> AES-GCM ---------- */
const ITER = 250000;

async function deriveKey(pass, salt, iter) {
  const base = await crypto.subtle.importKey("raw", enc.encode(pass), "PBKDF2", false, ["deriveKey"]);
  return crypto.subtle.deriveKey({ name: "PBKDF2", salt, iterations: iter, hash: "SHA-256" }, base, { name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]);
}

export async function seal(secrets, pass) {
  if (!pass || pass.length < 8) throw new Error("use a passphrase of at least 8 characters");
  const salt = crypto.getRandomValues(new Uint8Array(16));
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const key = await deriveKey(pass, salt, ITER);
  const ct = await crypto.subtle.encrypt({ name: "AES-GCM", iv }, key, enc.encode(JSON.stringify(secrets)));
  return { v: 1, kdf: "pbkdf2-sha256", iter: ITER, salt: b64u(salt), iv: b64u(iv), ct: b64u(new Uint8Array(ct)) };
}

export async function unseal(envelope, pass) {
  if (!envelope || envelope.v !== 1) throw new Error("this vault was written by another version");
  const key = await deriveKey(pass, unb64u(envelope.salt), envelope.iter || ITER);
  try {
    const pt = await crypto.subtle.decrypt({ name: "AES-GCM", iv: unb64u(envelope.iv) }, key, unb64u(envelope.ct));
    return JSON.parse(dec.decode(pt));
  } catch {
    throw new Error("wrong passphrase");
  }
}

/* ---------- share links ---------- */
const MAX_SHARE = 6000;

/* Runs bytes through a (de)compression stream. A link is untrusted input and
 * deflate can expand about 1000:1, so output is capped while it is read. */
const MAX_UNPACKED = 262144;
async function pipe(bytes, stream, cap = Infinity) {
  const reader = new Blob([bytes]).stream().pipeThrough(stream).getReader();
  const chunks = [];
  let size = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    size += value.length;
    if (size > cap) { await reader.cancel(); throw new Error("too large"); }
    chunks.push(value);
  }
  const out = new Uint8Array(size);
  let at = 0;
  for (const c of chunks) { out.set(c, at); at += c.length; }
  return out;
}

export async function packShare(cfg) {
  const body = { b: cfg.base || "", e: cfg.environment || "", u: cfg.eventsUrl || "", n: cfg.name || "", c: cfg.config || "" };
  const packed = b64u(await pipe(enc.encode(JSON.stringify(body)), new CompressionStream("deflate-raw")));
  if (packed.length > MAX_SHARE) throw new Error("the release file is too large for a link; use the workspace file instead");
  return packed;
}

export async function unpackShare(packed) {
  if (!packed || packed.length > MAX_SHARE) throw new Error("this link is not a Docket share link");
  let body;
  try {
    body = JSON.parse(dec.decode(await pipe(unb64u(packed), new DecompressionStream("deflate-raw"), MAX_UNPACKED)));
  } catch {
    throw new Error("this link is damaged");
  }
  const str = (v, n) => (typeof v === "string" ? v.slice(0, n) : "");
  return { base: str(body.b, 300), environment: str(body.e, 200), eventsUrl: str(body.u, 300), name: str(body.n, 80), config: str(body.c, 120000) };
}

/* ---------- profiles and drafts (localStorage) ---------- */
function read(key, fallback) {
  try { const v = JSON.parse(localStorage.getItem(key)); return v ?? fallback; } catch { return fallback; }
}
function write(key, value) {
  try { localStorage.setItem(key, JSON.stringify(value)); return true; } catch { return false; }
}

export const profiles = {
  list: () => read(LS.profiles, []),
  save(p) {
    const list = profiles.list();
    const id = p.id || `p_${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
    const next = { id, name: (p.name || "").trim() || p.base, base: p.base, environment: p.environment, eventsUrl: p.eventsUrl || "", updated: Date.now() };
    const i = list.findIndex((x) => x.id === id);
    if (i >= 0) list[i] = next; else list.unshift(next);
    write(LS.profiles, list.slice(0, 24));
    write(LS.active, id);
    return next;
  },
  remove(id) {
    write(LS.profiles, profiles.list().filter((p) => p.id !== id));
    localStorage.removeItem(LS.vault + id);
    if (read(LS.active, "") === id) localStorage.removeItem(LS.active);
  },
  active: () => profiles.list().find((p) => p.id === read(LS.active, "")) || null,
  setActive: (id) => write(LS.active, id),
};

export const draft = {
  get: () => read(LS.draft, ""),
  set: (text) => write(LS.draft, String(text).slice(0, 120000)),
  clear: () => localStorage.removeItem(LS.draft),
};

export const vault = {
  has: (id) => !!localStorage.getItem(LS.vault + id),
  async save(id, secrets, pass) { write(LS.vault + id, await seal(secrets, pass)); },
  async open(id, pass) { return unseal(read(LS.vault + id, null), pass); },
  remove: (id) => localStorage.removeItem(LS.vault + id),
};

/* ---------- IndexedDB: runs and records ---------- */
const DB = "docket", MAX_RUNS = 60, MAX_RECORDS = 200;
let dbp = null;

function db() {
  if (!dbp) {
    dbp = new Promise((resolve, reject) => {
      const req = indexedDB.open(DB, 1);
      req.onupgradeneeded = () => {
        req.result.createObjectStore("runs", { keyPath: "id" });
        req.result.createObjectStore("records", { keyPath: "id" });
      };
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => reject(req.error);
    });
  }
  return dbp;
}
const wrap = (r) => new Promise((res, rej) => { r.onsuccess = () => res(r.result); r.onerror = () => rej(r.error); });
async function all(store) { const d = await db(); return wrap(d.transaction(store).objectStore(store).getAll()); }
async function put(store, value, cap) {
  const d = await db();
  await wrap(d.transaction(store, "readwrite").objectStore(store).put(value));
  const rows = (await all(store)).sort((a, b) => a.id.localeCompare(b.id));
  for (const old of rows.slice(0, Math.max(0, rows.length - cap))) await wrap((await db()).transaction(store, "readwrite").objectStore(store).delete(old.id));
}
async function clear(store) { const d = await db(); await wrap(d.transaction(store, "readwrite").objectStore(store).clear()); }

const stamp = () => new Date().toISOString().replace(/[-:T.Z]/g, "").slice(0, 14) + Math.random().toString(36).slice(2, 5);

export const runs = {
  async add(run) { const row = { id: stamp(), at: new Date().toISOString(), ...run }; await put("runs", row, MAX_RUNS); return row; },
  async list() { return (await all("runs")).sort((a, b) => b.id.localeCompare(a.id)); },
  clear: () => clear("runs"),
};
export const records = {
  async add(record, note = {}) { const row = { id: stamp(), at: new Date().toISOString(), record, ...note }; await put("records", row, MAX_RECORDS); return row; },
  async list() { return (await all("records")).sort((a, b) => b.id.localeCompare(a.id)); },
  clear: () => clear("records"),
};

/* ---------- workspace file ---------- */
export async function exportWorkspace() {
  return {
    format: "docket-workspace",
    v: 1,
    exported: new Date().toISOString(),
    note: "Contains profiles, the release draft, run history and signed records. It never contains tokens or signing keys.",
    profiles: profiles.list(),
    draft: draft.get(),
    runs: await runs.list(),
    records: await records.list(),
  };
}

export async function importWorkspace(file) {
  if (!file || file.format !== "docket-workspace" || file.v !== 1) throw new Error("this is not a Docket workspace file");
  const take = (v, n) => (Array.isArray(v) ? v.slice(0, n) : []);
  const existing = new Set(profiles.list().map((p) => p.id));
  let added = 0;
  for (const p of take(file.profiles, 24)) {
    if (p && typeof p.base === "string" && typeof p.environment === "string" && !existing.has(p.id)) {
      profiles.save({ id: typeof p.id === "string" ? p.id.slice(0, 40) : undefined, name: String(p.name || "").slice(0, 80), base: p.base.slice(0, 300), environment: p.environment.slice(0, 200), eventsUrl: String(p.eventsUrl || "").slice(0, 300) });
      added++;
    }
  }
  if (typeof file.draft === "string" && file.draft && !draft.get()) draft.set(file.draft);
  const have = new Set([...(await runs.list()).map((r) => r.id), ...(await records.list()).map((r) => r.id)]);
  let rowsIn = 0;
  for (const r of take(file.runs, MAX_RUNS)) if (r && typeof r.id === "string" && !have.has(r.id)) { await put("runs", r, MAX_RUNS); rowsIn++; }
  for (const r of take(file.records, MAX_RECORDS)) if (r && typeof r.id === "string" && r.record && !have.has(r.id)) { await put("records", r, MAX_RECORDS); rowsIn++; }
  return { profiles: added, rows: rowsIn };
}

/* A JSONL ledger line per signed record, matching `docket ledger`. */
export async function ledgerJsonl() {
  return (await records.list()).reverse().map((r) => JSON.stringify(r.record)).join("\n") + "\n";
}
