#!/usr/bin/env python3
"""Ground truth for Docket: plant a known effect, drive real SDK traffic, check the verdict.

For every scenario this creates a fresh multivariate feature and a real experiment on a
self-hosted Flagsmith (default http://localhost:8100, the stack from deploy/flagsmith),
sends traffic through the REAL Flagsmith Python SDK (one unique identity per synthetic
user: bucketing by `get_identity_flags`, then a `$flag_exposure` with the variant key,
then conversion events, then `flush_events`), asks Flagsmith for results, and runs the
real Docket CLI on them. The truth is known because this script chose it:

    aa         both arms convert at 10%                    -> never `winner`
    lift       10% -> 15% (+50%), refunds unchanged        -> `winner`; the only thing shipped
    guardrail  10% -> 18%, but refunds 2% -> 10%           -> `guardrail`
    keyless    treatment variation has no key              -> audit BLOCK with the fix
    typo       metric event is `purchase_complete`         -> audit BLOCK with the fix
    losing     10% -> 6%                                   -> `losing`           (extended)
    srm        30% of treatment exposures are dropped      -> `broken` (SRM)     (extended)
    tiny       70 users                                    -> `collecting`       (extended)

Every command's real output is captured into demo/groundtruth-runs/<run-id>/REPORT.md.
Tokens, passwords and the signing key are masked in everything that is written or printed.

Needs the SDK, which Docket itself does not: use a venv outside the repo.

    uv venv ~/gt-venv && uv pip install --python ~/gt-venv/bin/python flagsmith==6.7.0
    python3 deploy/flagsmith/setup.py
    ~/gt-venv/bin/python demo/groundtruth.py

Credentials: --email/--password, else $DOCKET_EMAIL/$DOCKET_PASSWORD, else the admin in
deploy/flagsmith/.env. Exit 0 when every expectation held, 1 when one did not, 2 when the
run itself could not complete.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import logging
import os
import platform
import random
import re
import secrets
import subprocess
import sys
import time
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
DEPLOY_ENV = ROOT / "deploy" / "flagsmith" / ".env"
RUNS = HERE / "groundtruth-runs"

PURCHASE = "purchase_completed"
REFUND = "refund_requested"
TYPO_PURCHASE = "purchase_complete"  # the planted misspelling
CHECKOUT = "checkout_completed"      # a second purchase-like metric, created after the refund metric
ERROR = "checkout_error"             # a lower-is-better metric (direction: down)
# Metrics are created in this order, so their ids are stable: the `order` and `hidden` scenarios
# depend on the refund and purchase metrics having LOWER ids than the checkout metric.
METRICS = [
    (PURCHASE, "up", "A user completed a purchase"),
    (REFUND, "down", "A user asked for a refund (guardrail)"),
    (TYPO_PURCHASE, "up", "Deliberately misspelled: the app sends purchase_completed"),
    (CHECKOUT, "up", "A user completed checkout"),
    (ERROR, "down", "A user hit a checkout error (lower is better)"),
]
CLOUD_EVENTS_URL = "https://events.api.flagsmith.com/api"


class HarnessError(RuntimeError):
    """The run itself failed (infrastructure, not a Docket verdict)."""


# ------------------------------------------------------------------------------ masking
class Masker:
    """Replaces every registered secret with `***` in anything that is written or printed."""

    def __init__(self) -> None:
        self._secrets: set[str] = set()

    def add(self, value: str | None) -> None:
        if value and len(value) >= 6:
            self._secrets.add(value)

    def __call__(self, text: str) -> str:
        for secret in sorted(self._secrets, key=len, reverse=True):
            text = text.replace(secret, "***")
        return text


# --------------------------------------------------------------------------------- rest
def fetch_version(base: str) -> dict[str, Any]:
    """GET <base>/version/ (the trailing slash matters: without it Flagsmith serves its UI)."""
    try:
        with urllib.request.urlopen(base.rstrip("/") + "/version/", timeout=15) as response:
            data = decode(response.read())
    except (urllib.error.URLError, OSError) as exc:
        raise HarnessError(f"{base} is not reachable: {exc}") from None
    if not isinstance(data, dict):
        raise HarnessError(f"{base} did not answer /version/ like Flagsmith")
    return data


def decode(raw: bytes | str) -> Any:
    text = raw.decode(errors="replace") if isinstance(raw, bytes) else raw
    if not text:
        return {}
    try:
        return json.loads(text)
    except ValueError:
        return text


class Rest:
    """Flagsmith admin REST, independent of docket.client so it can check Docket's work."""

    def __init__(self, base: str, token: str | None = None, timeout: int = 30) -> None:
        self.base, self.token, self.timeout = base.rstrip("/"), token, timeout

    def call(self, method: str, path: str, body: dict | None = None, retries: int = 2) -> tuple[int, Any]:
        url = self.base + "/api/v1" + path
        data = None if body is None else json.dumps(body).encode()
        for attempt in range(retries + 1):
            request = urllib.request.Request(url, data=data, method=method)
            request.add_header("Content-Type", "application/json")
            if self.token:
                request.add_header("Authorization", f"Token {self.token}")
            try:
                with urllib.request.urlopen(request, timeout=self.timeout) as response:
                    return response.status, decode(response.read())
            except urllib.error.HTTPError as exc:
                if method == "GET" and exc.code >= 500 and attempt < retries:
                    time.sleep(1 + attempt)
                    continue
                return exc.code, decode(exc.read())
            except (urllib.error.URLError, OSError) as exc:
                if method == "GET" and attempt < retries:
                    time.sleep(1 + attempt)
                    continue
                raise HarnessError(f"{method} {path}: {exc}") from None
        raise HarnessError(f"{method} {path}: gave up")

    def must(self, method: str, path: str, body: dict | None = None, what: str = "") -> Any:
        status, data = self.call(method, path, body)
        if status not in (200, 201, 202, 204):
            raise HarnessError(f"{what or method + ' ' + path}: HTTP {status} {str(data)[:300]}")
        return data

    def rows(self, path: str) -> list[dict]:
        data = self.must("GET", path + ("&" if "?" in path else "?") + "page_size=100")
        return list(data.get("results") or []) if isinstance(data, dict) else list(data or [])


# ----------------------------------------------------------------------------- scenarios
@dataclass
class Expect:
    """What a correct Docket must do. Written down before any traffic is sent."""

    gate: tuple[str, ...] = ()          # the gate state must be one of these
    gate_not: tuple[str, ...] = ()      # ... and must never be one of these
    audit_clean: bool = False           # the audit must exit 0
    audit_block: str = ""               # the audit must exit 2 with a BLOCK on a check containing this
    fix_text: str = ""                  # ... whose output carries this fix text


@dataclass
class Scenario:
    key: str
    title: str
    truth: str
    users: int
    conv: dict[str, float]              # served arm -> P(primary event); arms: control, treat
    second: dict[str, float]            # served arm -> P(second event)
    expect: Expect
    treat_key: str | None = "treatment"  # None: the variation is created without a key
    treat_value: str = "treatment"
    metric_event: str = PURCHASE        # event named in the primary metric's definition
    send_event: str = PURCHASE          # event the app actually sends (differs only in the typo scenario)
    metric_direction: str = "up"        # Flagsmith's direction of the primary metric
    expected_direction: str = "increase"  # of the primary: in the experiment and in docket.toml
    second_event: str = REFUND          # the experiment's second metric (normally the refund guardrail)
    second_expected: str = "not_increase"
    guardrail: bool = True              # the second metric is part of the experiment
    declare_guardrail: bool = True      # ... and declared as a guardrail in docket.toml
    second_lower_id: bool = False       # needs the second metric to have a LOWER id than the primary
    drop_treat_exposure: float = 0.0    # fraction of treatment exposures the "app" loses
    core: bool = True
    reserved: bool = False              # audited and gated, but never shipped or refusal-tested
    # filled in during the run
    rt: dict[str, Any] = field(default_factory=dict)

    @property
    def weight_key(self) -> str:
        return self.treat_key or "treatment"

    @property
    def feature(self) -> str:
        return str(self.rt["feature_name"])

    @property
    def xid(self) -> int:
        return int(self.rt["experiment_id"])


def default_scenarios(args: argparse.Namespace) -> list[Scenario]:
    n = lambda users: max(int(users * args.scale), 40)  # noqa: E731 - tiny helper
    base, lift, big = args.base_rate, args.lift_rate, args.big_rate
    ok_refund, bad_refund = args.refund_rate, args.bad_refund_rate
    same = {"control": ok_refund, "treat": ok_refund}
    flat = {"control": base, "treat": base}
    never_winner = Expect(gate_not=("winner",), audit_clean=True)
    scenarios = [
        Scenario("aa", "A/A", f"no effect: both arms convert at {base:.1%}, refunds {ok_refund:.1%}",
                 n(args.users), flat, same, never_winner),
        Scenario("lift", "A/B real lift", f"{base:.0%} -> {lift:.0%} (+{(lift - base) / base:.0%} relative), "
                 f"refunds unchanged at {ok_refund:.1%}",
                 n(args.users), {"control": base, "treat": lift}, same,
                 Expect(gate=("winner",), audit_clean=True),
                 treat_key="bold_cta", treat_value="bold-cta-v2"),
        Scenario("winner2", "Second real lift (reserved, never shipped)",
                 f"same recipe as `lift`: {base:.0%} -> {lift:.0%}, refunds unchanged; left running for a human to ship",
                 n(args.users), {"control": base, "treat": lift}, same,
                 Expect(gate=("winner",), audit_clean=True),
                 treat_key="bold_cta", treat_value="bold-cta-v2", reserved=True),
        Scenario("guardrail", "Lift with refund regression",
                 f"{base:.0%} -> {big:.0%} purchases, but refunds {ok_refund:.1%} -> {bad_refund:.1%}",
                 n(args.users), {"control": base, "treat": big}, {"control": ok_refund, "treat": bad_refund},
                 Expect(gate=("guardrail",), audit_clean=True)),
        Scenario("keyless", "Mis-wired: keyless variation",
                 "treatment variation has no key (real lift is planted underneath it)",
                 n(args.users // 5), {"control": base, "treat": lift}, same,
                 Expect(gate_not=("winner",), audit_block="variant keys", fix_text="set a key on every variation"),
                 treat_key=None),
        Scenario("typo", "Mis-wired: misspelled metric event",
                 f"metric listens for `{TYPO_PURCHASE}`, app sends `{PURCHASE}` (real lift underneath); "
                 "the misspelled metric is the experiment's only metric",
                 n(args.users // 5), {"control": base, "treat": lift}, same,
                 Expect(gate_not=("winner",), audit_block="metric events", fix_text="fix the event name"),
                 metric_event=TYPO_PURCHASE, guardrail=False),
    ]
    scenarios += [
        Scenario("losing", "A/B real loss", f"{base:.0%} -> {args.loss_rate:.0%} (a real regression)",
                 n(args.users), {"control": base, "treat": args.loss_rate}, same,
                 Expect(gate=("losing",), audit_clean=True), core=False),
        Scenario("srm", "Lost exposures (SRM)",
                 f"true effect none, but {args.drop_rate:.0%} of treatment exposures never reach Flagsmith",
                 n(args.users), flat, same,
                 Expect(gate=("broken",), audit_block="sample ratio", fix_text="investigate the split"),
                 drop_treat_exposure=args.drop_rate, core=False),
        Scenario("order", "Primary metric has a higher id than the guardrail",
                 f"true lift {base:.0%} -> {lift:.0%}, refunds unchanged; the primary `{CHECKOUT}` was created "
                 "AFTER the refund guardrail, so Flagsmith lists results for the guardrail first",
                 n(args.users // 2), {"control": base, "treat": lift}, same,
                 Expect(gate=("winner",), audit_clean=True),
                 metric_event=CHECKOUT, send_event=CHECKOUT, second_lower_id=True, core=False),
        Scenario("hidden", "Secondary metric moves, declared primary does not",
                 f"primary `{CHECKOUT}` flat at {base:.0%}; secondary `{PURCHASE}` (lower metric id, not declared "
                 f"as a guardrail) {base:.0%} -> {big:.0%}",
                 n(args.users // 2), flat, {"control": base, "treat": big},
                 never_winner, metric_event=CHECKOUT, send_event=CHECKOUT, second_event=PURCHASE,
                 second_expected="increase", declare_guardrail=False, second_lower_id=True, core=False),
        Scenario("down", "Lower-is-better primary, real improvement",
                 f"primary `{ERROR}` (direction: down) {base:.0%} -> {args.down_rate:.0%}: a real improvement",
                 n(args.users // 2), {"control": base, "treat": args.down_rate}, same,
                 Expect(gate=("winner",), audit_clean=True), metric_event=ERROR, send_event=ERROR,
                 metric_direction="down", expected_direction="decrease", guardrail=False, core=False),
        Scenario("tiny", "Too little traffic", "a real lift, but only a handful of users",
                 70, {"control": base, "treat": lift}, same, Expect(gate=("collecting",)), core=False),
    ]
    for i in range(args.aa_replicates):
        scenarios.append(Scenario(
            f"aa{i + 2}", f"A/A replicate {i + 2}", f"no effect: both arms convert at {base:.1%}",
            n(args.users // 2), flat, same, never_winner, core=False))
    return scenarios


# ---------------------------------------------------------------------------- run context
@dataclass
class Cmd:
    label: str
    shown: str
    exit: int
    secs: float
    stdout: str
    stderr: str


class Ctx:
    def __init__(self, args: argparse.Namespace) -> None:
        self.args = args
        self.base = args.base.rstrip("/")
        self.events_url = args.events_url or self.base + "/api/"
        self.run_id = datetime.now(timezone.utc).strftime("%Y%m%d-%H%M%S")
        self.run_dir = Path(args.out or RUNS / self.run_id)
        self.mask = Masker()
        self.rest = Rest(self.base)
        self.token = ""
        self.email = ""
        self.password = ""
        self.env_key = ""
        self.project_id = 0
        self.env_id = 0
        self.metric_ids: dict[str, int] = {}
        self.scenarios: list[Scenario] = []
        self.commands: list[Cmd] = []
        self.notes: list[str] = []
        self.facts: dict[str, Any] = {}
        self.signing_key = ""
        self.deploy_env_key = ""
        self.docket_cmd = [sys.executable, "-m", "docket.cli"]

    def log(self, message: str) -> None:
        print(f"[{datetime.now(timezone.utc).strftime('%H:%M:%S')}Z] {self.mask(message)}", flush=True)

    def path(self, *parts: str) -> Path:
        out = self.run_dir.joinpath(*parts)
        out.parent.mkdir(parents=True, exist_ok=True)
        return out

    def rel(self, path: Path | str) -> str:
        try:
            return str(Path(path).resolve().relative_to(ROOT))
        except ValueError:
            return str(path)

    def by_key(self, key: str) -> Scenario | None:
        return next((s for s in self.scenarios if s.key == key and "experiment_id" in s.rt), None)

    # -- running the real docket CLI ------------------------------------------------
    def docket(self, label: str, argv: list[str], config: Path | None = None, *, signing_key: str = "",
               use_token: bool = True, timeout: int = 240) -> Cmd:
        cmd = list(self.docket_cmd) + (["--config", str(config)] if config else []) + argv
        env = {k: v for k, v in os.environ.items() if not k.startswith("DOCKET_")}
        env["PYTHONPATH"] = str(ROOT) + (os.pathsep + env["PYTHONPATH"] if env.get("PYTHONPATH") else "")
        env["PYTHONIOENCODING"] = "utf-8"
        env["DOCKET_ACTOR"] = "groundtruth"
        if use_token:
            env["DOCKET_TOKEN"] = self.token
        else:
            env["DOCKET_EMAIL"], env["DOCKET_PASSWORD"] = self.email, self.password
        if signing_key:
            env["DOCKET_SIGNING_KEY"] = signing_key
        shown = "docket " + " ".join(
            (self.rel(a) if a.startswith("/") else a) for a in ([*(["--config", str(config)] if config else []), *argv]))
        started = time.monotonic()
        try:
            proc = subprocess.run(cmd, cwd=ROOT, env=env, capture_output=True, text=True, timeout=timeout)
            code, out, err = proc.returncode, proc.stdout, proc.stderr
        except subprocess.TimeoutExpired:
            code, out, err = 124, "", f"timed out after {timeout}s"
        record = Cmd(label, shown, code, time.monotonic() - started, self.mask(out), self.mask(err))
        self.commands.append(record)
        self.log(f"$ {shown}  -> exit {code}")
        return record


# --------------------------------------------------------------------- credentials, env
def read_dotenv(path: Path) -> dict[str, str]:
    values: dict[str, str] = {}
    if path.exists():
        for line in path.read_text().splitlines():
            line = line.strip()
            if line and not line.startswith("#") and "=" in line:
                key, _, value = line.partition("=")
                values[key.strip()] = value.strip()
    return values


def resolve_credentials(ctx: Ctx) -> None:
    deploy = read_dotenv(DEPLOY_ENV)
    ctx.email = ctx.args.email or os.environ.get("DOCKET_EMAIL") or deploy.get("FLAGSMITH_ADMIN_EMAIL", "")
    ctx.password = ctx.args.password or os.environ.get("DOCKET_PASSWORD") or deploy.get("FLAGSMITH_ADMIN_PASSWORD", "")
    if not (ctx.email and ctx.password):
        raise HarnessError("no credentials: pass --email/--password, set DOCKET_EMAIL/DOCKET_PASSWORD, "
                           "or run deploy/flagsmith/setup.py first")
    ctx.mask.add(ctx.password)
    status, data = ctx.rest.call("POST", "/auth/login/", {"email": ctx.email, "password": ctx.password})
    if status != 200 or not isinstance(data, dict) or not data.get("key"):
        raise HarnessError(f"cannot log in as {ctx.email} ({status}); not retrying: repeated bad logins lock "
                           "the account")
    ctx.token = data["key"]
    ctx.mask.add(ctx.token)
    ctx.rest.token = ctx.token
    ctx.deploy_env_key = deploy.get("FLAGSMITH_ENV_KEY", "")


def ensure_environment(ctx: Ctx) -> None:
    """Find the environment to run in: --env-key, else deploy/flagsmith's, else create one."""
    rest = ctx.rest
    key = ctx.args.env_key or ctx.deploy_env_key
    if not key:
        orgs = rest.rows("/organisations/")
        org = orgs[0] if orgs else rest.must("POST", "/organisations/", {"name": "Docket"}, "create organisation")
        projects = rest.rows(f"/projects/?organisation={org['id']}")
        project = projects[0] if projects else rest.must(
            "POST", "/projects/", {"name": "Docket", "organisation": org["id"]}, "create project")
        envs = rest.rows(f"/projects/{project['id']}/environments/")
        env = envs[0] if envs else rest.must(
            "POST", "/environments/", {"name": "Production", "project": project["id"]}, "create environment")
        key = env["api_key"]
    status, env = rest.call("GET", f"/environments/{key}/")
    if status != 200 or not isinstance(env, dict):
        raise HarnessError(f"environment key {key!r} not found on {ctx.base} (HTTP {status})")
    ctx.env_key, ctx.project_id, ctx.env_id = key, int(env["project"]), int(env["id"])
    conns = rest.rows(f"/environments/{key}/warehouse-connections/")
    if not conns:
        conns = [rest.must("POST", f"/environments/{key}/warehouse-connections/",
                           {"warehouse_type": "postgres", "config": {"source": "flagsmith_database"}},
                           "create warehouse connection")]
    if conns[0].get("status") != "connected":
        rest.call("POST", f"/environments/{key}/warehouse-connections/{conns[0]['id']}/test-warehouse-connection/")
        conns = rest.rows(f"/environments/{key}/warehouse-connections/")
    if conns[0].get("status") != "connected":
        raise HarnessError(f"warehouse connection is {conns[0].get('status')!r}, not connected")
    ctx.facts["warehouse"] = {k: conns[0].get(k) for k in ("id", "warehouse_type", "status", "config")}


def ensure_metric(ctx: Ctx, event: str, direction: str, description: str) -> int:
    for metric in ctx.rest.rows(f"/environments/{ctx.env_key}/experiment-metrics/"):
        if metric.get("name") == event:
            if (metric.get("definition") or {}).get("event") != event:
                raise HarnessError(f"metric {event!r} exists but listens for a different event")
            if metric.get("direction") != direction:
                raise HarnessError(f"metric {event!r} exists with direction {metric.get('direction')!r}, "
                                   f"this run needs {direction!r}")
            return int(metric["id"])
    created = ctx.rest.must(
        "POST", f"/environments/{ctx.env_key}/experiment-metrics/",
        {"name": event, "description": description, "aggregation": "occurrence", "direction": direction,
         "definition": {"version": 1, "event": event}}, f"create metric {event}")
    return int(created["id"])


def provision(ctx: Ctx, sc: Scenario) -> None:
    rest, pid, ek = ctx.rest, ctx.project_id, ctx.env_key
    name = f"gt_{ctx.run_id.replace('-', '_')}_{sc.key}"
    feature = rest.must("POST", f"/projects/{pid}/features/",
                        {"name": name, "type": "MULTIVARIATE", "initial_value": "control",
                         "default_enabled": True}, f"create feature {name}")
    option_body: dict[str, Any] = {"feature": feature["id"], "type": "unicode", "string_value": sc.treat_value,
                                   "default_percentage_allocation": 50}
    if sc.treat_key:
        option_body["key"] = sc.treat_key
    option = rest.must("POST", f"/projects/{pid}/features/{feature['id']}/mv-options/", option_body,
                       f"create variation on {name}")
    metrics = [{"metric": str(ctx.metric_ids[sc.metric_event]), "expected_direction": sc.expected_direction}]
    if sc.guardrail:
        metrics.append({"metric": str(ctx.metric_ids[sc.second_event]), "expected_direction": sc.second_expected})
    experiment = rest.must("POST", f"/environments/{ek}/experiments/", {
        "feature": feature["id"], "name": f"groundtruth {ctx.run_id} {sc.title}",
        "hypothesis": f"ground truth: {sc.truth}", "metrics": metrics,
        "experiment_rollout": {"enabled": True, "rollout_percentage": 100,
                               "feature_state_value": {"value": "control", "type": "string"},
                               "multivariate_feature_state_values": [
                                   {"multivariate_feature_option": option["id"], "percentage_allocation": 50}]}},
        f"create experiment for {name}")
    started = rest.must("POST", f"/environments/{ek}/experiments/{experiment['id']}/start/",
                        what=f"start experiment {experiment['id']}")
    sc.rt.update(feature_name=name, feature_id=feature["id"], option_id=option["id"],
                 experiment_id=experiment["id"], started_at=(started or {}).get("started_at"))
    ctx.log(f"provisioned {sc.key}: feature {name} (#{feature['id']}), experiment #{experiment['id']}")


# ------------------------------------------------------------------------------ traffic
class SdkWarnings(logging.Handler):
    """Counts what the SDK itself complains about (dropped or kept events, failed sends)."""

    def __init__(self) -> None:
        super().__init__(level=logging.WARNING)
        self.lines: list[str] = []

    def emit(self, record: logging.LogRecord) -> None:
        self.lines.append(f"{record.levelname} {record.name}: {record.getMessage()}"[:300])


def drive(ctx: Ctx, sc: Scenario) -> None:
    from flagsmith import Flagsmith
    from flagsmith.analytics import EventProcessorConfig

    warnings = SdkWarnings()
    sdk_logger = logging.getLogger("flagsmith")
    sdk_logger.addHandler(warnings)
    sdk = Flagsmith(
        environment_key=ctx.env_key, api_url=ctx.base + "/api/v1", enable_events=True,
        event_processor_config=EventProcessorConfig(
            events_api_url=ctx.events_url, max_buffer_items=2000, flush_interval_seconds=1.0))
    seed = ctx.args.seed
    tally = {"served": {}, "recorded": {}, "variant_mismatch": 0, "errors": 0, "dropped_exposures": 0,
             "observed": {}}

    def bump(bucket: str, arm: str, field_: str) -> None:
        tally[bucket].setdefault(arm, {"n": 0, "primary": 0, "second": 0})[field_] += 1

    def one(index: int) -> dict[str, Any] | None:
        identifier = f"gt-{ctx.run_id}-{sc.key}-{index:06d}"
        flag = None
        for attempt in range(3):
            try:
                flag = sdk.get_identity_flags(identifier=identifier).get_flag(sc.feature)
                break
            except Exception:  # noqa: BLE001 - count it, retry, then give up on this user
                time.sleep(0.4 * (attempt + 1))
        if flag is None:
            return None
        try:
            rng = random.Random(f"{seed}|{ctx.run_id}|{sc.key}|{index}")
            value = str(flag.value)
            served = "treat" if value == sc.treat_value else "control"
            variant = flag.variant or "control"  # demo/app.py: a keyless variation falls through to "control"
            out = {"served": served, "variant": variant, "observed": (flag.variant, value),
                   "mismatch": bool(sc.treat_key) and ((flag.variant == sc.treat_key) != (served == "treat")),
                   "exposed": True, "primary": False, "second": False}
            if served == "treat" and rng.random() < sc.drop_treat_exposure:
                out["exposed"] = False  # the app lost this exposure; conversions still go out below
            else:
                sdk.track_exposure_event(feature_name=sc.feature, identifier=identifier, value=variant)
            if rng.random() < sc.conv[served]:
                sdk.track_event(sc.send_event, identifier=identifier, value=1)
                out["primary"] = True
            if rng.random() < sc.second[served]:
                sdk.track_event(sc.second_event, identifier=identifier, value=1)
                out["second"] = True
            return out
        except Exception:  # noqa: BLE001
            return None

    started = time.monotonic()
    done = 0
    with ThreadPoolExecutor(max_workers=ctx.args.workers) as pool:
        for row in pool.map(one, range(sc.users)):
            done += 1
            if done % 1000 == 0:
                ctx.log(f"  {sc.key}: {done}/{sc.users} users, {done / (time.monotonic() - started):.0f}/s")
            if row is None:
                tally["errors"] += 1
                continue
            tally["variant_mismatch"] += int(row["mismatch"])
            key = f"{row['observed'][0]}|{row['observed'][1]}"
            tally["observed"][key] = tally["observed"].get(key, 0) + 1
            bump("served", row["served"], "n")
            for event in ("primary", "second"):
                if row[event]:
                    bump("served", row["served"], event)
            if row["exposed"]:
                bump("recorded", row["variant"], "n")
                for event in ("primary", "second"):
                    if row[event]:
                        bump("recorded", row["variant"], event)
            else:
                tally["dropped_exposures"] += 1
    traffic_s = time.monotonic() - started
    flush_started = time.monotonic()
    sdk.flush_events()
    flush_s = time.monotonic() - flush_started
    sdk.close()
    sdk_logger.removeHandler(warnings)
    tally.update(traffic_seconds=round(traffic_s, 1), flush_seconds=round(flush_s, 2),
                 sdk_warnings=len(warnings.lines), sdk_warning_sample=warnings.lines[:5])
    sc.rt["traffic"] = tally
    sc.rt["traffic_done_at"] = time.time()
    ctx.log(f"traffic {sc.key}: {sc.users} users in {traffic_s:.1f}s, flush {flush_s:.2f}s, "
            f"SDK warnings {len(warnings.lines)}, errors {tally['errors']}")


# ------------------------------------------------------------------------------- results
def results_path(ctx: Ctx, sc: Scenario) -> str:
    return f"/environments/{ctx.env_key}/experiments/{sc.xid}/results/"


def refresh_and_wait(ctx: Ctx, sc: Scenario) -> None:
    rest, path = ctx.rest, results_path(ctx, sc)
    _, before = rest.call("GET", path)
    old_as_of = ((before or {}).get("results") or {}).get("as_of") if isinstance(before, dict) else None
    started = time.monotonic()
    for _ in range(2):
        status, data = rest.call("POST", path + "refresh/")
        if status == 202:
            break
        if status == 429:
            match = re.search(r"available in (\d+) seconds", str(data))
            wait = min(int(match.group(1)) + 2 if match else 302, 330)
            ctx.log(f"refresh throttled for {sc.key}; waiting {wait}s (Flagsmith allows one per 5 minutes)")
            time.sleep(wait)
            started = time.monotonic()
            continue
        raise HarnessError(f"refresh {sc.key}: HTTP {status} {str(data)[:200]}")
    else:
        raise HarnessError(f"refresh {sc.key}: still throttled")
    while time.monotonic() - started < ctx.args.results_timeout:
        _, res = rest.call("GET", path)
        inner = (res or {}).get("results") or {} if isinstance(res, dict) else {}
        if inner.get("payload") and inner.get("as_of") != old_as_of:
            sc.rt.update(results_seconds=round(time.monotonic() - started, 2), as_of=inner["as_of"],
                         payload=inner["payload"], is_final=inner.get("is_final"))
            ctx.path("evidence", f"results-{sc.key}.json").write_text(json.dumps(res, indent=2))
            ctx.log(f"results for {sc.key} ready {sc.rt['results_seconds']}s after the refresh request")
            return
        time.sleep(0.5)
    raise HarnessError(f"no results for {sc.key} within {ctx.args.results_timeout}s of the refresh request")


def reconcile(ctx: Ctx, sc: Scenario) -> dict[str, Any]:
    """What the app sent (known by construction) against what Flagsmith recorded, per metric id."""
    payload, traffic = sc.rt["payload"], sc.rt["traffic"]
    by_id = {m.get("metric_id"): m for m in payload.get("metrics") or []}
    wanted = [("primary", ctx.metric_ids[sc.metric_event])]
    if sc.guardrail:
        wanted.append(("second", ctx.metric_ids[sc.second_event]))
    rows: list[dict[str, Any]] = []
    for label, metric_id in wanted:
        variants = (by_id.get(metric_id) or {}).get("variants") or {}
        for arm in sorted(set(variants) | set(traffic["recorded"])):
            sent = traffic["recorded"].get(arm, {"n": 0, "primary": 0, "second": 0})
            seen = variants.get(arm) or {"n": 0, "sum": 0}
            expect_sum = sent[label] if not (label == "primary" and sc.metric_event != sc.send_event) else 0
            rows.append({"metric": label, "metric_id": metric_id, "arm": arm, "sent_n": sent["n"],
                         "flagsmith_n": seen.get("n", 0), "sent_events": expect_sum,
                         "flagsmith_events": seen.get("sum", 0),
                         "match": sent["n"] == seen.get("n", 0) and expect_sum == seen.get("sum", 0)})
    return {"rows": rows, "all_match": bool(rows) and all(r["match"] for r in rows),
            "payload_metric_order": [m.get("metric_id") for m in payload.get("metrics") or []]}


# ------------------------------------------------------------------------------- configs
def write_toml(ctx: Ctx, sc: Scenario, path: Path | None = None) -> Path:
    lines = ["[flagsmith]", f'base = "{ctx.base}"', f'environment = "{ctx.env_key}"', "",
             "[experiment]", f"id = {sc.xid}", f'dashboard = "{ctx.base}"', f"project = {ctx.project_id}", "",
             "[rule]", "n_min = 50", "c_min = 5", "win_threshold = 0.95", f'expected_direction = "{sc.expected_direction}"',
             f"weights = {{ control = 50, {sc.weight_key} = 50 }}"]
    if sc.guardrail and sc.declare_guardrail:
        lines += ["guardrails = [", f'  {{ metric_id = {ctx.metric_ids[sc.second_event]}, name = "{sc.second_event}", '
                  f'expected_direction = "{sc.second_expected}", tolerance = 0.0 }},', "]"]
    path = path or ctx.path("configs", f"docket.{sc.key}.toml")
    path.write_text("\n".join(lines) + "\n")
    return path


def write_release_toml(ctx: Ctx, name: str, scenarios: list[Scenario], filename: str,
                       path: Path | None = None) -> Path:
    lines = ["[flagsmith]", f'base = "{ctx.base}"', f'environment = "{ctx.env_key}"', "",
             "[release]", f'name = "{name}"', "require_signature = false", ""]
    for sc in scenarios:
        lines += ["[[experiment]]", f"id = {sc.xid}", f'label = "{sc.title}"', "n_min = 50", "c_min = 5",
                  "win_threshold = 0.95", 'expected_direction = "increase"',
                  f"weights = {{ control = 50, {sc.weight_key} = 50 }}", "guardrails = [",
                  f'  {{ metric_id = {ctx.metric_ids[REFUND]}, name = "{REFUND}", '
                  'expected_direction = "not_increase", tolerance = 0.0 },', "]", ""]
    path = path or ctx.path("configs", filename)
    path.write_text("\n".join(lines))
    return path


# -------------------------------------------------------------------------------- judging
AUDIT_LINE = re.compile(r"^\[(PASS|WARN|BLOCK|MANUAL)\s*\] ([^:]+): (.*)$")


def parse_audit(text: str) -> list[dict[str, str]]:
    checks: list[dict[str, str]] = []
    for line in text.splitlines():
        match = AUDIT_LINE.match(line)
        if match:
            checks.append({"status": match.group(1).lower(), "name": match.group(2), "detail": match.group(3),
                           "fix": ""})
        elif line.strip().startswith("fix:") and checks:
            checks[-1]["fix"] = line.strip()[4:].strip()
    return checks


def judge(sc: Scenario) -> tuple[bool, list[str]]:
    expect, problems = sc.expect, []
    state = sc.rt.get("gate_state")
    checks = sc.rt.get("audit_checks", [])
    crashes = sc.rt.get("crashes") or []
    problems += [f"DOCKET CRASHED in `{c['command']}`: {c['exception']}" for c in crashes]
    blocks = [c for c in checks if c["status"] == "block"]
    audit_exit = sc.rt.get("audit_exit")
    mismatch = sc.rt.get("primary_mismatch")
    if mismatch:
        problems.append(
            f"Docket decided on the wrong metric: the declared primary is metric {mismatch['declared_primary_metric_id']} "
            f"(conversions {mismatch['flagsmith_row_sums']}) but Docket used a row with {mismatch['docket_arm_totals']}; "
            f"Flagsmith ordered results {mismatch['payload_order']} while the experiment declares "
            f"{mismatch['declared_order']}")
    if state is None:
        return False, problems + ["no gate verdict was produced"]
    if expect.gate and state not in expect.gate:
        problems.append(f"gate said {state!r}, expected one of {list(expect.gate)}")
    if state in expect.gate_not:
        problems.append(f"gate said {state!r}, which must never happen for this scenario")
    if expect.audit_clean and (audit_exit != 0 or blocks):
        problems.append(f"audit should be clean but exited {audit_exit} with blocks {[b['name'] for b in blocks]}")
    if expect.audit_block:
        hits = [b for b in blocks if expect.audit_block in b["name"]]
        if audit_exit != 2:
            problems.append(f"audit should exit 2, exited {audit_exit}")
        if not hits:
            problems.append(f"audit has no BLOCK on {expect.audit_block!r} (blocks: {[b['name'] for b in blocks]})")
        elif expect.fix_text and expect.fix_text not in hits[0]["fix"]:
            problems.append(f"audit BLOCK on {expect.audit_block!r} lacks the fix text {expect.fix_text!r}")
    return not problems, problems


# ---------------------------------------------------------------------------- snapshots
def snapshot(ctx: Ctx, scenarios: list[Scenario]) -> dict[str, Any]:
    """The Flagsmith-side state Docket could mutate, read with this script's own REST client."""
    snap: dict[str, Any] = {}
    for sc in scenarios:
        exp = ctx.rest.must("GET", f"/environments/{ctx.env_key}/experiments/{sc.xid}/")
        states = ctx.rest.rows(f"/environments/{ctx.env_key}/featurestates/?feature={sc.rt['feature_id']}")
        snap[sc.key] = {
            "experiment_status": exp.get("status"),
            "rollout": (exp.get("experiment_rollout") or {}).get("multivariate_feature_state_values"),
            "feature_states": [{"id": s["id"], "enabled": s["enabled"], "value": s["feature_state_value"],
                                "allocations": [(a["multivariate_feature_option"], a["percentage_allocation"])
                                                for a in s.get("multivariate_feature_state_values") or []],
                                "segment": s.get("feature_segment"), "identity": s.get("identity")}
                               for s in states]}
    return snap


# -------------------------------------------------------------------------------- phases
def phase_results_and_gates(ctx: Ctx) -> None:
    live = [s for s in ctx.scenarios if "traffic" in s.rt]
    if live:
        first = live[0]
        record = ctx.docket(f"{first.key}: gate BEFORE any results refresh", ["gate"], write_toml(ctx, first))
        first.rt["pre_refresh"] = {"exit": record.exit, "state": _gate_state(record.stdout)}
    time.sleep(ctx.args.settle)  # let any in-flight ingestion land before the single, final look
    for sc in live:
        try:
            refresh_and_wait(ctx, sc)
            sc.rt["reconcile"] = reconcile(ctx, sc)
        except HarnessError as exc:
            sc.rt["error"] = str(exc)
            ctx.log(f"ERROR {sc.key}: {exc}")
    for sc in live:
        if "payload" not in sc.rt:
            continue
        config = write_toml(ctx, sc)
        audit = ctx.docket(f"{sc.key}: audit", ["audit", "--events-url", ctx.events_url], config)
        gate = ctx.docket(f"{sc.key}: gate", ["gate"], config)
        gate_json = ctx.docket(f"{sc.key}: gate --json", ["gate", "--json"], config)
        report_path = ctx.path("reports", f"docket-{sc.key}.html")
        report = ctx.docket(f"{sc.key}: report", ["report", "--events-url", ctx.events_url, "--out",
                                                  str(report_path), "--dashboard", ctx.base], config)
        sc.rt["crashes"] = [{"command": c.label, "exception": crash_of(c)}
                            for c in (audit, gate, gate_json, report) if crash_of(c)]
        sc.rt.update(audit_exit=audit.exit, audit_checks=parse_audit(audit.stdout), gate_exit=gate.exit,
                     gate_state=_gate_state(gate.stdout), report_exit=report.exit,
                     report_file=ctx.rel(report_path))
        try:
            sc.rt["gate_json"] = json.loads(gate_json.stdout)
        except ValueError:
            sc.rt["gate_json"] = None
        experiment = ctx.rest.must("GET", f"/environments/{ctx.env_key}/experiments/{sc.xid}/")
        ctx.path("evidence", f"experiment-{sc.key}.json").write_text(json.dumps(experiment, indent=2))
        declared = [m.get("metric") for m in experiment.get("metrics") or []]
        sc.rt["declared_metric_order"] = declared
        sc.rt["payload_metric_order"] = [m.get("metric_id") for m in sc.rt["payload"].get("metrics") or []]
        check_primary(ctx, sc)


def crash_of(cmd: Cmd) -> str | None:
    """The exception line when the docket CLI died with a traceback instead of a verdict."""
    if "Traceback (most recent call last)" in cmd.stderr:
        lines = [ln for ln in cmd.stderr.strip().splitlines() if ln.strip()]
        return lines[-1][:200] if lines else "traceback"
    return None


def check_primary(ctx: Ctx, sc: Scenario) -> None:
    """Did Docket decide on the experiment's declared primary metric?

    The declared primary is the first metric of the experiment. Docket's numbers (gate --json) are
    compared with that metric's row in Flagsmith's own results, found by metric id.
    """
    docket_arms = ((sc.rt.get("gate_json") or {}).get("arms")) or {}
    if not docket_arms:
        return
    primary_id = sc.rt["declared_metric_order"][0] if sc.rt.get("declared_metric_order") else None
    row = next((m for m in sc.rt["payload"].get("metrics") or [] if m.get("metric_id") == primary_id), None)
    if row is None:
        return
    mine = {arm: float(v.get("sum", 0)) for arm, v in (row.get("variants") or {}).items()}
    theirs = {arm: float(v.get("total", 0)) for arm, v in docket_arms.items()}
    if mine != theirs:
        sc.rt["primary_mismatch"] = {"declared_primary_metric_id": primary_id, "flagsmith_row_sums": mine,
                                     "docket_arm_totals": theirs,
                                     "payload_order": sc.rt["payload_metric_order"],
                                     "declared_order": sc.rt["declared_metric_order"]}


def _gate_state(stdout: str) -> str | None:
    match = re.search(r"DECISION: ([A-Z_]+)", stdout)
    return match.group(1).lower() if match else None


def phase_extra_audits(ctx: Ctx) -> None:
    lift = ctx.by_key("lift")
    if not lift or "payload" not in lift.rt:
        return
    config = ctx.path("configs", f"docket.{lift.key}.toml")
    cloud = ctx.docket("lift: audit with the SDK events URL pointed at Flagsmith Cloud (negative control)",
                       ["audit", "--events-url", CLOUD_EVENTS_URL], config)
    checks = parse_audit(cloud.stdout)
    lift.rt["cloud_url_check"] = {"exit": cloud.exit,
                                  "blocked": any(c["name"] == "events url" and c["status"] == "block"
                                                 for c in checks)}
    login = ctx.docket("lift: gate logging in with DOCKET_EMAIL/DOCKET_PASSWORD instead of a token", ["gate"],
                       config, use_token=False)
    lift.rt["password_login"] = {"exit": login.exit, "state": _gate_state(login.stdout)}


def phase_release(ctx: Ctx) -> None:
    trio = [s for s in (ctx.by_key("aa"), ctx.by_key("lift"), ctx.by_key("guardrail")) if s and "payload" in s.rt]
    lift = ctx.by_key("lift")
    ctx.facts["release"] = {}
    if lift and "payload" in lift.rt:
        solo = write_release_toml(ctx, f"gt-{ctx.run_id}-lift-only", [lift], "release.lift-only.toml")
        rec = ctx.docket("release check: lift alone (positive control)", ["release", "check"], solo)
        ctx.facts["release"]["lift_only"] = {"exit": rec.exit, "state": _release_state(rec.stdout)}
    if len(trio) == 3:
        path = write_release_toml(ctx, f"gt-{ctx.run_id}", trio, "release.aa-lift-guardrail.toml")
        rec = ctx.docket("release check: aa + lift + guardrail", ["release", "check"], path)
        ctx.facts["release"]["trio"] = {"exit": rec.exit, "state": _release_state(rec.stdout)}
        before = snapshot(ctx, trio)
        ship = ctx.docket("release ship --confirm on the blocked docket (must refuse)",
                          ["release", "ship", "--confirm"], path, signing_key=ctx.signing_key)
        ctx.facts["release"]["trio_ship"] = {"exit": ship.exit, "mutated": snapshot(ctx, trio) != before}
        data = ctx.docket("release check --json: aa + lift + guardrail", ["release", "check", "--json"], path)
        try:
            ctx.facts["release"]["trio_json"] = json.loads(data.stdout)
        except ValueError:
            pass


def _release_state(stdout: str) -> str | None:
    match = re.search(r"RELEASE: ([A-Z_]+)", stdout)
    return match.group(1).lower() if match else None


def phase_refusals(ctx: Ctx) -> None:
    """`ship` must refuse everything that is not a winner, and must leave Flagsmith untouched."""
    # A scenario whose gate said "winner" is never fed to `ship --confirm` here: that would really
    # ship it. (For the A/A, the keyless and the typo scenarios that is already a failed expectation.)
    targets = [s for s in ctx.scenarios if s.key != "lift" and not s.reserved
               and s.rt.get("gate_state") not in (None, "winner")]
    before = snapshot(ctx, targets)
    outcomes = {}
    for sc in targets:
        rec = ctx.docket(f"{sc.key}: ship --confirm (must refuse, state {sc.rt['gate_state']})",
                         ["ship", "--confirm", "--record", str(ctx.path("evidence", f"must-not-exist-{sc.key}.json"))],
                         ctx.path("configs", f"docket.{sc.key}.toml"), signing_key=ctx.signing_key)
        outcomes[sc.key] = {"exit": rec.exit, "refused": "REFUSING" in rec.stdout,
                            "record_written": ctx.path("evidence", f"must-not-exist-{sc.key}.json").exists()}
    after = snapshot(ctx, targets)
    ctx.facts["refusals"] = {"outcomes": outcomes, "flagsmith_unchanged": before == after}
    lift = ctx.by_key("lift")
    if lift and lift.rt.get("gate_state") == "winner":
        pre = snapshot(ctx, [lift])
        rec = ctx.docket("lift: ship WITHOUT --confirm (dry run, must not mutate)", ["ship"],
                         ctx.path("configs", "docket.lift.toml"))
        ctx.facts["dry_run"] = {"exit": rec.exit, "would_ship": "Would ship" in rec.stdout,
                                "flagsmith_unchanged": snapshot(ctx, [lift]) == pre}


def phase_ship(ctx: Ctx) -> None:
    lift = ctx.by_key("lift")
    ship: dict[str, Any] = {}
    ctx.facts["ship"] = ship
    if not lift or lift.rt.get("gate_state") != "winner":
        ship["skipped"] = "the lift experiment was not a winner, so nothing was shipped"
        return
    key_file = ctx.path("signing.key")
    if not os.environ.get("DOCKET_SIGNING_KEY"):
        fd = os.open(key_file, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
        with os.fdopen(fd, "w") as handle:
            handle.write(ctx.signing_key + "\n")
        os.chmod(key_file, 0o600)
        ship["signing_key_file"] = str(key_file)
    record_path = ctx.path("record.json")
    ledger_path = ctx.path("ledger.jsonl")
    ship["record"], ship["ledger"] = ctx.rel(record_path), ctx.rel(ledger_path)
    before_all = snapshot(ctx, [s for s in ctx.scenarios if "experiment_id" in s.rt])
    ship["before"] = before_all["lift"]
    config = ctx.path("configs", "docket.lift.toml")
    rec = ctx.docket("lift: ship --confirm --sign", ["ship", "--confirm", "--sign", "--record", str(record_path),
                                                      "--ledger", str(ledger_path)], config,
                     signing_key=ctx.signing_key)
    ship["exit"] = rec.exit
    if rec.exit != 0:
        return
    verify = ctx.docket("verify the signed record", ["verify", str(record_path)], signing_key=ctx.signing_key)
    ship["verify_exit"] = verify.exit
    ctx.docket("ledger list", ["ledger", "list", str(ledger_path)])
    ledger = ctx.docket("ledger verify", ["ledger", "verify", str(ledger_path)], signing_key=ctx.signing_key)
    ship["ledger_verify_exit"] = ledger.exit
    record = json.loads(record_path.read_text())
    tamper = {}
    edited = json.loads(json.dumps(record))
    leader = edited["verdict"]["winner"]
    edited["verdict"]["inference"][leader]["lift"] += 0.01
    path = ctx.path("evidence", "tampered-lift.json")
    path.write_text(json.dumps(edited, indent=2))
    tamper["edited_lift"] = ctx.docket("tamper: edit the lift in a copy of the record, verify (must be INVALID)",
                                       ["verify", str(path)], signing_key=ctx.signing_key).exit
    edited = json.loads(json.dumps(record))
    edited["mutation"]["winner"] = "control"
    path = ctx.path("evidence", "tampered-mutation.json")
    path.write_text(json.dumps(edited, indent=2))
    tamper["edited_mutation"] = ctx.docket("tamper: edit the flag mutation in a copy, verify (must be INVALID)",
                                           ["verify", str(path)], signing_key=ctx.signing_key).exit
    tamper["wrong_key"] = ctx.docket("tamper: verify with a different key (must be INVALID)",
                                     ["verify", str(record_path)], signing_key=secrets.token_hex(32)).exit
    ship["tamper_exits"] = tamper
    again = ctx.docket("lift: ship --confirm a second time (must refuse: already completed)",
                       ["ship", "--confirm", "--record", str(ctx.path("evidence", "second-ship.json"))], config,
                       signing_key=ctx.signing_key)
    ship["second_ship"] = {"exit": again.exit, "refused": "REFUSING" in again.stdout,
                           "record_written": ctx.path("evidence", "second-ship.json").exists()}
    ctx.docket("lift: gate after ship (the completed experiment's frozen results)", ["gate"], config)
    ctx.docket("lift: audit after ship", ["audit", "--events-url", ctx.events_url], config)
    ship["after_all"] = snapshot(ctx, [s for s in ctx.scenarios if "experiment_id" in s.rt])


def sdk_split(sdk: Any, feature: str, prefix: str, count: int, transient: bool = False) -> dict[str, int]:
    """What the SDK serves `count` identities for one feature: {"variant=.. value=.. reason=..": n}."""
    seen: dict[str, int] = {}
    for i in range(count):
        flags = sdk.get_identity_flags(identifier=f"{prefix}-{i:04d}", transient=transient)
        flag = flags.get_flag(feature)
        label = f"variant={flag.variant!r} value={flag.value!r} enabled={flag.enabled} reason={flag.reason!r}"
        seen[label] = seen.get(label, 0) + 1
    return seen


def serves_only(seen: dict[str, int], variant: str | None, value: str) -> bool:
    return len(seen) == 1 and all(f"variant={variant!r} value={value!r} enabled=True" in label for label in seen)


def rollout_overrides(ctx: Ctx, feature_id: int) -> list[dict[str, Any]]:
    """The segment overrides on a feature, including the system one an experiment creates."""
    status, data = ctx.rest.call("GET", f"/features/feature-segments/?environment={ctx.env_id}&feature={feature_id}")
    rows = (data.get("results") if isinstance(data, dict) else None) or []
    return [{"id": r.get("id"), "segment_name": r.get("segment_name"), "is_system_segment": r.get("is_system_segment"),
             "managed_by": r.get("segment_managed_by")} for r in rows]


def phase_independent_confirmation(ctx: Ctx) -> None:
    """Confirm the ship from Flagsmith's own REST API and from the SDK, not from docket.client."""
    ship = ctx.facts.get("ship", {})
    lift = ctx.by_key("lift")
    if not lift or ship.get("exit") != 0:
        return
    rest, ek = ctx.rest, ctx.env_key
    exp = rest.must("GET", f"/environments/{ek}/experiments/{lift.xid}/")
    states = rest.rows(f"/environments/{ek}/featurestates/?feature={lift.rt['feature_id']}")
    options = rest.rows(f"/projects/{ctx.project_id}/features/{lift.rt['feature_id']}/mv-options/")
    by_id = {o["id"]: o for o in options}
    state = next((s for s in states if s.get("feature_segment") is None and s.get("identity") is None), {})
    allocations = [{"option_id": a["multivariate_feature_option"],
                    "key": by_id.get(a["multivariate_feature_option"], {}).get("key"),
                    "string_value": by_id.get(a["multivariate_feature_option"], {}).get("string_value"),
                    "percentage_allocation": a["percentage_allocation"]}
                   for a in state.get("multivariate_feature_state_values") or []]
    _, results = rest.call("GET", results_path(ctx, lift))
    final = (results or {}).get("results", {}) if isinstance(results, dict) else {}
    checks: dict[str, Any] = {
        "experiment_status": exp.get("status"),
        "results_is_final": final.get("is_final"),
        "feature_state_enabled": state.get("enabled"),
        "feature_state_value": state.get("feature_state_value"),
        "allocations": allocations,
        "treatment_option_allocation": next((a["percentage_allocation"] for a in allocations
                                             if a["key"] == lift.treat_key), None),
        "other_allocations": [a["percentage_allocation"] for a in allocations if a["key"] != lift.treat_key],
    }
    checks["rest_ok"] = (checks["experiment_status"] == "completed" and checks["feature_state_enabled"] is True
                         and checks["feature_state_value"] == lift.treat_value
                         and checks["treatment_option_allocation"] == 100
                         and all(p == 0 for p in checks["other_allocations"]))
    checks["segment_overrides_after_ship"] = rollout_overrides(ctx, lift.rt["feature_id"])
    # The ground truth for "shipped": what a client SDK gets. Fresh identities, asked repeatedly.
    from flagsmith import Flagsmith
    sdk = Flagsmith(environment_key=ek, api_url=ctx.base + "/api/v1")
    timeline: list[dict[str, Any]] = []
    ship_done = time.monotonic()
    while True:
        seen = sdk_split(sdk, lift.feature, f"gt-{ctx.run_id}-postship", ctx.args.post_ship_identities)
        timeline.append({"seconds_after_ship": round(time.monotonic() - ship_done, 1), "served": seen})
        if serves_only(seen, lift.treat_key, lift.treat_value):
            break
        if time.monotonic() - ship_done > ctx.args.ship_poll_seconds:
            break
        time.sleep(10)
    sdk.close()
    checks["sdk_timeline"] = timeline
    checks["sdk_serves_winner_to_everyone"] = serves_only(timeline[-1]["served"], lift.treat_key, lift.treat_value)
    checks["other_experiments_status"] = {
        sc.key: ship.get("after_all", {})[sc.key]["experiment_status"]
        for sc in ctx.scenarios if sc.key != "lift" and sc.key in ship.get("after_all", {})}
    ctx.facts["independent"] = checks
    ctx.log(f"independent confirmation: REST {'OK' if checks['rest_ok'] else 'MISMATCH'}, "
            f"SDK serves the winner to everyone: {checks['sdk_serves_winner_to_everyone']}")


def phase_reference_ship(ctx: Ctx) -> None:
    """What shipping a winner has to do on this Flagsmith, done by hand with the REST API.

    No Docket involved. A throwaway experiment on the same recipe; the winner is rolled out the way
    Flagsmith's own code allows it (PATCH the experiment's rollout while it is running), then the
    experiment is completed. The SDK is asked at every step.
    """
    lift = ctx.by_key("lift")
    if lift is None:
        return
    from flagsmith import Flagsmith
    rest, pid, ek = ctx.rest, ctx.project_id, ctx.env_key
    name = f"gt_{ctx.run_id.replace('-', '_')}_reference"
    feature = rest.must("POST", f"/projects/{pid}/features/", {
        "name": name, "type": "MULTIVARIATE", "initial_value": "control", "default_enabled": True}, "reference feature")
    option = rest.must("POST", f"/projects/{pid}/features/{feature['id']}/mv-options/", {
        "feature": feature["id"], "type": "unicode", "string_value": lift.treat_value, "key": lift.treat_key,
        "default_percentage_allocation": 50}, "reference variation")
    experiment = rest.must("POST", f"/environments/{ek}/experiments/", {
        "feature": feature["id"], "name": f"groundtruth {ctx.run_id} reference ship",
        "hypothesis": "reference: how a winner is really rolled out on this Flagsmith",
        "metrics": [{"metric": str(ctx.metric_ids[PURCHASE]), "expected_direction": "increase"}],
        "experiment_rollout": {"enabled": True, "rollout_percentage": 100,
                               "feature_state_value": {"value": "control", "type": "string"},
                               "multivariate_feature_state_values": [
                                   {"multivariate_feature_option": option["id"], "percentage_allocation": 50}]}},
        "reference experiment")
    xid = experiment["id"]
    rest.must("POST", f"/environments/{ek}/experiments/{xid}/start/", what="start the reference experiment")
    sdk = Flagsmith(environment_key=ek, api_url=ctx.base + "/api/v1")
    n = ctx.args.post_ship_identities
    prefix = f"gt-{ctx.run_id}-reference"
    ref: dict[str, Any] = {"feature": name, "experiment_id": xid}
    ref["1_running_before_any_change"] = sdk_split(sdk, name, prefix, n, transient=True)
    status, _ = rest.call("PATCH", f"/environments/{ek}/experiments/{xid}/rollout/", {
        "enabled": True, "rollout_percentage": 100,
        "feature_state_value": {"value": lift.treat_value, "type": "string"},
        "multivariate_feature_state_values": [{"multivariate_feature_option": option["id"],
                                               "percentage_allocation": 100}]})
    ref["2_patch_rollout_to_winner_100_status"] = status
    ref["2_after_patch"] = sdk_split(sdk, name, prefix, n, transient=True)
    status, _ = rest.call("POST", f"/environments/{ek}/experiments/{xid}/complete/")
    ref["3_complete_status"] = status
    ref["3_after_complete"] = sdk_split(sdk, name, prefix, n, transient=True)
    status, body = rest.call("PATCH", f"/environments/{ek}/experiments/{xid}/rollout/", {
        "enabled": True, "rollout_percentage": 100,
        "feature_state_value": {"value": lift.treat_value, "type": "string"},
        "multivariate_feature_state_values": [{"multivariate_feature_option": option["id"],
                                               "percentage_allocation": 100}]})
    ref["4_patch_rollout_after_complete"] = {"status": status, "body": body}
    overrides = rollout_overrides(ctx, feature["id"])
    if overrides:
        status, body = rest.call("DELETE", f"/features/feature-segments/{overrides[0]['id']}/")
        ref["5_delete_system_override"] = {"status": status, "body": body}
    sdk.close()
    ref["serves_winner_to_everyone"] = (serves_only(ref["2_after_patch"], lift.treat_key, lift.treat_value)
                                        and serves_only(ref["3_after_complete"], lift.treat_key, lift.treat_value))
    ctx.facts["reference_ship"] = ref
    ctx.path("evidence", "reference-ship.json").write_text(json.dumps(ref, indent=2))
    ctx.log(f"reference ship (PATCH rollout, then complete): SDK serves the winner to everyone: "
            f"{ref['serves_winner_to_everyone']}")


def sdk_split_cli(args: argparse.Namespace) -> int:
    """`--sdk-split FEATURE`: what does the SDK serve fresh identities right now? Read-only."""
    try:
        from flagsmith import Flagsmith
    except ImportError:
        print("the Flagsmith SDK is not installed in this Python: pip install flagsmith==6.7.0", file=sys.stderr)
        return 2
    key = args.env_key or read_dotenv(DEPLOY_ENV).get("FLAGSMITH_ENV_KEY", "")
    if not key:
        print("no environment key: pass --env-key or run deploy/flagsmith/setup.py", file=sys.stderr)
        return 2
    sdk = Flagsmith(environment_key=key, api_url=args.base.rstrip("/") + "/api/v1")
    stamp = datetime.now(timezone.utc).strftime("%H%M%S")
    for feature in [f for f in args.sdk_split.split(",") if f]:
        print(f"{feature}: {args.identities} fresh transient identities")
        try:
            seen = sdk_split(sdk, feature, f"gt-sdk-split-{stamp}", args.identities, transient=True)
        except Exception as exc:  # noqa: BLE001 - unknown feature, unreachable server
            print(f"  cannot evaluate: {exc}")
            return 2
        for label, count in sorted(seen.items(), key=lambda kv: -kv[1]):
            print(f"  {count:>5}  {label}")
    sdk.close()
    return 0


def reserved_scenario(ctx: Ctx) -> Scenario | None:
    return next((s for s in ctx.scenarios if s.reserved and "payload" in s.rt), None)


def phase_reserved_prepare(ctx: Ctx) -> None:
    """The extra winner: configs for a human to ship it, a read-only release check, an untouched baseline."""
    sc = reserved_scenario(ctx)
    if sc is None:
        return
    single = write_toml(ctx, sc, ctx.path("reserved", "docket.toml"))
    release = write_release_toml(ctx, f"gt-{ctx.run_id}-reserved", [sc], "unused",
                                 ctx.path("reserved", "docket.release.toml"))
    rec = ctx.docket("reserved winner: release check (read-only, must be CLEARED)", ["release", "check"], release)
    sc.rt["reserved_release_check"] = {"exit": rec.exit, "state": _release_state(rec.stdout)}
    sc.rt["baseline"] = snapshot(ctx, [sc])[sc.key]
    sc.rt["reserved_files"] = {"docket_toml": str(single), "docket_release_toml": str(release)}


def phase_reserved_finalize(ctx: Ctx) -> None:
    """Prove the reserved experiment is untouched and write down everything needed to ship it."""
    sc = reserved_scenario(ctx)
    if sc is None:
        return
    now = snapshot(ctx, [sc])[sc.key]
    _, results = ctx.rest.call("GET", results_path(ctx, sc))
    inner = (results or {}).get("results") or {} if isinstance(results, dict) else {}
    untouched = now == sc.rt.get("baseline") and now["experiment_status"] == "running"
    handle = {
        "experiment_id": sc.xid, "feature_name": sc.feature, "feature_id": sc.rt["feature_id"],
        "environment_key": ctx.env_key, "project_id": ctx.project_id, "base_url": ctx.base,
        "treatment_key": sc.treat_key, "treatment_value": sc.treat_value,
        "docket_toml": sc.rt["reserved_files"]["docket_toml"],
        "docket_release_toml": sc.rt["reserved_files"]["docket_release_toml"],
        "gate": {"state": sc.rt.get("gate_state"), "exit": sc.rt.get("gate_exit")},
        "audit_exit": sc.rt.get("audit_exit"),
        "release_check": sc.rt.get("reserved_release_check"),
        "results_as_of": inner.get("as_of"), "results_is_final": inner.get("is_final"),
        "experiment_status_now": now["experiment_status"], "untouched_since_gate": untouched,
        "credentials_file": str(DEPLOY_ENV),
        "credential_keys": ["FLAGSMITH_ADMIN_EMAIL", "FLAGSMITH_ADMIN_PASSWORD"],
        "signing_key_file": ctx.facts.get("ship", {}).get("signing_key_file"),
        "signed_record": ctx.facts.get("ship", {}).get("record"),
        "how_to_ship_fish": [
            "set -gx DOCKET_TOKEN (python3 deploy/flagsmith/setup.py token 2>/dev/null)",
            f"python3 -m docket.cli --config {sc.rt['reserved_files']['docket_toml']} gate",
            f"python3 -m docket.cli --config {sc.rt['reserved_files']['docket_release_toml']} release check",
            f"python3 -m docket.cli --config {sc.rt['reserved_files']['docket_toml']} ship --confirm"],
        "note": ("results are the stored snapshot from the single refresh after traffic; `docket audit` WARNs "
                 "once it is older than 30 minutes, and POST .../results/refresh/ re-reads the same data "
                 "(Flagsmith allows one refresh per 5 minutes)")}
    sc.rt["reserved_handle"] = handle
    ctx.facts["reserved"] = handle
    ctx.path("reserved", "reserved.json").write_text(json.dumps(handle, indent=2))
    ctx.log(f"reserved winner: experiment #{sc.xid} ({sc.feature}) untouched={untouched}")


def phase_cleanup(ctx: Ctx) -> None:
    for sc in ctx.scenarios:
        if "experiment_id" not in sc.rt:
            continue
        ctx.rest.call("POST", f"/environments/{ctx.env_key}/experiments/{sc.xid}/complete/")
        ctx.rest.call("DELETE", f"/projects/{ctx.project_id}/features/{sc.rt['feature_id']}/")
    ctx.log("cleanup: completed the experiments and deleted their features")


# ---------------------------------------------------------------------------------- report
def pct(x: float | None, signed: bool = True) -> str:
    return "n/a" if x is None else (f"{x:+.1%}" if signed else f"{x:.1%}")


def arm_counts(sc: Scenario) -> tuple[str, str]:
    """(identities the app exposed, identities Flagsmith recorded for the declared primary metric)."""
    payload = sc.rt.get("payload") or {}
    declared = (sc.rt.get("declared_metric_order") or [None])[0]
    row = next((m for m in payload.get("metrics") or [] if m.get("metric_id") == declared), None)
    seen = "/".join(f"{a}={int(v['n'])}" for a, v in sorted((row or {}).get("variants", {}).items())) or "n/a"
    sent = "/".join(f"{a}={v['n']}" for a, v in sorted(sc.rt.get("traffic", {}).get("recorded", {}).items())) or "n/a"
    return sent, seen


def table_rows(ctx: Ctx) -> list[dict[str, Any]]:
    rows = []
    for sc in ctx.scenarios:
        if "gate_state" not in sc.rt and "error" not in sc.rt:
            continue
        ok, problems = judge(sc)
        gate = sc.rt.get("gate_json") or {}
        leader = gate.get("winner")
        inference = (gate.get("inference") or {}).get(leader or "", {}) if gate else {}
        sent, seen = arm_counts(sc)
        blocks = [c["name"] for c in sc.rt.get("audit_checks", []) if c["status"] == "block"]
        rows.append({
            "key": sc.key, "title": sc.title, "core": sc.core, "experiment": sc.rt.get("experiment_id"),
            "feature": sc.rt.get("feature_name"), "truth": sc.truth, "users": sc.users,
            "sent_per_arm": sent, "flagsmith_per_arm": seen, "gate_state": sc.rt.get("gate_state") or ("CRASH" if sc.rt.get("crashes") else None),
            "gate_exit": sc.rt.get("gate_exit"), "audit_exit": sc.rt.get("audit_exit"), "audit_blocks": blocks,
            "lift": inference.get("lift"), "ci_low": inference.get("ci_low"), "ci_high": inference.get("ci_high"),
            "chance_to_win": inference.get("chance_to_win"), "time_to_results_s": sc.rt.get("results_seconds"),
            "reconciled": (sc.rt.get("reconcile") or {}).get("all_match"),
            "expected": (" or ".join(sc.expect.gate) if sc.expect.gate else
                         ("audit BLOCK on " + sc.expect.audit_block if sc.expect.audit_block
                          else "not " + "/".join(sc.expect.gate_not))),
            "pass": ok, "problems": problems, "error": sc.rt.get("error")})
    return rows


def render_table(rows: list[dict[str, Any]]) -> str:
    head = ("| experiment | id | planted truth | n per arm sent / Flagsmith saw | Docket gate (exit) | audit (exit) "
            "| lift [95% interval], chance | time to results | expected | |\n|---|---|---|---|---|---|---|---|---|---|\n")
    body = ""
    for r in rows:
        stat = ("n/a" if r["lift"] is None else
                f"{pct(r['lift'])} [{pct(r['ci_low'])}, {pct(r['ci_high'])}], {pct(r['chance_to_win'], False)}")
        audit = f"{r['audit_exit']}" + (f" BLOCK: {', '.join(r['audit_blocks'])}" if r["audit_blocks"] else "")
        body += (f"| {r['title']}{'' if r['core'] else ' *'} | {r['experiment']} | {r['truth']} | "
                 f"{r['sent_per_arm']} / {r['flagsmith_per_arm']} | **{r['gate_state']}** ({r['gate_exit']}) | "
                 f"{audit} | {stat} | {r['time_to_results_s']}s | {r['expected']} | "
                 f"{'PASS' if r['pass'] else 'FAIL'} |\n")
    return head + body


def fence(text: str) -> str:
    return "```\n" + text.rstrip("\n") + "\n```\n"


def source_digest() -> str:
    h = hashlib.sha256()
    for path in sorted((ROOT / "docket").glob("*.py")):
        h.update(path.name.encode())
        h.update(path.read_bytes())
    return h.hexdigest()[:16]


def git_state() -> str:
    try:
        sha = subprocess.run(["git", "-C", str(ROOT), "rev-parse", "--short", "HEAD"], capture_output=True,
                             text=True, timeout=10).stdout.strip()
        dirty = subprocess.run(["git", "-C", str(ROOT), "status", "--porcelain", "--", "docket"],
                               capture_output=True, text=True, timeout=10).stdout.strip()
        return f"{sha}{' + uncommitted changes under docket/' if dirty else ''}"
    except (OSError, subprocess.SubprocessError):
        return "unknown"


def render_report(ctx: Ctx, rows: list[dict[str, Any]], seconds: float) -> str:
    facts, out = ctx.facts, []
    out.append(f"# Docket ground-truth run `{ctx.run_id}`\n")
    out.append("Generated by `demo/groundtruth.py`. Everything below is captured output or computed from it; "
               "tokens, passwords and the signing key are masked. The expectations were fixed in the script "
               "before any traffic was sent.\n")
    out.append("## Environment\n")
    out.append(f"- Flagsmith: `{ctx.base}`, image tag `{facts.get('version', {}).get('image_tag')}`, "
               f"experimentation enabled: {facts.get('version', {}).get('experimentation_enabled')}, "
               f"enterprise: {facts.get('version', {}).get('is_enterprise')}")
    out.append(f"- Environment key `{ctx.env_key}` (project {ctx.project_id}); warehouse "
               f"`{facts.get('warehouse', {}).get('warehouse_type')}` "
               f"{facts.get('warehouse', {}).get('config')}: {facts.get('warehouse', {}).get('status')}")
    out.append(f"- SDK: {facts.get('sdk')} (Python {platform.python_version()}), events URL `{ctx.events_url}`")
    out.append(f"- Docket: `docket 0.1.0`, git `{git_state()}`, source digest `{source_digest()}`")
    out.append(f"- Workers {ctx.args.workers}, seed {ctx.args.seed}, scale {ctx.args.scale}, "
               f"run {ctx.run_id}, total wall time {seconds:.0f}s\n")
    out.append("## Verdict table\n")
    out.append(render_table(rows))
    out.append("`*` extended scenario beyond the four required ones. \"n per arm\" is the number of identities "
               "the app sent an exposure for, then the number Flagsmith recorded (they must match).\n")
    for r in rows:
        if r["problems"] or r["error"]:
            out.append(f"- **{r['title']}**: " + "; ".join(r["problems"] + ([r["error"]] if r["error"] else [])))
    out.append("\n## Traffic, sent versus recorded\n")
    out.append("| scenario | users | served control/treat | SDK variant observed (variant\\|value: count) | SDK warnings "
               "| errors | traffic s | flush s | reconciled with Flagsmith |\n|---|---|---|---|---|---|---|---|---|")
    for sc in ctx.scenarios:
        t = sc.rt.get("traffic")
        if not t:
            continue
        served = "/".join(f"{a}={v['n']}" for a, v in sorted(t["served"].items()))
        observed = ", ".join(f"`{k}`: {v}" for k, v in sorted(t["observed"].items()))
        out.append(f"| {sc.key} | {sc.users} | {served} | {observed} | {t['sdk_warnings']} | {t['errors']} | "
                   f"{t['traffic_seconds']} | {t['flush_seconds']} | {(sc.rt.get('reconcile') or {}).get('all_match')} |")
    out.append("\n## Release docket and refusals\n")
    release = facts.get("release", {})
    out.append(f"- `release check` aa+lift+guardrail: **{release.get('trio', {}).get('state')}** "
               f"(exit {release.get('trio', {}).get('exit')}); lift alone: "
               f"**{release.get('lift_only', {}).get('state')}** (exit {release.get('lift_only', {}).get('exit')})")
    out.append(f"- `release ship --confirm` on the blocked docket: exit {release.get('trio_ship', {}).get('exit')}, "
               f"Flagsmith mutated: {release.get('trio_ship', {}).get('mutated')}")
    refusals = facts.get("refusals", {})
    out.append(f"- `ship --confirm` on every non-winner: {refusals.get('outcomes')}; "
               f"Flagsmith unchanged afterwards: {refusals.get('flagsmith_unchanged')}")
    out.append(f"- `ship` without `--confirm` on the winner: {facts.get('dry_run')}")
    out.append("\n## Ship and independent confirmation\n")
    out.append("```json\n" + json.dumps({"ship": {k: v for k, v in facts.get("ship", {}).items()
                                                  if k not in ("before", "after_all")},
                                         "independent": facts.get("independent")}, indent=2, default=str) + "\n```\n")
    reference = facts.get("reference_ship")
    if reference:
        out.append("\n## Reference: how a winner is rolled out on this Flagsmith, by hand (no Docket)\n")
        out.append("A throwaway experiment, same recipe. The SDK is asked for 200 fresh identities after every step.\n")
        out.append("```json\n" + json.dumps(reference, indent=2) + "\n```\n")
    reserved = facts.get("reserved")
    if reserved:
        out.append("\n## Reserved winner (audited and gated, never shipped)\n")
        out.append("```json\n" + json.dumps(reserved, indent=2) + "\n```\n")
    out.append("## Captured command output\n")
    for cmd in ctx.commands:
        out.append(f"### {cmd.label}\n")
        out.append(f"`$ {cmd.shown}`  exit **{cmd.exit}**  ({cmd.secs:.1f}s)\n")
        text = cmd.stdout + (("\n[stderr]\n" + cmd.stderr) if cmd.stderr.strip() else "")
        out.append(fence(text))
    if ctx.notes:
        out.append("## Notes\n")
        out += [f"- {n}" for n in ctx.notes]
    return "\n".join(out) + "\n"


# ----------------------------------------------------------------------------------- main
def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--base", default=os.environ.get("GT_BASE") or os.environ.get("DOCKET_BASE")
                   or "http://localhost:8100", help="Flagsmith base URL (default http://localhost:8100)")
    p.add_argument("--email", help="admin email (default $DOCKET_EMAIL, else deploy/flagsmith/.env)")
    p.add_argument("--password", help="admin password (prefer $DOCKET_PASSWORD: argv is visible in ps)")
    p.add_argument("--env-key", help="environment key (default: deploy/flagsmith/.env, else discovered)")
    p.add_argument("--events-url", help="events URL given to the SDK and to `docket audit` (default BASE/api/)")
    p.add_argument("--out", help="output directory (default demo/groundtruth-runs/<run-id>)")
    p.add_argument("--only", help="comma-separated scenario keys to run (default: all)")
    p.add_argument("--core-only", action="store_true", help="skip the extended scenarios (losing, srm, tiny)")
    p.add_argument("--aa-replicates", type=int, default=0, help="extra A/A experiments, to count false winners")
    p.add_argument("--users", type=int, default=6000, help="users in each large scenario (default 6000, ~3000/arm)")
    p.add_argument("--scale", type=float, default=1.0, help="multiply every user count (smoke tests)")
    p.add_argument("--base-rate", type=float, default=0.10)
    p.add_argument("--lift-rate", type=float, default=0.15)
    p.add_argument("--big-rate", type=float, default=0.18)
    p.add_argument("--loss-rate", type=float, default=0.06)
    p.add_argument("--down-rate", type=float, default=0.06, help="the improved rate in the lower-is-better scenario")
    p.add_argument("--refund-rate", type=float, default=0.02)
    p.add_argument("--bad-refund-rate", type=float, default=0.10)
    p.add_argument("--drop-rate", type=float, default=0.30)
    p.add_argument("--workers", type=int, default=8, help="concurrent synthetic users (default 8: be gentle)")
    p.add_argument("--seed", type=int, default=20261129)
    p.add_argument("--settle", type=float, default=8.0, help="seconds to wait after the last flush before refreshing")
    p.add_argument("--results-timeout", type=int, default=180)
    p.add_argument("--post-ship-identities", type=int, default=200)
    p.add_argument("--ship-poll-seconds", type=int, default=60,
                   help="how long to keep asking the SDK what fresh identities get after the ship (default 60)")
    p.add_argument("--sdk-split", metavar="FEATURE[,FEATURE]",
                   help="just print what the SDK serves fresh identities for these features, then exit")
    p.add_argument("--identities", type=int, default=200, help="identities for --sdk-split")
    p.add_argument("--no-ship", action="store_true", help="never ship (skips the signed ship and its checks)")
    p.add_argument("--cleanup", action="store_true", help="complete the experiments and delete their features "
                   "afterwards (for smoke tests; a real run leaves them for inspection)")
    return p.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = parse_args(argv)
    if args.sdk_split:
        return sdk_split_cli(args)
    ctx = Ctx(args)
    started = time.monotonic()
    try:
        ctx.run_dir.mkdir(parents=True, exist_ok=True)
        (ctx.run_dir / ".gitignore").write_text("signing.key\n")
        ctx.log(f"run {ctx.run_id} against {ctx.base}; output in {ctx.rel(ctx.run_dir)}")
        version = fetch_version(ctx.base)
        if not version.get("experimentation_enabled"):
            raise HarnessError("this Flagsmith has EXPERIMENTATION_ENABLED off")
        ctx.facts["version"] = version
        resolve_credentials(ctx)
        probe = subprocess.run(ctx.docket_cmd + ["--version"], cwd=ROOT, capture_output=True, text=True,
                               env={**os.environ, "PYTHONPATH": str(ROOT)})
        if probe.returncode != 0:
            raise HarnessError(f"cannot run the docket CLI: {probe.stderr.strip()[-300:]}")
        ctx.log(probe.stdout.strip())
        try:
            from importlib.metadata import version as dist_version
            import flagsmith  # noqa: F401 - fail now, not after experiments exist
            ctx.facts["sdk"] = f"flagsmith {dist_version('flagsmith')}"
        except ImportError:
            raise HarnessError("the Flagsmith SDK is not installed in this Python: pip install flagsmith==6.7.0 "
                               "in a venv outside the repo, and run this script with that venv's python") from None
        ctx.signing_key = os.environ.get("DOCKET_SIGNING_KEY") or secrets.token_hex(32)
        ctx.mask.add(ctx.signing_key)
        ensure_environment(ctx)
        ctx.log(f"environment {ctx.env_key} in project {ctx.project_id}")

        scenarios = default_scenarios(args)
        wanted = set(args.only.split(",")) if args.only else None
        ctx.scenarios = [s for s in scenarios if (s.key in wanted if wanted else s.core or not args.core_only)]
        if not ctx.scenarios:
            raise HarnessError("no scenarios selected")
        needed = ({sc.metric_event for sc in ctx.scenarios}
                  | {sc.second_event for sc in ctx.scenarios if sc.guardrail})
        for event, direction, description in METRICS:  # fixed order: relative metric ids matter
            if event in needed:
                ctx.metric_ids[event] = ensure_metric(ctx, event, direction, description)
        for sc in list(ctx.scenarios):
            if sc.second_lower_id and not ctx.metric_ids[sc.second_event] < ctx.metric_ids[sc.metric_event]:
                ctx.notes.append(
                    f"scenario `{sc.key}` was skipped: it needs metric `{sc.second_event}` "
                    f"(id {ctx.metric_ids[sc.second_event]}) to have a lower id than `{sc.metric_event}` "
                    f"(id {ctx.metric_ids[sc.metric_event]}), but the metrics already exist in the other order")
                ctx.scenarios.remove(sc)
        ctx.facts["metric_ids"] = dict(ctx.metric_ids)

        for sc in ctx.scenarios:
            provision(ctx, sc)
        ctx.log("waiting 3s so no event is stamped before an experiment's start")
        time.sleep(3)
        for sc in ctx.scenarios:
            try:
                drive(ctx, sc)
            except HarnessError:
                raise
            except Exception as exc:  # noqa: BLE001 - one scenario must not sink the run
                sc.rt["error"] = f"traffic failed: {exc!r}"
                ctx.log(f"ERROR {sc.key}: {sc.rt['error']}")
        phase_results_and_gates(ctx)
        phase_extra_audits(ctx)
        phase_reserved_prepare(ctx)
        phase_release(ctx)
        phase_refusals(ctx)
        if not args.no_ship:
            phase_ship(ctx)
            phase_independent_confirmation(ctx)
            phase_reference_ship(ctx)
        phase_reserved_finalize(ctx)
        rows = table_rows(ctx)
        seconds = time.monotonic() - started
        (ctx.run_dir / "REPORT.md").write_text(render_report(ctx, rows, seconds))
        (ctx.run_dir / "summary.json").write_text(json.dumps(
            {"run_id": ctx.run_id, "base": ctx.base, "environment_key": ctx.env_key, "rows": rows,
             "release": ctx.facts.get("release"), "refusals": ctx.facts.get("refusals"),
             "ship": {k: v for k, v in ctx.facts.get("ship", {}).items() if k not in ("before", "after_all")},
             "independent": ctx.facts.get("independent"), "reserved": ctx.facts.get("reserved"),
             "reference_ship": ctx.facts.get("reference_ship"), "metric_ids": ctx.facts.get("metric_ids"),
             "seconds": round(seconds, 1)}, indent=2, default=str))
        print()
        print(render_table(rows))
        failed = [r["title"] for r in rows if not r["pass"]]
        ctx.log(f"report: {ctx.rel(ctx.run_dir / 'REPORT.md')}")
        if args.cleanup:
            phase_cleanup(ctx)
        if failed:
            ctx.log(f"EXPECTATION FAILED: {failed}")
            return 1
        ctx.log("every expectation held")
        return 0
    except HarnessError as exc:
        ctx.log(f"ERROR: {exc}")
        return 2
    except KeyboardInterrupt:
        ctx.log("interrupted")
        return 130


if __name__ == "__main__":
    raise SystemExit(main())
