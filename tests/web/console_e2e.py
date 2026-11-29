#!/usr/bin/env python3
"""End-to-end test of the Docket console in a real browser.

Needs: playwright (python), the static site served, the Docket API running,
and a reachable Flagsmith. Configure with environment variables:

  DOCKET_E2E_SITE      site root, default http://127.0.0.1:8094
  DOCKET_E2E_BASE      Flagsmith base URL as the API sees it, default http://localhost:8000
  DOCKET_E2E_ENV       Flagsmith environment key
  DOCKET_E2E_TOKEN     admin API token
  DOCKET_E2E_TOML      path to a release file for that environment
  DOCKET_E2E_API       optional: a Docket API on another port, for when :8765 is taken. The console's
                       calls to http://127.0.0.1:8765 are proxied to it by the test harness, so the
                       page keeps its real CSP and still believes it is talking to :8765.

The live check is read-only. The ship path is exercised with a mocked API
response so the test never mutates a Flagsmith instance.
"""
import glob, json, os, sys
from pathlib import Path
from playwright.sync_api import sync_playwright, expect

SITE = os.environ.get("DOCKET_E2E_SITE", "http://127.0.0.1:8094").rstrip("/")
BASE = os.environ.get("DOCKET_E2E_BASE", "http://localhost:8000")
ENV = os.environ["DOCKET_E2E_ENV"]
TOKEN = os.environ["DOCKET_E2E_TOKEN"]
TOML = Path(os.environ["DOCKET_E2E_TOML"]).read_text()
API = os.environ.get("DOCKET_E2E_API", "").rstrip("/")
SAMPLE_RECORD = json.loads((Path(__file__).resolve().parents[2] / "docs/app/sample-record.json").read_text())
results = []


def check(name, ok, detail=""):
    results.append((name, bool(ok), detail))
    print(("PASS " if ok else "FAIL ") + name + (f"  [{detail}]" if detail and not ok else ""))


def browser_path():
    for rev in ("1255", "1248", "1243", "1234"):
        hits = glob.glob(os.path.expanduser(f"~/.cache/ms-playwright/chromium_headless_shell-{rev}/*/chrome-headless-shell"))
        if hits:
            return hits[0]


def launch(p):
    args = ["--use-angle=swiftshader", "--enable-unsafe-swiftshader"]
    try:
        return p.chromium.launch(args=args)
    except Exception:
        return p.chromium.launch(executable_path=browser_path(), args=args)


def fill_connection(page, token=True):
    page.fill("#f-name", "e2e")
    page.fill("#f-base", BASE)
    page.fill("#f-env", ENV)
    if token:
        page.fill("#f-token", TOKEN)
    page.fill("#f-config", TOML)


with sync_playwright() as p:
    b = launch(p)
    ctx = b.new_context(viewport={"width": 1440, "height": 900}, permissions=["clipboard-read", "clipboard-write"])
    if API:
        origin = SITE.split("/", 3)[0] + "//" + SITE.split("/", 3)[2]

        def proxy(route):
            req = route.request
            cors = {"access-control-allow-origin": origin, "access-control-allow-methods": "GET, POST, OPTIONS", "access-control-allow-headers": "content-type"}
            if req.method == "OPTIONS":
                return route.fulfill(status=204, headers=cors)
            resp = route.fetch(url=API + req.url.split("127.0.0.1:8765", 1)[1])
            route.fulfill(response=resp, headers={**resp.headers, **cors})

        ctx.route("http://127.0.0.1:8765/**", proxy)
    page = ctx.new_page()
    errors, posts = [], []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
    page.on("request", lambda r: posts.append(r.url) if r.method == "POST" and "/api/v1/" in r.url else None)

    # 1. first load: recorded docket, nothing live, ship locked
    page.goto(f"{SITE}/app/")
    expect(page.locator("#verdict-title")).to_have_text("checkout-nov-2026")
    check("first load shows the recorded docket", page.locator("#mode-text").text_content() == "Recorded")
    check("ship is locked on a recorded docket", page.locator("#ship-btn").is_disabled())
    check("recorded docket draws one card per case", page.locator(".case").count() == 2)
    check("the pixel strip is a labelled image", "BLOCKED" in (page.locator("#line").get_attribute("aria-label") or "").upper() or "blocked" in (page.locator("#line").get_attribute("aria-label") or ""))

    # 2. preflight: filling the form sends nothing; the check needs an explicit second click
    fill_connection(page)
    before = len(posts)
    page.click("#run-btn")
    expect(page.locator("#preflight")).to_be_visible()
    check("run opens a read-only preflight and sends nothing", len(posts) == before)
    check("preflight names the target", BASE in page.locator("#pre-target").inner_text())

    # 3. live check against real Flagsmith
    page.click("#pre-run")
    expect(page.locator("#mode-text")).to_have_text("Live", timeout=90000)
    check("live check ran against Flagsmith", any(u.endswith("/api/v1/release/check") for u in posts))
    check("live docket has cases", page.locator(".case").count() >= 1)
    state = page.locator("#verdict-line").inner_text()
    check("verdict line states the result", state.split(":")[0] in ("BLOCKED", "CLEARED"), state)
    check("evidence block carries interval brackets", "[" in page.locator("pre.ascii").first.inner_text() and "◆" in page.locator("pre.ascii").first.inner_text())
    check("ship stays locked when the docket is blocked", page.locator("#ship-btn").is_disabled() or state.startswith("CLEARED"))

    # 4. editing the file after a check invalidates it
    if state.startswith("CLEARED"):
        page.fill("#f-config", TOML + "\n")
        check("editing the file locks ship until the next check", page.locator("#ship-btn").is_disabled())

    # 5. history persisted
    page.click("#tab-history")
    check("the check is in history", page.locator("#runs-list li").count() == 1)
    page.click("#runs-list button")
    expect(page.locator("#mode-text")).to_have_text("Saved")  # the run is read from IndexedDB
    check("a saved check reopens as Saved and cannot ship", page.locator("#ship-btn").is_disabled())

    # 6. vault: token encrypted at rest, restored only with the passphrase
    fill_connection(page)
    page.check("#v-remember")
    page.fill("#v-pass", "correct horse battery")
    page.click("#save-conn")
    expect(page.locator("#toast")).to_contain_text("Connection saved")
    stored = page.evaluate("JSON.stringify(Object.fromEntries(Object.entries(localStorage)))")
    check("the token is not in storage in the clear", TOKEN not in stored)
    check("an encrypted vault is stored", "docket.vault.v1." in stored and "pbkdf2-sha256" in stored)
    page.reload()
    expect(page.locator("#f-base")).to_have_value(BASE)
    check("reload restores the connection but not the token", page.locator("#f-token").input_value() == "")
    page.fill("#v-pass", "wrong passphrase!!")
    page.click("#v-unlock")
    expect(page.locator("#v-state")).to_contain_text("wrong passphrase")  # PBKDF2 takes a moment
    check("a wrong passphrase is refused", True)
    page.fill("#v-pass", "correct horse battery")
    page.click("#v-unlock")
    expect(page.locator("#v-state")).to_contain_text("Unlocked")
    check("the right passphrase restores the token into memory", page.locator("#f-token").input_value() == TOKEN)

    # 7. share link carries no secret and restores the file in a fresh context
    page.click("#ws-button")
    page.click("[data-ws=share]")
    expect(page.locator("#toast")).to_contain_text("Share link copied")
    link = page.evaluate("navigator.clipboard.readText()")
    check("share link is produced", "#s=" in link)
    check("share link has no token", TOKEN not in link and "docket.vault" not in link)
    ctx2 = b.new_context(viewport={"width": 1440, "height": 900})
    page2 = ctx2.new_page()
    page2.goto(link)
    expect(page2.locator("#f-env")).to_have_value(ENV)
    check("the link restores base, environment and file", page2.locator("#f-base").input_value() == BASE and "[[experiment]]" in page2.locator("#f-config").input_value())
    check("the link restores no token", page2.locator("#f-token").input_value() == "")
    check("the hash is cleared after loading", "#s=" not in page2.url)
    ctx2.close()

    # 8. XSS: hostile labels and reasons from a remote must render as text
    payload = '<img src=x onerror="window.__xss=1"><script>window.__xss=2</script>'
    hostile = {"data": {"release": payload, "state": "cleared", "exit_code": 0, "reasons": [payload], "cases": [{
        "id": '1"><i onfocus=window.__xss=3 autofocus>', "label": payload, "state": "winner", "blocked": False,
        "verdict": {"state": "winner", "exit_code": 0, "reasons": [payload], "arms": {"control": {"n": 100, "total": 10.0, "mean": 0.1}, "red": {"n": 100, "total": 20.0, "mean": 0.2}},
                    "inference": {"red": {"lift": 1.0, "ci_low": 0.2, "ci_high": 1.8, "chance_to_win": 0.99}}, "srm_p": 0.5, "as_of": payload, "winner": "red", "more_traffic_needed": None},
        "checks": [{"name": payload, "status": 'pass" onmouseover="window.__xss=4', "detail": payload, "fix": payload}]}]}, "meta": {}}
    page.route("**/api/v1/release/check", lambda route: route.fulfill(status=200, content_type="application/json", body=json.dumps(hostile)))
    page.click("#tab-decision")
    fill_connection(page)
    page.click("#run-btn")
    page.click("#pre-run")
    expect(page.locator("#mode-text")).to_have_text("Live", timeout=20000)
    page.mouse.move(300, 500)
    page.wait_for_timeout(400)
    check("hostile payload executes nothing", page.evaluate("window.__xss === undefined"))
    check("hostile payload is shown as literal text", "<img src=x" in page.locator(".case").inner_text())
    check("no injected elements exist", page.locator(".case img, .case script, .case i[onfocus]").count() == 0)
    page.unroute("**/api/v1/release/check")

    # 9. ship flow with a mocked cleared docket and a mocked signed response (no real mutation)
    cleared = json.loads(json.dumps(hostile))
    cleared["data"]["release"] = "mock-release"
    cleared["data"]["cases"][0].update({"id": 7, "label": "mock case", "checks": []})
    cleared["data"]["cases"][0]["verdict"].update({"reasons": ["red: lift +100.0%"], "as_of": "2026-11-29T00:00:00Z"})
    shipped = {"data": SAMPLE_RECORD, "meta": {"markdown": "# mock\n"}}
    ship_calls = []
    page.route("**/api/v1/release/check", lambda route: route.fulfill(status=200, content_type="application/json", body=json.dumps(cleared)))
    page.route("**/api/v1/release/ship", lambda route: (ship_calls.append(route.request.post_data), route.fulfill(status=200, content_type="application/json", body=json.dumps(shipped))))
    page.click("#run-btn")
    page.click("#pre-run")
    expect(page.locator("#verdict-title")).to_have_text("mock-release", timeout=20000)
    expect(page.locator("#ship-btn")).to_be_enabled()
    check("a cleared live docket enables ship", True)
    page.click("#ship-btn")
    expect(page.locator("#ship-dialog")).to_be_visible()
    check("ship needs checkbox, typed word and a key", page.locator("#s-submit").is_disabled())
    page.fill("#s-key", "docket-sample-key")
    page.check("#s-check")
    page.fill("#s-type", "ship")
    check("lowercase 'ship' does not unlock it", page.locator("#s-submit").is_disabled())
    page.fill("#s-type", "SHIP")
    check("all three unlock it", page.locator("#s-submit").is_enabled())
    page.click("#s-submit")
    expect(page.locator("#verify-out")).to_contain_text("VALID", timeout=20000)
    body = json.loads(ship_calls[0])
    check("ship request carries confirm=true and the key", body.get("confirm") is True and body.get("signing_key") == "docket-sample-key")
    check("the signed record is verified in the browser automatically", "VALID" in page.locator("#verify-out").inner_text())
    text = page.locator("#rec-text").input_value()
    page.fill("#rec-text", text.replace('"lift": ', '"lift": 9', 1))
    page.click("#verify-form button[type=submit]")
    expect(page.locator("#verify-out")).to_contain_text("REFUSED")
    check("an edited record is refused", True)
    page.click("#tab-history")
    check("the signed record is kept in history", page.locator("#recs-list li").count() >= 1)

    # 10. workspace export has no secrets
    page.click("#ws-button")
    with page.expect_download() as dl:
        page.click("[data-ws=export]")
    exported = Path(dl.value.path()).read_text()
    check("workspace export contains no token or signing key", TOKEN not in exported and "docket-sample-key" not in exported and "pbkdf2" not in exported)
    check("workspace export contains the history", '"runs"' in exported and '"records"' in exported)

    check("no console or page errors during the run", not errors, "; ".join(errors[:3]))
    b.close()

failed = [r for r in results if not r[1]]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
sys.exit(1 if failed else 0)
