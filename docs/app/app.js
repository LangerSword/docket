import { profiles, draft, vault, runs, records, packShare, unpackShare, exportWorkspace, importWorkspace, ledgerJsonl } from "../assets/store.js";
import { armLines, intervalLine, parseGuardrail, fmt } from "../assets/ascii.js";
import { verify as verifyRecord } from "../assets/attest.js";
import { renderRelease } from "../assets/pixel.js";

const API = String(window.DOCKET_API || "http://127.0.0.1:8765").replace(/\/+$/, "");
const $ = (id) => document.getElementById(id);
/* Every value that reaches innerHTML below (experiment labels, reasons, check
 * details, file names) comes from a remote Flagsmith or a user file, so it is
 * untrusted. esc() is applied at each interpolation; the only unescaped
 * fragments are constants in this file. tests/web/console_e2e.py feeds a
 * script payload through the API and asserts nothing executes. */
const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const KIND = { winner: "go", losing: "stop", guardrail: "stop", broken: "stop", inconclusive: "warn", collecting: "warn", unreachable: "warn", cleared: "go", blocked: "stop" };
const kindOf = (s) => KIND[s] || "warn";
const hostOf = (u) => { try { return new URL(u).host; } catch { return String(u || ""); } };

const S = {
  mode: "demo",          // demo | live | saved
  docket: null,          // the docket on screen
  demo: null,            // recorded file, loaded once
  record: null, recordMd: "",
  busy: false,
  secrets: { token: "", signingKey: "" },
  checkedFp: null,       // fingerprint of the connection + file the live check ran on
  profileId: "",
  sampleToml: "",
  wipeArmed: false,
};

/* ---------- small UI helpers ---------- */
let toastTimer = 0;
function toast(text, bad = false) {
  const el = $("toast");
  el.textContent = text; el.classList.toggle("is-bad", bad); el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.hidden = true; }, bad ? 6500 : 3800);
}
function hint(id, text, bad = false) { const el = $(id); el.textContent = text || ""; el.classList.toggle("is-bad", !!bad); }
function download(name, text, type = "application/json") {
  const url = URL.createObjectURL(new Blob([text], { type }));
  const a = Object.assign(document.createElement("a"), { href: url, download: name });
  document.body.appendChild(a); a.click(); a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 2000);
}
const when = (iso) => { try { return new Date(iso).toLocaleString(); } catch { return iso; } };

function setFlow(step, note) {
  const order = ["connect", "check", "decide", "ship"];
  const at = order.indexOf(step);
  document.querySelectorAll("#flow li[data-step]").forEach((li) => {
    const i = order.indexOf(li.dataset.step);
    li.classList.toggle("is-on", i === at);
    li.classList.toggle("is-done", i < at);
  });
  if (note) $("flow-note").textContent = note;
}

/* ---------- API ---------- */
async function api(path, body) {
  const bridge = window.__TAURI__ && window.__TAURI__.core && window.__TAURI__.core.invoke;
  let status, data;
  if (typeof bridge === "function") {
    const r = await bridge("docket_api", { base: API, path, body });
    status = (r && r.status) || 0; data = (r && r.body) || {};
  } else {
    let res;
    try {
      res = await fetch(API + path, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
    } catch {
      throw Object.assign(new Error("Docket could not reach its API. Check your network and try again."), { status: 0 });
    }
    status = res.status; data = await res.json().catch(() => ({}));
  }
  if (status < 200 || status > 299) {
    const detail = (data && data.error) || {};
    throw Object.assign(new Error(detail.message || `Request failed with ${status}`), { status, detail });
  }
  return data;
}
function errorText(e) {
  const d = e && e.detail;
  if (d && Array.isArray(d.details) && d.details.length) return `${e.message}: ` + d.details.map((x) => `${x.field ? x.field + " " : ""}${x.message}`).join("; ");
  if (e && e.status === 429) return "Too many checks in a minute. Wait a moment and run it again.";
  return (e && e.message) || "Docket could not complete the request.";
}

/* ---------- connection model ---------- */
const val = (id) => $(id).value.trim();
const conn = () => ({ base: val("f-base"), environment: val("f-env"), eventsUrl: val("f-events"), name: val("f-name"), config: $("f-config").value, token: S.secrets.token });
const fingerprint = () => { const c = conn(); return [c.base, c.environment, c.eventsUrl, c.config].join("\u0001"); };
const caseCount = (toml) => (String(toml).match(/^\s*\[\[experiment\]\]/gm) || []).length;
function connProblems() {
  const c = conn(), out = [];
  if (!/^https?:\/\/[^\s/]+/i.test(c.base)) out.push(["f-base", "Enter the Flagsmith base URL, starting with https://"]);
  if (!/^[A-Za-z0-9_-]+$/.test(c.environment)) out.push(["f-env", "The environment key uses letters, digits, dash and underscore only."]);
  if (!c.token) out.push(["f-token", "Add an admin API token. It stays in memory unless you choose to keep it."]);
  if (!caseCount(c.config)) out.push(["f-config", "The release file has no [[experiment]] cases."]);
  return out;
}
const canShip = () => S.mode === "live" && S.docket && S.docket.state === "cleared" && S.checkedFp === fingerprint();

/* ---------- rendering ---------- */
function chip(kind, text) { return `<span class="chip is-${kind}"><i></i>${esc(text)}</span>`; }

function evidenceText(c) {
  const v = c.verdict, L = [];
  armLines(v.arms || {}).forEach((l) => L.push(esc(l)));
  const inf = v.inference || {};
  for (const k of Object.keys(inf)) {
    const i = inf[k];
    const lo = Math.min(-0.25, i.ci_low - 0.1), hi = Math.max(0.5, i.ci_high * 1.1);
    const crosses = i.ci_low <= 0 && i.ci_high >= 0;
    L.push("");
    L.push(esc(`${fmt.pad(k, 9)} lift ${fmt.pct(i.lift)}   95% [${fmt.pct(i.ci_low)}, ${fmt.pct(i.ci_high)}]   chance to win ${(i.chance_to_win * 100).toFixed(1)}%`));
    L.push(`<span class="t-${crosses ? "warn" : "go"}">${esc("          " + intervalLine(i.ci_low, i.ci_high, i.lift, { min: lo, max: hi }))}</span>`);
    L.push(`<span class="t-dim">${esc(`          ${fmt.pct(lo, 0)}${" ".repeat(34)}${fmt.pct(hi, 0)}   ┊ = no change`)}</span>`);
  }
  const g = parseGuardrail(v.reasons);
  if (g) {
    const lo = Math.min(-0.25, g.lo - 0.1), hi = Math.max(g.hi * 1.05, g.tol + 0.5);
    L.push("");
    L.push(esc(`guardrail ${g.metric}   95% [${fmt.pct(g.lo)}, ${fmt.pct(g.hi)}]   tolerance ${fmt.pct(g.tol)} (┊)`));
    L.push(`<span class="t-stop">${esc("          " + intervalLine(g.lo, g.hi, (g.lo + g.hi) / 2, { min: lo, max: hi }))}</span>`);
  }
  if (typeof v.srm_p === "number") L.push("", `<span class="t-dim">${esc(`sample ratio p = ${v.srm_p.toFixed(4)}   as of ${v.as_of || "n/a"}`)}</span>`);
  return L.join("\n");
}

function caseCard(c) {
  const kind = kindOf(c.state);
  const checks = [...(c.checks || [])].sort((a, b) => ({ fail: 0, warn: 1, pass: 2 }[a.status] ?? 3) - ({ fail: 0, warn: 1, pass: 2 }[b.status] ?? 3));
  const reasons = (c.verdict.reasons || []).map((r) => `<li class="${/guardrail|losing|broken/i.test(r) ? "is-stop" : ""}">${esc(r)}</li>`).join("");
  const rows = checks.map((k) => `<li><span class="st ${esc(k.status)}">${esc(k.status)}</span><span>${esc(k.name)}: ${esc(k.detail)}${k.fix ? `<span class="fix">fix: ${esc(k.fix)}</span>` : ""}</span></li>`).join("");
  return `<article class="case is-${kind === "go" ? "go" : kind === "stop" ? "stop" : ""}">
    <header class="case-head"><h3><span class="px">#${esc(c.id)}</span>${esc(c.label)}</h3>${chip(kind, c.state)}</header>
    <div class="case-body"><ul class="reasons">${reasons}</ul><pre class="ascii" tabindex="0" aria-label="Evidence for ${esc(c.label)}">${evidenceText(c)}</pre><ul class="checks">${rows}</ul></div>
  </article>`;
}

function render() {
  const d = S.docket;
  const cases = (d && d.cases) || [];
  const cleared = cases.filter((c) => c.state === "winner").length;
  const kind = d ? kindOf(d.state) : "warn";
  $("verdict").className = "verdict is-" + (d ? (d.state === "cleared" ? "cleared" : d.state === "blocked" ? "blocked" : "pending") : "pending");
  $("verdict-title").textContent = d ? d.release : "No docket";
  $("verdict-eyebrow").textContent = S.mode === "live" ? `Live check on ${hostOf(conn().base)}` : S.mode === "saved" ? "Saved check from this device" : "Recorded docket, not your instance";
  $("verdict-line").textContent = d ? `${d.state.toUpperCase()}: ${cleared} of ${cases.length} cases cleared, exit ${d.exit_code}. ${d.state === "cleared" ? "Every case passed its audit and its gate." : d.state === "blocked" ? "One refused case blocks the whole release." : ""}` : "";
  $("cases").innerHTML = cases.map(caseCard).join("");
  const chipEl = $("mode-chip");
  chipEl.className = "chip is-" + (S.mode === "live" ? kind : "warn");
  $("mode-text").textContent = S.mode === "live" ? "Live" : S.mode === "saved" ? "Saved" : "Recorded";

  const ready = connProblems().length === 0;
  $("run-btn").textContent = S.busy ? "Checking..." : ready ? "Run check" : "Replay recorded docket";
  $("run-btn").disabled = S.busy;
  $("ship-btn").disabled = S.busy || !canShip();
  let help = "";
  if (!ready && S.mode === "demo") help = "This is a recorded docket. Fill in the connection and the release file, then run a check on your own Flagsmith.";
  else if (S.mode === "demo" || S.mode === "saved") help = "Ship is off: only a fresh live check can ship.";
  else if (d && d.state !== "cleared") help = "Ship is off: the docket is blocked. Fix the refused case and run the check again.";
  else if (!canShip()) help = "Ship is off: the connection or release file changed since the last check. Run the check again.";
  else help = "Cleared. Ship asks for a signing key and a typed confirmation.";
  hint("action-help", help);
  renderRelease($("line"), cases, d ? d.state : "");
  $("line").setAttribute("aria-label", d ? `Release ${d.release} is ${d.state}: ${cleared} of ${cases.length} cases cleared.` : "No release loaded.");
}

/* ---------- history ---------- */
async function renderHistory() {
  const [rs, rc] = await Promise.all([runs.list(), records.list()]);
  $("hist-count").textContent = String(rs.length + rc.length);
  $("runs-empty").hidden = rs.length > 0; $("recs-empty").hidden = rc.length > 0;
  $("runs-list").innerHTML = rs.map((r) => `<li><button type="button" data-run="${esc(r.id)}"><span>${esc(r.release)}: ${esc(r.state)} (${r.cleared}/${r.total} cleared)</span><span class="meta">${esc(when(r.at))} on ${esc(r.host)}</span></button></li>`).join("");
  $("recs-list").innerHTML = rc.map((r) => `<li><button type="button" data-rec="${esc(r.id)}"><span>${esc(r.record.release || "release")}, key ${esc((r.record.signature && r.record.signature.key_id) || "none")}</span><span class="meta">${esc(when(r.at))}</span></button></li>`).join("");
}

/* ---------- tabs ---------- */
function showTab(name) {
  for (const t of ["decision", "record", "history"]) {
    const on = t === name;
    $("tab-" + t).setAttribute("aria-selected", String(on));
    $("tab-" + t).tabIndex = on ? 0 : -1;
    $("view-" + t).hidden = !on;
  }
  if (name === "history") renderHistory();
  if (name === "decision") render();
}

/* ---------- record view ---------- */
function showRecord(record, md = "", note = "") {
  S.record = record; S.recordMd = md;
  $("record-empty").hidden = true; $("record-body").hidden = false;
  $("rec-title").textContent = record.release || "release";
  const n = (record.experiments || []).length;
  $("rec-line").textContent = `${n} experiment${n === 1 ? "" : "s"}, generated ${when(record.generated_at)}${record.signature ? `, signed with key ${record.signature.key_id}` : ", not signed"}.${note ? " " + note : ""}`;
  $("rec-text").value = JSON.stringify(record, null, 2);
  $("rec-md").hidden = !md;
  $("verify-out").textContent = ""; $("verify-out").className = "verify-out";
  showTab("record");
}

async function doVerify(event) {
  event.preventDefault();
  const out = $("verify-out");
  let rec;
  try { rec = JSON.parse($("rec-text").value); } catch { out.textContent = "The record is not valid JSON."; out.className = "verify-out is-stop"; return; }
  const key = $("rec-key").value;
  if (!key) { out.textContent = "Enter the signing key."; out.className = "verify-out is-stop"; return; }
  const r = await verifyRecord(rec, key);
  out.textContent = (r.ok ? "VALID: " : "REFUSED: ") + r.message;
  out.className = "verify-out " + (r.ok ? "is-go" : "is-stop");
}

/* ---------- connection form ---------- */
function fillProfileSelect() {
  const sel = $("f-profile"), list = profiles.list();
  sel.innerHTML = `<option value="">New connection</option>` + list.map((p) => `<option value="${esc(p.id)}">${esc(p.name)} (${esc(hostOf(p.base))})</option>`).join("");
  sel.value = S.profileId;
  $("forget-conn").disabled = !S.profileId;
  $("conn-note").textContent = S.profileId ? "saved" : "not saved";
}
function applyProfile(p) {
  S.profileId = p ? p.id : "";
  $("f-name").value = p ? p.name : ""; $("f-base").value = p ? p.base : ""; $("f-env").value = p ? p.environment : ""; $("f-events").value = p ? p.eventsUrl : "";
  S.secrets = { token: "", signingKey: "" }; $("f-token").value = "";
  $("v-remember").checked = !!(p && vault.has(p.id));
  hint("v-state", p && vault.has(p.id) ? "Encrypted secrets are saved for this connection. Enter the passphrase to unlock them." : "");
  fillProfileSelect();
}
async function saveConnection(e) {
  e.preventDefault();
  hint("conn-error", "");
  const c = conn();
  if (!/^https?:\/\/[^\s/]+/i.test(c.base)) { hint("conn-error", "Enter the Flagsmith base URL, starting with https://", true); $("f-base").focus(); return; }
  if (!/^[A-Za-z0-9_-]+$/.test(c.environment)) { hint("conn-error", "The environment key uses letters, digits, dash and underscore only.", true); $("f-env").focus(); return; }
  S.secrets.token = $("f-token").value;
  const p = profiles.save({ id: S.profileId || undefined, name: c.name, base: c.base, environment: c.environment, eventsUrl: c.eventsUrl });
  S.profileId = p.id;
  if ($("v-remember").checked) {
    const pass = $("v-pass").value;
    if (!S.secrets.token) { hint("conn-error", "Add the token first, then save it with a passphrase.", true); return; }
    try { await vault.save(p.id, S.secrets, pass); hint("v-state", "Token and signing key encrypted and saved on this device."); $("v-pass").value = ""; }
    catch (err) { hint("conn-error", err.message, true); return; }
  } else if (vault.has(p.id)) { vault.remove(p.id); hint("v-state", "Saved secrets removed."); }
  fillProfileSelect(); render(); setFlow("check", "Connection saved. Run the check when you are ready.");
  toast("Connection saved on this device.");
}
async function unlock() {
  const id = S.profileId;
  if (!id || !vault.has(id)) { hint("v-state", "No encrypted secrets are saved for this connection.", true); return; }
  try {
    const s = await vault.open(id, $("v-pass").value);
    S.secrets = { token: s.token || "", signingKey: s.signingKey || "" };
    $("f-token").value = S.secrets.token; $("v-pass").value = "";
    hint("v-state", "Unlocked. Token and signing key are in memory for this tab.");
    render();
  } catch (err) { hint("v-state", err.message, true); }
}
function forget() {
  if (!S.profileId) return;
  profiles.remove(S.profileId);
  S.profileId = ""; applyProfile(null); render();
  toast("Connection and its saved secrets removed from this device.");
}

/* ---------- running a check ---------- */
function openPreflight() {
  const problems = connProblems();
  if (problems.length) {
    $("conn-panel").open = true; $("file-panel").open = true;
    const [id, msg] = problems[0];
    hint("conn-error", msg, true); $(id).focus();
    setFlow("connect", "Complete the connection first.");
    return;
  }
  const c = conn();
  $("pre-target").textContent = c.base; $("pre-env").textContent = c.environment; $("pre-cases").textContent = String(caseCount(c.config));
  hint("pre-error", ""); $("preflight").hidden = false; $("pre-run").focus();
  setFlow("check", "Read-only preflight. Nothing has been sent yet.");
}
async function liveCheck() {
  if (S.busy) return;
  const c = conn();
  S.busy = true; hint("pre-error", ""); $("pre-run").disabled = true; render();
  setFlow("check", "Checking your Flagsmith. This can take up to a minute.");
  try {
    const res = await api("/api/v1/release/check", { base: c.base, environment: c.environment, token: c.token, config: c.config, events_url: c.eventsUrl || null });
    S.docket = res.data; S.mode = "live"; S.checkedFp = fingerprint();
    const cleared = res.data.cases.filter((x) => x.state === "winner").length;
    await runs.add({ mode: "live", host: hostOf(c.base), environment: c.environment, release: res.data.release, state: res.data.state, cleared, total: res.data.cases.length, docket: res.data });
    $("preflight").hidden = true;
    setFlow("decide", `${res.data.state.toUpperCase()}: ${cleared} of ${res.data.cases.length} cases cleared.`);
    renderHistory();
  } catch (err) {
    hint("pre-error", errorText(err), true); toast(errorText(err), true);
    setFlow("check", "The check did not complete.");
  } finally { S.busy = false; $("pre-run").disabled = false; render(); }
}
function onRun() {
  if (S.busy) return;
  if (connProblems().length === 0) { openPreflight(); return; }
  if (S.demo) { S.docket = S.demo.release; S.mode = "demo"; S.checkedFp = null; render(); setFlow("connect", "Replayed the recorded docket."); toast("Replayed the recorded docket."); return; }
  openPreflight();
}

/* ---------- shipping ---------- */
function shipOpen() {
  if (!canShip()) return;
  const c = conn(), winners = S.docket.cases.filter((x) => x.verdict.winner);
  $("ship-summary").textContent = `${winners.length} experiment${winners.length === 1 ? "" : "s"} will be completed: ` + winners.map((w) => `${w.label} (${w.verdict.winner} to 100%)`).join(", ") + ".";
  $("s-check-text").textContent = `I understand this writes the winning variations to 100% on ${hostOf(c.base)} (${c.environment}). Docket does not undo it.`;
  $("s-key").value = S.secrets.signingKey || ""; $("s-check").checked = false; $("s-type").value = ""; hint("s-error", ""); hint("s-gen-note", "");
  shipGate(); $("ship-dialog").showModal(); setFlow("ship", "Confirm the release.");
}
function shipGate() { $("s-submit").disabled = !($("s-check").checked && $("s-type").value.trim() === "SHIP" && $("s-key").value.length >= 8); }
function genKey() {
  const bytes = crypto.getRandomValues(new Uint8Array(32));
  $("s-key").value = [...bytes].map((b) => b.toString(16).padStart(2, "0")).join("");
  hint("s-gen-note", "Copy this key now. Docket does not keep it, and you need it to verify the record later."); shipGate();
}
async function shipSubmit(e) {
  e.preventDefault();
  if ($("s-submit").disabled || !canShip()) return;
  const c = conn(), key = $("s-key").value;
  S.busy = true; $("s-submit").disabled = true; hint("s-error", ""); render();
  try {
    const res = await api("/api/v1/release/ship", { base: c.base, environment: c.environment, token: c.token, config: c.config, events_url: c.eventsUrl || null, confirm: true, signing_key: key, actor: "console" });
    S.secrets.signingKey = key; S.busy = false;
    await records.add(res.data, { release: res.data.release, host: hostOf(c.base) });
    $("ship-dialog").close();
    showRecord(res.data, (res.meta && res.meta.markdown) || "", "Written by this ship.");
    $("rec-key").value = key; $("verify-form").requestSubmit();
    setFlow("ship", "Released and signed."); toast("Released and signed."); renderHistory();
  } catch (err) {
    S.busy = false;
    if (err.status === 409 && err.detail && err.detail.docket) {
      S.docket = err.detail.docket; S.checkedFp = null; $("ship-dialog").close(); setFlow("decide", "Ship refused: the docket is not cleared."); toast("Ship refused. The docket is not cleared.", true);
    } else { hint("s-error", errorText(err), true); $("s-submit").disabled = false; }
  } finally { render(); }
}

/* ---------- workspace menu ---------- */
function menu(open) { $("ws-menu").hidden = !open; $("ws-button").setAttribute("aria-expanded", String(open)); }
async function workspace(action) {
  menu(false);
  try {
    if (action === "share") {
      const c = conn();
      if (!c.base && !c.config) { toast("Nothing to share yet. Fill in the connection and release file.", true); return; }
      const link = `${location.origin}${location.pathname}#s=${await packShare(c)}`;
      try { await navigator.clipboard.writeText(link); toast("Share link copied. It carries no token and no signing key."); }
      catch { $("f-config").focus(); toast("Could not copy automatically. The link is in the address bar.", true); history.replaceState(null, "", link); }
    } else if (action === "export") {
      download(`docket-workspace-${new Date().toISOString().slice(0, 10)}.json`, JSON.stringify(await exportWorkspace(), null, 2));
      toast("Workspace exported. It contains no secrets.");
    } else if (action === "import") { $("ws-file").click(); }
    else if (action === "ledger") { download("docket-ledger.jsonl", await ledgerJsonl(), "application/x-ndjson"); toast("Ledger downloaded. `docket ledger verify` reads it."); }
    else if (action === "wipe") {
      if (!S.wipeArmed) { S.wipeArmed = true; toast("Choose Erase again within 5 seconds to confirm.", true); setTimeout(() => { S.wipeArmed = false; }, 5000); menu(true); return; }
      S.wipeArmed = false;
      profiles.list().forEach((p) => profiles.remove(p.id)); draft.clear(); await runs.clear(); await records.clear();
      S.secrets = { token: "", signingKey: "" }; applyProfile(null); $("f-config").value = S.sampleToml; S.record = null;
      $("record-body").hidden = true; $("record-empty").hidden = false; renderHistory(); render(); toast("Everything Docket stored on this device is erased.");
    }
  } catch (err) { toast(err.message || "That did not work.", true); }
}

/* ---------- boot ---------- */
async function loadDemo() {
  try {
    const [demo, toml] = await Promise.all([fetch("demo.json").then((r) => r.json()), fetch("demo.toml").then((r) => r.text())]);
    S.demo = demo; S.sampleToml = toml;
    if (!S.docket) { S.docket = demo.release; S.mode = "demo"; }
    if (!$("f-config").value.trim() && !draft.get()) $("f-config").value = toml; // never over a typed or saved file
    updateFileNote();
  } catch { hint("action-help", "The recorded docket could not be loaded.", true); }
}
function updateFileNote() { const n = caseCount($("f-config").value); $("file-note").textContent = `${n} case${n === 1 ? "" : "s"}`; }
let draftTimer = 0;

async function boot() {
  // tabs
  const tabs = ["decision", "record", "history"];
  tabs.forEach((t, i) => {
    $("tab-" + t).addEventListener("click", () => showTab(t));
    $("tab-" + t).addEventListener("keydown", (e) => {
      const to = e.key === "ArrowRight" ? (i + 1) % 3 : e.key === "ArrowLeft" ? (i + 2) % 3 : -1;
      if (to >= 0) { e.preventDefault(); showTab(tabs[to]); $("tab-" + tabs[to]).focus(); }
    });
  });
  $("run-btn").addEventListener("click", onRun);
  $("pre-run").addEventListener("click", liveCheck);
  $("pre-cancel").addEventListener("click", () => { $("preflight").hidden = true; setFlow("connect", "Cancelled. Nothing was sent."); });
  $("ship-btn").addEventListener("click", shipOpen);
  $("ship-form").addEventListener("submit", shipSubmit);
  ["s-check", "s-type", "s-key"].forEach((id) => $(id).addEventListener("input", shipGate));
  $("s-gen").addEventListener("click", genKey);
  $("s-cancel").addEventListener("click", () => { $("ship-dialog").close(); setFlow("decide"); });
  $("conn-form").addEventListener("submit", saveConnection);
  $("f-token").addEventListener("input", () => { S.secrets.token = $("f-token").value; render(); });
  ["f-base", "f-env", "f-events"].forEach((id) => $(id).addEventListener("input", render));
  $("f-profile").addEventListener("change", () => { applyProfile(profiles.list().find((p) => p.id === $("f-profile").value) || null); S.checkedFp = null; render(); });
  $("forget-conn").addEventListener("click", forget);
  $("v-unlock").addEventListener("click", unlock);
  $("f-config").addEventListener("input", () => { updateFileNote(); render(); clearTimeout(draftTimer); draftTimer = setTimeout(() => draft.set($("f-config").value), 400); });
  $("file-sample").addEventListener("click", () => { $("f-config").value = S.sampleToml; draft.set(S.sampleToml); updateFileNote(); render(); toast("Sample release file loaded."); });
  $("file-upload").addEventListener("click", () => $("file-input").click());
  $("file-input").addEventListener("change", async () => { const f = $("file-input").files[0]; if (!f) return; if (f.size > 120000) { toast("That file is larger than 120 KB.", true); return; } $("f-config").value = await f.text(); draft.set($("f-config").value); updateFileNote(); render(); $("file-input").value = ""; });
  $("verify-form").addEventListener("submit", doVerify);
  $("rec-json").addEventListener("click", () => S.record && download(`${S.record.release || "docket"}-record.json`, JSON.stringify(S.record, null, 2)));
  $("rec-md").addEventListener("click", () => S.recordMd && download(`${(S.record && S.record.release) || "docket"}-record.md`, S.recordMd, "text/markdown"));
  $("rec-sample").addEventListener("click", async () => {
    const rec = await fetch("sample-record.json").then((r) => r.json());
    showRecord(rec, "", "Signed with the published sample key: docket-sample-key.");
    $("rec-key").value = "docket-sample-key";
  });
  $("ws-button").addEventListener("click", (e) => { e.stopPropagation(); menu($("ws-menu").hidden); });
  document.addEventListener("click", (e) => { if (!$("ws-menu").contains(e.target)) menu(false); });
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") menu(false); });
  $("ws-menu").addEventListener("click", (e) => { const b = e.target.closest("[data-ws]"); if (b) workspace(b.dataset.ws); });
  $("ws-file").addEventListener("change", async () => {
    const f = $("ws-file").files[0]; if (!f) return;
    try { const r = await importWorkspace(JSON.parse(await f.text())); applyProfile(profiles.active()); renderHistory(); toast(`Imported ${r.profiles} connection${r.profiles === 1 ? "" : "s"} and ${r.rows} history row${r.rows === 1 ? "" : "s"}.`); }
    catch (err) { toast(err.message || "That file could not be imported.", true); }
    $("ws-file").value = "";
  });
  $("runs-list").addEventListener("click", async (e) => {
    const b = e.target.closest("[data-run]"); if (!b) return;
    const r = (await runs.list()).find((x) => x.id === b.dataset.run); if (!r) return;
    S.docket = r.docket; S.mode = "saved"; S.checkedFp = null; showTab("decision"); setFlow("decide", `Saved check from ${when(r.at)}.`);
  });
  $("recs-list").addEventListener("click", async (e) => {
    const b = e.target.closest("[data-rec]"); if (!b) return;
    const r = (await records.list()).find((x) => x.id === b.dataset.rec); if (r) showRecord(r.record, "", `Saved ${when(r.at)}.`);
  });
  let rz = 0; window.addEventListener("resize", () => { clearTimeout(rz); rz = setTimeout(render, 150); });

  // restore: a share link wins, then the active profile, then the saved draft
  let shared = null;
  if (location.hash.startsWith("#s=")) {
    try { shared = await unpackShare(location.hash.slice(3)); } catch (err) { toast(err.message, true); }
    history.replaceState(null, "", location.pathname + location.search);
  }
  const active = profiles.active();
  if (shared) {
    applyProfile(null);
    $("f-name").value = shared.name; $("f-base").value = shared.base; $("f-env").value = shared.environment; $("f-events").value = shared.eventsUrl; $("f-config").value = shared.config;
    toast("Loaded a shared release file. Add your own token to run it.");
  } else {
    applyProfile(active);
    const d = draft.get(); if (d) $("f-config").value = d;
  }
  fillProfileSelect(); updateFileNote();
  if (matchMedia("(max-width: 960px)").matches && connProblems().length === 0) { $("conn-panel").open = false; $("file-panel").open = false; }
  await loadDemo();
  setFlow("connect", S.mode === "demo" ? "Reading the recorded docket. Connect your Flagsmith to run your own." : "");
  render(); renderHistory();
}

boot();
