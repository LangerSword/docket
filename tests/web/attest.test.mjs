import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const { verify, sign, canonical } = await import("../../docs/assets/attest.js");

// Records are produced by the real Python signer, then checked by the browser verifier.
const py = `
import json, sys
sys.path.insert(0, ${JSON.stringify(root)})
from docket.attest import sign_record
base = {"tool": "docket", "n": 3, "int_float": 179.0, "third": 1/3, "tiny": 1e-5, "tinier": 1.5e-7,
        "edge": 0.000123, "big": 123456.789, "neg": -0.2500000000001, "sum": 0.1 + 0.2, "ok": True, "none": None,
        "uni": "caf\\u00e9 \\u2713 \\u65e5\\u672c", "esc": 'q"uote\\\\back\\nnl\\ttab',
        "nested": {"b": [1.0, 2.5, {"z": 0.00001, "a": [0.1, 1e-10]}], "a": {"y": 1, "x": 2.0}}}
out = [sign_record(base, "k-123")]
for i in range(30):
    r = dict(base); r["lift"] = 1.0 + i * 0.0137 / 3; r["srm_p"] = 10 ** (-(i % 9)) * 1.234567891; r["tiny"] = 10 ** -(i % 12) * 0.987654321
    out.append(sign_record(r, "k-123"))
print(json.dumps(out))
`;
const run = spawnSync("python3", ["-I", "-c", py], { encoding: "utf8" });
if (run.status !== 0) throw new Error("python signer failed: " + run.stderr);
const records = JSON.parse(run.stdout);

test("every Python-signed record verifies in the browser verifier", async () => {
  for (const [i, rec] of records.entries()) {
    const v = await verify(rec, "k-123");
    assert.ok(v.ok, `record ${i}: ${v.message}`);
  }
});

test("re-signing in the browser reproduces the Python signature byte for byte", async () => {
  for (const [i, rec] of records.entries()) {
    const again = await sign(rec, "k-123");
    assert.equal(again.signature.value, rec.signature.value, `record ${i}`);
  }
});

test("any edit to a number invalidates the signature", async () => {
  for (const rec of records.slice(0, 10)) {
    const bad = JSON.parse(JSON.stringify(rec));
    bad.n = bad.n + 1;
    assert.equal((await verify(bad, "k-123")).ok, false);
  }
});

test("a different key is named, not just refused", async () => {
  const v = await verify(records[0], "other-key");
  assert.equal(v.ok, false);
  assert.match(v.message, /different key/);
});

test("an unsigned record is refused", async () => {
  assert.deepEqual(await verify({ a: 1 }, "k"), { ok: false, message: "record is not signed" });
});

test("canonical form sorts keys and prints integral floats as ints", () => {
  assert.equal(canonical({ b: 1.0, a: [2.5, 0.00001] }), '{"a":[2.5,1e-05],"b":1}');
});
