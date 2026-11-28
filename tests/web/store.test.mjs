import test from "node:test";
import assert from "node:assert/strict";

// A minimal localStorage, enough for the profile and vault paths.
const mem = new Map();
globalThis.localStorage = {
  getItem: (k) => (mem.has(k) ? mem.get(k) : null),
  setItem: (k, v) => void mem.set(k, String(v)),
  removeItem: (k) => void mem.delete(k),
};

const store = await import("../../docs/assets/store.js");

test("base64url round-trips arbitrary bytes", () => {
  const bytes = new Uint8Array(300).map((_, i) => (i * 37) % 256);
  assert.deepEqual([...store.unb64u(store.b64u(bytes))], [...bytes]);
});

test("vault: a secret survives the round trip and is not readable at rest", async () => {
  const secrets = { token: "tok_abcdef0123456789", signingKey: "key-9f3a" };
  const env = await store.seal(secrets, "correct horse battery");
  assert.equal(env.v, 1);
  assert.ok(!JSON.stringify(env).includes("tok_abcdef"), "plaintext leaked into the envelope");
  assert.deepEqual(await store.unseal(env, "correct horse battery"), secrets);
});

test("vault: a wrong passphrase is refused, not decoded to garbage", async () => {
  const env = await store.seal({ token: "x" }, "correct horse battery");
  await assert.rejects(() => store.unseal(env, "correct horse batterz"), /wrong passphrase/);
});

test("vault: a short passphrase is refused", async () => {
  await assert.rejects(() => store.seal({ token: "x" }, "short"), /at least 8/);
});

test("vault: a tampered ciphertext fails authentication", async () => {
  const env = await store.seal({ token: "x" }, "correct horse battery");
  const bytes = store.unb64u(env.ct);
  bytes[0] ^= 1;
  await assert.rejects(() => store.unseal({ ...env, ct: store.b64u(bytes) }, "correct horse battery"), /wrong passphrase/);
});

test("vault: two seals of the same secret differ (fresh salt and iv)", async () => {
  const a = await store.seal({ token: "x" }, "correct horse battery");
  const b = await store.seal({ token: "x" }, "correct horse battery");
  assert.notEqual(a.ct, b.ct);
  assert.notEqual(a.salt, b.salt);
});

test("share link: config round-trips and never carries a secret field", async () => {
  const cfg = { name: "prod", base: "https://flags.example.com", environment: "AbC123", eventsUrl: "https://flags.example.com/api/", config: '[flagsmith]\nbase = "x"\n' + "# pad\n".repeat(40), token: "SECRET", signingKey: "SECRET" };
  const packed = await store.packShare(cfg);
  const out = await store.unpackShare(packed);
  assert.equal(out.base, cfg.base);
  assert.equal(out.environment, cfg.environment);
  assert.equal(out.config, cfg.config);
  assert.ok(!JSON.stringify(out).includes("SECRET"));
  assert.ok(!Buffer.from(packed, "base64url").toString("latin1").includes("SECRET"));
});

test("share link: damaged and oversized links are refused", async () => {
  await assert.rejects(() => store.unpackShare("not-a-link"), /damaged|not a Docket/);
  await assert.rejects(() => store.unpackShare("A".repeat(7000)), /not a Docket/);
  const noise = Buffer.from(crypto.getRandomValues(new Uint8Array(9000))).toString("base64"); // incompressible
  await assert.rejects(() => store.packShare({ config: noise }), /too large/);
});

test("profiles: save, activate, remove and drop the vault with the profile", async () => {
  const p = store.profiles.save({ name: "local", base: "http://localhost:8000", environment: "ENVKEY" });
  assert.equal(store.profiles.active().id, p.id);
  await store.vault.save(p.id, { token: "t" }, "correct horse battery");
  assert.ok(store.vault.has(p.id));
  store.profiles.remove(p.id);
  assert.equal(store.profiles.list().length, 0);
  assert.ok(!store.vault.has(p.id));
});

test("workspace import rejects a foreign file", async () => {
  await assert.rejects(() => store.importWorkspace({ format: "other", v: 1 }), /not a Docket workspace/);
  await assert.rejects(() => store.importWorkspace(null), /not a Docket workspace/);
});

test("share link: a decompression bomb is refused while reading, not after", async () => {
  const bomb = JSON.stringify({ b: "https://x.test", e: "e", c: "A".repeat(3_000_000) });
  const cs = new CompressionStream("deflate-raw");
  const packed = store.b64u(new Uint8Array(await new Response(new Blob([bomb]).stream().pipeThrough(cs)).arrayBuffer()));
  assert.ok(packed.length < 6000, `the bomb should fit in a link, got ${packed.length}`);
  await assert.rejects(() => store.unpackShare(packed), /damaged|not a Docket|too large/);
});
