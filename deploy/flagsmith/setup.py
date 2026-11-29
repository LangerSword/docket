#!/usr/bin/env python3
"""Stand up Docket's own persistent, self-hosted Flagsmith (deploy/flagsmith).

    python3 deploy/flagsmith/setup.py              # = `up`: generate secrets, start, provision
    python3 deploy/flagsmith/setup.py status
    python3 deploy/flagsmith/setup.py env          # export lines for DOCKET_* (pipe into your shell)
    python3 deploy/flagsmith/setup.py credentials  # print the admin login (a secret)
    python3 deploy/flagsmith/setup.py token        # print an API token (a secret) for CI
    python3 deploy/flagsmith/setup.py backup       # pg_dump | gzip into deploy/flagsmith/backups/
    python3 deploy/flagsmith/setup.py down         # stop; keeps data and .env
    python3 deploy/flagsmith/setup.py destroy      # delete ALL data (asks you to type the project name)

`up` is idempotent: re-running it reuses .env, the running stack, the admin, and
the organisation / project / environment / warehouse connection it finds by name.

Secrets (Postgres password, Django secret key, warehouse-credentials secret, the
first admin's password) are generated with `secrets`, written to
deploy/flagsmith/.env with mode 0600, and never printed. Only stdlib is used.
"""
from __future__ import annotations

import argparse
import gzip
import json
import os
import re
import secrets
import shlex
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
COMPOSE_FILE = HERE / "docker-compose.yml"
# Both can be overridden to run a second, throwaway instance next to the real one (the tests of
# `destroy` and of a from-scratch `up` do exactly that): the compose project name decides which
# containers and which `<project>_pgdata` volume every command touches.
PROJECT = os.environ.get("DOCKET_FLAGSMITH_PROJECT", "docket-flagsmith")
ENV_FILE = Path(os.environ.get("DOCKET_FLAGSMITH_ENV_FILE", HERE / ".env"))
BACKUP_DIR = Path(os.environ.get("DOCKET_FLAGSMITH_BACKUP_DIR", HERE / "backups"))
VOLUME = f"{PROJECT}_pgdata"
DEFAULT_ENV_FILE = HERE / ".env"


def shown_env() -> str:
    """How messages name the env file: the short repo-relative path for the default one."""
    return "deploy/flagsmith/.env" if ENV_FILE == DEFAULT_ENV_FILE else str(ENV_FILE)
DEFAULT_IMAGE = "docker.flagsmith.com/flagsmith/flagsmith:2.294.0"
DEFAULT_POSTGRES = "postgres:15-alpine"

SECRET_KEYS = ("POSTGRES_PASSWORD", "DJANGO_SECRET_KEY", "WAREHOUSE_CREDENTIALS_SECRET",
               "FLAGSMITH_ADMIN_PASSWORD")
# Values compose reads from .env. Anything with whitespace, quotes, `#` or `$` would be
# re-interpreted by the dotenv parser, so those are refused instead of escaped.
_SAFE_VALUE = re.compile(r"^[A-Za-z0-9_@%+=:,./-]*$")


class SetupError(RuntimeError):
    """A failure with a message the user can act on; printed without a traceback."""


# --------------------------------------------------------------------------- dotenv
def parse_env(text: str) -> dict[str, str]:
    values: dict[str, str] = {}
    for line in text.splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, _, value = line.partition("=")
        values[key.strip()] = value.strip().strip('"').strip("'")
    return values


def read_env(path: Path = ENV_FILE) -> dict[str, str]:
    return parse_env(path.read_text()) if path.exists() else {}


def check_value(key: str, value: str) -> str:
    if not _SAFE_VALUE.match(value):
        raise SetupError(f"{key} contains characters that are not safe in .env "
                         f"(allowed: letters, digits and _ @ % + = : , . / -): {value!r}")
    return value


def render_env(config: dict[str, str]) -> str:
    """The first-run .env, grouped so a human can tell secrets from settings."""
    def block(title: str, keys: list[str]) -> str:
        return f"# --- {title}\n" + "".join(f"{k}={check_value(k, config[k])}\n" for k in keys if k in config)

    secret_keys = [k for k in config if k in SECRET_KEYS]
    other = [k for k in config if k not in SECRET_KEYS and not k.startswith("FLAGSMITH_ENV")
             and k not in ("FLAGSMITH_ORG_ID", "FLAGSMITH_PROJECT_ID")]
    return (
        "# Written by deploy/flagsmith/setup.py. Mode 0600. NEVER commit this file.\n"
        "# Do not edit the secrets after the first start: Postgres keeps the password it was\n"
        "# initialised with, and the warehouse secret encrypts stored credentials.\n"
        + block("secrets (random, generated once)", secret_keys)
        + block("settings", other)
        + block("provisioned by setup.py (public identifiers, not secrets)",
                [k for k in ("FLAGSMITH_ORG_ID", "FLAGSMITH_PROJECT_ID", "FLAGSMITH_ENV_KEY") if k in config])
    )


def write_private(path: Path, text: str) -> None:
    """Write `text` to `path` so that it is never readable by anyone but the owner."""
    tmp = path.with_name(path.name + ".tmp")
    fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    try:
        with os.fdopen(fd, "w") as handle:
            handle.write(text)
        os.chmod(tmp, 0o600)
        os.replace(tmp, path)
    finally:
        if tmp.exists():
            tmp.unlink()


def new_secrets() -> dict[str, str]:
    return {
        "POSTGRES_PASSWORD": secrets.token_urlsafe(32),
        "DJANGO_SECRET_KEY": secrets.token_urlsafe(64),
        "WAREHOUSE_CREDENTIALS_SECRET": secrets.token_urlsafe(48),
        "FLAGSMITH_ADMIN_PASSWORD": secrets.token_urlsafe(24),
    }


def shell_quote(value: str, shell: str) -> str:
    if shell == "fish":
        return "'" + value.replace("\\", "\\\\").replace("'", "\\'") + "'"
    return shlex.quote(value)


def render_exports(values: dict[str, str], shell: str) -> str:
    if shell == "dotenv":
        return "".join(f"{k}={v}\n" for k, v in values.items())
    if shell == "fish":
        return "".join(f"set -gx {k} {shell_quote(v, 'fish')}\n" for k, v in values.items())
    return "".join(f"export {k}={shell_quote(v, 'sh')}\n" for k, v in values.items())


# ---------------------------------------------------------------------------- docker
def compose_env(dummy_secrets: bool = False) -> dict[str, str]:
    env = os.environ.copy()
    if dummy_secrets:
        # `down`/`ps` still parse the file, and `${VAR:?}` would abort without .env.
        for key in ("POSTGRES_PASSWORD", "DJANGO_SECRET_KEY", "WAREHOUSE_CREDENTIALS_SECRET"):
            env.setdefault(key, "unused-for-down")
    return env


def compose_cmd(*args: str) -> list[str]:
    cmd = ["docker", "compose", "-p", PROJECT, "--project-directory", str(HERE), "-f", str(COMPOSE_FILE)]
    if ENV_FILE.exists():
        cmd += ["--env-file", str(ENV_FILE)]
    return cmd + list(args)


def run_compose(*args: str, check: bool = True, input: str | None = None,
                timeout: int | None = None) -> subprocess.CompletedProcess:
    proc = subprocess.run(compose_cmd(*args), env=compose_env(dummy_secrets=not ENV_FILE.exists()),
                          input=input, text=True, capture_output=True, timeout=timeout)
    if check and proc.returncode != 0:
        raise SetupError(f"docker compose {' '.join(args)} failed ({proc.returncode}):\n"
                         f"{(proc.stderr or proc.stdout).strip()[-2000:]}")
    return proc


def require_docker() -> None:
    try:
        proc = subprocess.run(["docker", "info", "--format", "{{.ServerVersion}}"],
                              capture_output=True, text=True, timeout=30)
    except FileNotFoundError:
        raise SetupError("docker is not installed or not on PATH") from None
    except subprocess.TimeoutExpired:
        raise SetupError("`docker info` timed out: is the daemon running?") from None
    if proc.returncode != 0:
        raise SetupError("docker is not reachable (is the daemon running, and is your user in the "
                         f"docker group?):\n{proc.stderr.strip()[-500:]}")
    probe = subprocess.run(["docker", "compose", "version"], capture_output=True, text=True)
    if probe.returncode != 0:
        raise SetupError("`docker compose` (v2 plugin) is required")


def volume_exists() -> bool:
    return subprocess.run(["docker", "volume", "inspect", VOLUME], capture_output=True).returncode == 0


def running_services() -> list[str]:
    proc = run_compose("ps", "--status", "running", "--format", "{{.Service}}", check=False)
    return [line.strip() for line in proc.stdout.splitlines() if line.strip()]


def port_in_use(port: int, host: str = "127.0.0.1") -> bool:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.settimeout(1)
        return sock.connect_ex((host, port)) == 0


# ------------------------------------------------------------------------------ http
def http(method: str, url: str, body: dict | None = None, token: str | None = None,
         timeout: int = 30) -> tuple[int, Any]:
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(url, data=data, method=method)
    request.add_header("Content-Type", "application/json")
    if token:
        request.add_header("Authorization", f"Token {token}")
    def decode(text: str) -> Any:
        # /health answers with a plain-text body, the API with JSON.
        if not text:
            return {}
        try:
            return json.loads(text)
        except ValueError:
            return text

    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return response.status, decode(response.read().decode(errors="replace"))
    except urllib.error.HTTPError as exc:
        return exc.code, decode(exc.read().decode(errors="replace"))


def wait_health(base: str, timeout: int) -> None:
    deadline = time.monotonic() + timeout
    last = "no response"
    while time.monotonic() < deadline:
        try:
            status, _ = http("GET", base + "/health", timeout=5)
            if status == 200:
                return
            last = f"HTTP {status}"
        except (urllib.error.URLError, OSError) as exc:
            last = str(exc)
        time.sleep(2)
    raise SetupError(f"Flagsmith did not become healthy at {base}/health within {timeout}s ({last}).\n"
                     f"Look at the logs: docker compose -p {PROJECT} -f {COMPOSE_FILE} logs --tail 100")


def results(data: Any) -> list:
    return list(data.get("results") or []) if isinstance(data, dict) else list(data or [])


# ------------------------------------------------------------------------ provisioning
ADMIN_SNIPPET = """\
from users.models import FFAdminUser
email = {email!r}
password = {password!r}
user = FFAdminUser.objects.filter(email=email).first()
if user is None:
    FFAdminUser.objects.create_superuser(email=email, password=password,
                                         first_name='Docket', last_name='Admin')
    print('DOCKET_ADMIN_CREATED')
else:
    print('DOCKET_ADMIN_EXISTS')
"""

RESET_SNIPPET = """\
from users.models import FFAdminUser
user = FFAdminUser.objects.get(email={email!r})
user.set_password({password!r})
user.save()
print('DOCKET_ADMIN_PASSWORD_SET')
"""


def ensure_admin(email: str, password: str) -> bool:
    """Create the first superuser unless it exists. True when it was created.

    The code is fed through stdin, which keeps the password out of `ps`, shell
    history and `docker inspect` (argv or `-e VAR=value` would not).
    """
    out = run_compose("exec", "-T", "flagsmith", "flagsmith", "shell",
                      input=ADMIN_SNIPPET.format(email=email, password=password), timeout=180)
    if "DOCKET_ADMIN_CREATED" in out.stdout:
        return True
    if "DOCKET_ADMIN_EXISTS" in out.stdout:
        return False
    raise SetupError("could not create the first admin inside the flagsmith container:\n"
                     + (out.stderr or out.stdout).strip()[-1500:])


def login(base: str, email: str, password: str) -> str:
    status, data = http("POST", base + "/api/v1/auth/login/", {"email": email, "password": password})
    if status != 200 or not isinstance(data, dict) or not data.get("key"):
        raise SetupError(
            f"cannot log in as {email} ({status}). The admin already exists with a different "
            "password than FLAGSMITH_ADMIN_PASSWORD in .env (for example the password was changed "
            "in the UI, or .env was restored from an older copy).\n"
            "To make the database match .env again:  python3 deploy/flagsmith/setup.py reset-admin\n"
            "(repeated bad logins lock the account for a while: django-axes is on)")
    return str(data["key"])


def provision(base: str, token: str, org_name: str, project_name: str,
              env_name: str) -> dict[str, Any]:
    api = base + "/api/v1"

    def must(status: int, data: Any, what: str) -> Any:
        if status not in (200, 201):
            hint = ""
            if status == 403 and "project" in what:
                hint = ("\nThe free self-hosted plan allows one project per organisation (MAX_PROJECTS_IN_FREE_PLAN=1 "
                        "in the image). Keep the existing project's name, or pass a different --org.")
            raise SetupError(f"cannot {what}: HTTP {status} {str(data)[:300]}{hint}")
        return data

    created: list[str] = []
    orgs = results(http("GET", f"{api}/organisations/?page_size=100", token=token)[1])
    org = next((o for o in orgs if o.get("name") == org_name), None)
    if org is None:
        org = must(*http("POST", f"{api}/organisations/", {"name": org_name}, token), "create the organisation")
        created.append(f"organisation {org_name!r}")

    projects = results(http("GET", f"{api}/projects/?organisation={org['id']}&page_size=100", token=token)[1])
    project = next((p for p in projects if p.get("name") == project_name
                    and p.get("organisation") in (org["id"], None)), None)
    if project is None:
        project = must(*http("POST", f"{api}/projects/", {"name": project_name, "organisation": org["id"]}, token),
                       "create the project")
        created.append(f"project {project_name!r}")

    envs = results(http("GET", f"{api}/projects/{project['id']}/environments/?page_size=100", token=token)[1])
    env = next((e for e in envs if e.get("name") == env_name), None)
    if env is None:
        env = must(*http("POST", f"{api}/environments/", {"name": env_name, "project": project["id"]}, token),
                   "create the environment")
        created.append(f"environment {env_name!r}")
    key = env["api_key"]

    conns = results(http("GET", f"{api}/environments/{key}/warehouse-connections/", token=token)[1])
    if not conns:
        conn = must(*http("POST", f"{api}/environments/{key}/warehouse-connections/",
                          {"warehouse_type": "postgres", "config": {"source": "flagsmith_database"}}, token),
                    "create the warehouse connection")
        conns = [conn]
        created.append("warehouse connection (postgres / flagsmith_database)")
    conn = conns[0]
    if conn.get("status") != "connected":
        http("POST", f"{api}/environments/{key}/warehouse-connections/{conn['id']}/test-warehouse-connection/",
             token=token)
        conns = results(http("GET", f"{api}/environments/{key}/warehouse-connections/", token=token)[1])
        conn = conns[0]
    if conn.get("status") != "connected":
        raise SetupError(f"warehouse connection is {conn.get('status')!r}, not 'connected': "
                         f"{conn.get('status_detail')}")
    return {"org_id": org["id"], "project_id": project["id"], "env_key": key,
            "warehouse_status": conn["status"], "warehouse_type": conn.get("warehouse_type"),
            "created": created}


# ----------------------------------------------------------------------------- commands
def base_url(env: dict[str, str]) -> str:
    return f"http://127.0.0.1:{env.get('FLAGSMITH_PORT', '8100')}"


def public_url(env: dict[str, str]) -> str:
    scheme = "https" if env.get("DJANGO_CSRF_TRUSTED_ORIGINS", "").startswith("https://") else "http"
    return f"{scheme}://{env.get('FLAGSMITH_DOMAIN', 'localhost:' + env.get('FLAGSMITH_PORT', '8100'))}"


def build_config(args: argparse.Namespace) -> dict[str, str]:
    port = str(args.port)
    domain = args.domain or f"localhost:{port}"
    scheme = "https" if args.https else "http"
    hosts = ["localhost", "127.0.0.1"]
    host_only = domain.split(":")[0]
    if host_only not in hosts:
        hosts.append(host_only)
    config = new_secrets()
    config.update({
        "FLAGSMITH_ADMIN_EMAIL": args.admin_email,
        "FLAGSMITH_IMAGE": args.image,
        "POSTGRES_IMAGE": DEFAULT_POSTGRES,
        "FLAGSMITH_BIND": args.bind,
        "FLAGSMITH_PORT": port,
        "FLAGSMITH_DOMAIN": domain,
        "DJANGO_ALLOWED_HOSTS": ",".join(hosts),
        "DJANGO_CSRF_TRUSTED_ORIGINS": f"{scheme}://{domain}",
        "PREVENT_SIGNUP": "true",
        "ENABLE_TELEMETRY": "false",
    })
    return config


def cmd_up(args: argparse.Namespace) -> int:
    require_docker()
    first_run = not ENV_FILE.exists()
    if first_run:
        if volume_exists():
            raise SetupError(
                f"the data volume {VOLUME} exists but {ENV_FILE} does not. New random secrets would not "
                "match the password Postgres was initialised with, so Flagsmith could not connect.\n"
                "Restore the old .env, or delete the data with: python3 deploy/flagsmith/setup.py destroy")
        write_private(ENV_FILE, render_env(build_config(args)))
        print(f"wrote {ENV_FILE} (mode 600) with freshly generated secrets")
    else:
        os.chmod(ENV_FILE, 0o600)
        print(f"reusing {ENV_FILE}")
        for flag, key in (("port", "FLAGSMITH_PORT"), ("bind", "FLAGSMITH_BIND"), ("domain", "FLAGSMITH_DOMAIN")):
            given = getattr(args, flag)
            if given not in (None, "") and str(given) != read_env().get(key):
                print(f"note: ignoring --{flag} {given}: .env already sets {key}={read_env().get(key)} "
                      "(edit .env, then run `up` again)")
    env = read_env()
    base = base_url(env)
    port = int(env.get("FLAGSMITH_PORT", "8100"))

    if "flagsmith" not in running_services() and port_in_use(port):
        raise SetupError(f"port {port} on 127.0.0.1 is already in use by something else; "
                         f"stop it or set FLAGSMITH_PORT in {ENV_FILE}")
    print("starting the stack (the first run pulls images; migrations take a minute) ...")
    run_compose("up", "-d", timeout=900)
    wait_health(base, args.timeout)
    print("flagsmith is healthy")

    email = env["FLAGSMITH_ADMIN_EMAIL"]
    created_admin = ensure_admin(email, env["FLAGSMITH_ADMIN_PASSWORD"])
    print(("created" if created_admin else "found") + f" the admin {email}")
    token = login(base, email, env["FLAGSMITH_ADMIN_PASSWORD"])

    info = provision(base, token, args.org, args.project, args.environment)
    updates = {"FLAGSMITH_ORG_ID": str(info["org_id"]), "FLAGSMITH_PROJECT_ID": str(info["project_id"]),
               "FLAGSMITH_ENV_KEY": str(info["env_key"])}
    merged = dict(env)
    merged.update(updates)
    if merged != env:
        write_private(ENV_FILE, render_env(merged))
    for item in info["created"]:  # type: ignore[union-attr]
        print(f"created {item}")
    if not info["created"]:
        print("organisation, project, environment and warehouse connection already existed")
    print_summary(merged, str(info["warehouse_status"]))
    return 0


def print_summary(env: dict[str, str], warehouse_status: str | None = None) -> None:
    url = public_url(env)
    port = env.get("FLAGSMITH_PORT", "8100")
    events = f"http://localhost:{port}/api/" if url.startswith("http://localhost") else f"{url}/api/"
    print()
    print(f"Flagsmith        {url}   (UI and API; image {env.get('FLAGSMITH_IMAGE', DEFAULT_IMAGE)})")
    print(f"Admin login      {env.get('FLAGSMITH_ADMIN_EMAIL')}   (password: FLAGSMITH_ADMIN_PASSWORD in "
          f"{shown_env()}; show it with `setup.py credentials`)")
    if warehouse_status:
        print(f"Warehouse        postgres / flagsmith_database: {warehouse_status}")
    print(f"Environment key  {env.get('FLAGSMITH_ENV_KEY')}   (public client-side key: goes in your SDK config)")
    print(f"SDK events URL   {events}   (EventProcessorConfig(events_api_url=...); the SDK appends v1/events)")
    print()
    print("Point Docket at it (the password is loaded from .env, never printed):")
    print('  sh/bash/zsh:  eval "$(python3 deploy/flagsmith/setup.py env)"')
    print("  fish:         python3 deploy/flagsmith/setup.py env --shell fish | source")
    print("  exports:      DOCKET_BASE=" + url + "  DOCKET_EMAIL=" + str(env.get("FLAGSMITH_ADMIN_EMAIL"))
          + "  DOCKET_PASSWORD=<from .env>")
    print("  docket.toml:  [flagsmith]  base = \"" + url + "\"  environment = \"" + str(env.get("FLAGSMITH_ENV_KEY")) + '"')


def need_env() -> dict[str, str]:
    env = read_env()
    if not env:
        raise SetupError(f"{ENV_FILE} does not exist: run `python3 deploy/flagsmith/setup.py` first")
    return env


def cmd_status(args: argparse.Namespace) -> int:
    require_docker()
    env = need_env()
    proc = run_compose("ps", "--all", "--format", "table {{.Service}}\t{{.State}}\t{{.Status}}\t{{.Ports}}")
    print(proc.stdout.rstrip())
    try:
        status, data = http("GET", base_url(env) + "/health", timeout=5)
        print(f"\nhealth: HTTP {status}")
        vstatus, version = http("GET", base_url(env) + "/version/", timeout=5)
        if vstatus == 200 and isinstance(version, dict):
            print(f"version: {version.get('image_tag')} ({str(version.get('ci_commit_sha'))[:12]})")
    except (urllib.error.URLError, OSError) as exc:
        print(f"\nhealth: unreachable ({exc})")
    print_summary(env)
    return 0


def cmd_env(args: argparse.Namespace) -> int:
    env = need_env()
    values = {"DOCKET_BASE": public_url(env) if args.public else base_url(env).replace("127.0.0.1", "localhost"),
              "DOCKET_EMAIL": env["FLAGSMITH_ADMIN_EMAIL"],
              "DOCKET_PASSWORD": env["FLAGSMITH_ADMIN_PASSWORD"],
              "FLAGSMITH_ENV_KEY": env.get("FLAGSMITH_ENV_KEY", "")}
    sys.stdout.write(render_exports(values, args.shell))
    return 0


def cmd_credentials(args: argparse.Namespace) -> int:
    env = need_env()
    print("SECRET: do not paste this into logs, tickets or chat.", file=sys.stderr)
    print(f"url       {public_url(env)}")
    print(f"email     {env['FLAGSMITH_ADMIN_EMAIL']}")
    print(f"password  {env['FLAGSMITH_ADMIN_PASSWORD']}")
    return 0


def cmd_token(args: argparse.Namespace) -> int:
    env = need_env()
    token = login(base_url(env), env["FLAGSMITH_ADMIN_EMAIL"], env["FLAGSMITH_ADMIN_PASSWORD"])
    print("SECRET: this is a full-access API token for the admin. Store it as a CI secret.", file=sys.stderr)
    print(token)
    return 0


def cmd_reset_admin(args: argparse.Namespace) -> int:
    require_docker()
    env = need_env()
    out = run_compose("exec", "-T", "flagsmith", "flagsmith", "shell",
                      input=RESET_SNIPPET.format(email=env["FLAGSMITH_ADMIN_EMAIL"],
                                                 password=env["FLAGSMITH_ADMIN_PASSWORD"]), timeout=180)
    if "DOCKET_ADMIN_PASSWORD_SET" not in out.stdout:
        raise SetupError("could not reset the admin password:\n" + (out.stderr or out.stdout).strip()[-1500:])
    print(f"the password for {env['FLAGSMITH_ADMIN_EMAIL']} now matches FLAGSMITH_ADMIN_PASSWORD in .env")
    return 0


def cmd_backup(args: argparse.Namespace) -> int:
    require_docker()
    need_env()
    BACKUP_DIR.mkdir(mode=0o700, exist_ok=True)
    out = BACKUP_DIR / f"flagsmith-{datetime.now().strftime('%Y%m%d-%H%M%S')}.sql.gz"
    cmd = compose_cmd("exec", "-T", "postgres", "pg_dump", "-U", "flagsmith", "-d", "flagsmith", "--no-owner")
    size = 0
    tail = b""
    fd = os.open(out, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "wb") as raw, gzip.GzipFile(fileobj=raw, mode="wb") as gz:
        proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=compose_env())
        assert proc.stdout is not None
        for chunk in iter(lambda: proc.stdout.read(1 << 16), b""):  # type: ignore[union-attr]
            gz.write(chunk)
            size += len(chunk)
            tail = (tail + chunk)[-200:]
        stderr = proc.stderr.read().decode(errors="replace") if proc.stderr else ""
        code = proc.wait()
    if code != 0 or b"PostgreSQL database dump complete" not in tail:
        out.unlink(missing_ok=True)
        raise SetupError(f"pg_dump failed ({code}) or was truncated:\n{stderr.strip()[-1000:]}")
    print(f"backup written: {out} ({size} bytes of SQL, gzip-compressed, mode 600)")
    print("restore into an empty database with:")
    print(f"  gunzip -c {out} | docker compose -p {PROJECT} -f {COMPOSE_FILE} "
          f"--env-file {ENV_FILE} exec -T postgres psql -U flagsmith -d flagsmith")
    return 0


def cmd_down(args: argparse.Namespace) -> int:
    require_docker()
    run_compose("down", "--remove-orphans", timeout=300)
    print(f"stopped {PROJECT}. Data volume {VOLUME} and {ENV_FILE.name} are kept; "
          "`setup.py` starts it again.")
    return 0


def cmd_destroy(args: argparse.Namespace) -> int:
    require_docker()
    line = "!" * 72
    print(line)
    print(f"  DESTROY {PROJECT}")
    print(line)
    print(f"This PERMANENTLY DELETES the Postgres volume `{VOLUME}`:")
    print("every flag, experiment, metric, identity, event and API token in this Flagsmith,")
    print("and the experiment history Docket reads decisions from. It cannot be undone.")
    print(f"It also deletes {shown_env()} (the secrets that protected that data) unless")
    print("you pass --keep-env. The demo stack on :8000 is not touched.")
    print("Back up first:  python3 deploy/flagsmith/setup.py backup")
    print()
    if args.yes_delete_everything:
        print("--yes-delete-everything given: skipping the prompt.")
    else:
        if not sys.stdin.isatty():
            raise SetupError("refusing to destroy without a terminal to confirm on; "
                             "pass --yes-delete-everything to do it non-interactively")
        answer = input(f"Type the project name ({PROJECT}) to delete everything: ").strip()
        if answer != PROJECT:
            print("not confirmed; nothing was deleted.")
            return 1
    run_compose("down", "-v", "--remove-orphans", timeout=300)
    if volume_exists():
        raise SetupError(f"docker compose down -v finished but {VOLUME} still exists")
    if not args.keep_env and ENV_FILE.exists():
        ENV_FILE.unlink()
        print(f"deleted {ENV_FILE}")
    print(f"destroyed {PROJECT}: containers and volume {VOLUME} are gone.")
    return 0


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="setup.py", description="Docket's own self-hosted Flagsmith (compose project "
        f"`{PROJECT}`).", formatter_class=argparse.RawDescriptionHelpFormatter, epilog=__doc__)
    sub = parser.add_subparsers(dest="command")

    up = sub.add_parser("up", help="generate secrets, start, create the admin and the project (default)")
    up.add_argument("--port", type=int, default=8100, help="host port for Flagsmith (default 8100)")
    up.add_argument("--bind", default="127.0.0.1", help="host address to bind (default 127.0.0.1; "
                    "use 0.0.0.0 only behind TLS)")
    up.add_argument("--domain", default=None, help="public host[:port] if not localhost (default localhost:PORT)")
    up.add_argument("--https", action="store_true", help="the public URL is https (TLS ends at your proxy)")
    up.add_argument("--image", default=DEFAULT_IMAGE, help="Flagsmith image to run")
    up.add_argument("--admin-email", default="admin@docket.local")
    up.add_argument("--org", default="Docket")
    up.add_argument("--project", default="Docket")
    up.add_argument("--environment", default="Production")
    up.add_argument("--timeout", type=int, default=300, help="seconds to wait for /health")
    up.set_defaults(func=cmd_up)

    sub.add_parser("status", help="containers, health, version and the environment key").set_defaults(func=cmd_status)

    env = sub.add_parser("env", help="print DOCKET_* exports to source (includes the password; pipe it)")
    env.add_argument("--shell", choices=("sh", "fish", "dotenv"), default="sh")
    env.add_argument("--public", action="store_true", help="use the configured public URL, not localhost")
    env.set_defaults(func=cmd_env)

    sub.add_parser("credentials", help="print the admin email and password (a secret)").set_defaults(
        func=cmd_credentials)
    sub.add_parser("token", help="print an API token for CI (a secret)").set_defaults(func=cmd_token)
    sub.add_parser("reset-admin", help="set the admin password in the database to the one in .env").set_defaults(
        func=cmd_reset_admin)
    sub.add_parser("backup", help="pg_dump into deploy/flagsmith/backups/").set_defaults(func=cmd_backup)
    sub.add_parser("down", help="stop the stack, keep data").set_defaults(func=cmd_down)
    destroy = sub.add_parser("destroy", help="delete the stack AND its data (asks for confirmation)")
    destroy.add_argument("--yes-delete-everything", action="store_true",
                         help="skip the prompt (for automation)")
    destroy.add_argument("--keep-env", action="store_true", help="keep .env after deleting the data")
    destroy.set_defaults(func=cmd_destroy)
    return parser


def main(argv: list[str] | None = None) -> int:
    argv = list(sys.argv[1:] if argv is None else argv)
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(line_buffering=True)  # progress shows up in logs and pipes
    if not argv or (argv[0].startswith("-") and argv[0] not in ("-h", "--help")):
        argv = ["up"] + argv
    parser = build_parser()
    args = parser.parse_args(argv)
    try:
        return int(args.func(args))
    except SetupError as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 1
    except subprocess.TimeoutExpired as exc:
        print(f"error: timed out running {' '.join(map(str, exc.cmd))[:200]}", file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        print("interrupted", file=sys.stderr)
        return 130


if __name__ == "__main__":
    raise SystemExit(main())
