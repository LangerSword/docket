/* Browser-side verification of a Docket decision record.
 *
 * Mirrors docket/attest.py: HMAC-SHA256 over canonical JSON (sorted keys, no
 * whitespace, integral floats written as ints, other floats rounded to 12
 * places). The key never leaves the page: WebCrypto does the HMAC locally.
 */

const SIGNATURE_FIELD = "signature";
const ALGORITHM = "hmac-sha256";
const enc = new TextEncoder();

/* Python's repr() switches to exponent notation below 1e-4; JSON.stringify
 * does not until 1e-6. Match Python so both runtimes hash the same bytes. */
function pyNumber(x) {
  if (Number.isInteger(x)) return String(x);
  const r = Number(x.toFixed(12));
  if (Number.isInteger(r)) return String(r);
  const a = Math.abs(r);
  if (a !== 0 && a < 1e-4) {
    const [m, e] = r.toExponential().split("e");
    const sign = e[0] === "-" ? "-" : "+";
    return `${m}e${sign}${e.replace(/^[+-]/, "").padStart(2, "0")}`;
  }
  return JSON.stringify(r);
}

export function canonical(value) {
  if (value === null) return "null";
  if (typeof value === "number") return pyNumber(value);
  if (typeof value === "string" || typeof value === "boolean") return JSON.stringify(value);
  if (Array.isArray(value)) return `[${value.map(canonical).join(",")}]`;
  const keys = Object.keys(value).sort();
  return `{${keys.map((k) => `${JSON.stringify(k)}:${canonical(value[k])}`).join(",")}}`;
}

const hex = (buf) => [...new Uint8Array(buf)].map((b) => b.toString(16).padStart(2, "0")).join("");

async function hmac(key, text) {
  const k = await crypto.subtle.importKey("raw", enc.encode(key), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  return hex(await crypto.subtle.sign("HMAC", k, enc.encode(text)));
}

export async function keyId(key) {
  return hex(await crypto.subtle.digest("SHA-256", enc.encode(key))).slice(0, 12);
}

export async function sign(record, key) {
  const body = { ...record };
  delete body[SIGNATURE_FIELD];
  return { ...body, [SIGNATURE_FIELD]: { alg: ALGORITHM, key_id: await keyId(key), value: await hmac(key, canonical(body)) } };
}

function safeEqual(a, b) {
  if (a.length !== b.length) return false;
  let d = 0;
  for (let i = 0; i < a.length; i++) d |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return d === 0;
}

export async function verify(record, key) {
  const sig = record && record[SIGNATURE_FIELD];
  if (!sig || typeof sig !== "object") return { ok: false, message: "record is not signed" };
  if (sig.alg !== ALGORITHM) return { ok: false, message: `unsupported signature algorithm ${JSON.stringify(sig.alg)}` };
  const expectedId = await keyId(key);
  if (sig.key_id !== expectedId) return { ok: false, message: `signed with a different key (${sig.key_id}, expected ${expectedId})` };
  const body = { ...record };
  delete body[SIGNATURE_FIELD];
  const expected = await hmac(key, canonical(body));
  if (!safeEqual(String(sig.value || ""), expected)) return { ok: false, message: "signature does not match; the record was edited after signing" };
  return { ok: true, message: `valid ${ALGORITHM} signature, key ${expectedId}` };
}
