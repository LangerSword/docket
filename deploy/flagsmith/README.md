# Docket's own self-hosted Flagsmith

A persistent Flagsmith for running real experiments through Docket. It is a separate
compose project (`docket-flagsmith`) from the throwaway demo stack: port **8100**, its own
Postgres volume, its own secrets. Nothing here is a demo credential.

```sh
python3 deploy/flagsmith/setup.py        # needs Docker with Compose, Python 3.9+, nothing else
```

The first run:

1. generates a random Postgres password, Django secret key, warehouse-credentials secret and
   first-admin password, and writes them to `deploy/flagsmith/.env` (mode 0600, gitignored,
   never printed);
2. starts Postgres, the API (`127.0.0.1:8100`) and the task processor, and waits for `/health`;
3. creates the first admin (the code goes to the container through stdin, so the password is
   never in `ps`, shell history or `docker inspect`);
4. creates the organisation, project and environment through the REST API and the Postgres
   warehouse connection (`source: flagsmith_database`) that experiments need;
5. prints the environment key, the SDK events URL and the `DOCKET_*` variables.

Running it again changes nothing: it reuses `.env`, the running stack, the admin and everything
it finds by name.

## Commands

| command | what it does |
|---|---|
| `setup.py` / `setup.py up` | generate secrets once, start, provision (idempotent) |
| `setup.py status` | containers, health, version, environment key |
| `setup.py env [--shell sh\|fish\|dotenv]` | `DOCKET_*` exports, to **source** (it contains the password): `eval "$(python3 deploy/flagsmith/setup.py env)"` or, in fish, `python3 deploy/flagsmith/setup.py env --shell fish \| source` |
| `setup.py credentials` | print the admin login (the one command that shows the password) |
| `setup.py token` | print an API token for CI (`... token \| gh secret set FLAGSMITH_TOKEN`) |
| `setup.py reset-admin` | make the database password match `.env` again |
| `setup.py backup` | `pg_dump` into `deploy/flagsmith/backups/` (0600) and print the restore command |
| `setup.py down` | stop; data, `.env` and the volume stay |
| `setup.py destroy` | **delete the volume and `.env`**; asks you to type the project name. `--yes-delete-everything` skips the prompt for automation, `--keep-env` keeps `.env` |

`up` takes `--port`, `--bind`, `--domain`, `--https`, `--admin-email`, `--org`, `--project`,
`--environment`. They only matter on the first run (they are written into `.env`).

## Settings that differ from the demo stack

- Image pinned to `2.294.0` (set `FLAGSMITH_IMAGE` in `.env`; upgrade by changing it and running
  `setup.py`; migrations run on every `up`). Postgres is `postgres:15-alpine`.
- Bound to loopback. To serve other machines put TLS in front (a reverse proxy; not included),
  then `--domain flags.example.com --https` on the first run, or edit `FLAGSMITH_DOMAIN`,
  `DJANGO_ALLOWED_HOSTS` and `DJANGO_CSRF_TRUSTED_ORIGINS` in `.env` and run `setup.py` again.
- `DJANGO_ALLOWED_HOSTS` is a list, not `*`. Public sign-up is off (`PREVENT_SIGNUP=true`);
  telemetry is off (`ENABLE_TELEMETRY=false`). Log files rotate at 3 x 10 MB.
- A missing secret stops `docker compose`; the compose file has no default for any of them.
- If `.env` is lost but the volume exists, `setup.py` refuses to invent new secrets that Postgres
  would reject. Restore `.env`, or `destroy`.

## Pointing an app at it

The Flagsmith SDK defaults to Flagsmith **Cloud** for events. Pointed there, a self-hosted
environment's exposures and conversions go nowhere and the experiment stays empty. Set the events
URL explicitly; the SDK appends `v1/events`, so it must end in `/api/`:

```python
Flagsmith(environment_key=KEY, api_url="http://localhost:8100/api/v1", enable_events=True,
          event_processor_config=EventProcessorConfig(events_api_url="http://localhost:8100/api/"))
```

`docket audit --events-url <that url>` fails when it is wrong. Full guide: `docs/real-flagsmith.md`.
Running real experiments through it and checking Docket's verdicts: `demo/groundtruth.py`.

## Limits

This is a single-node Compose deployment: one Postgres, no replicas, no TLS, no email provider
(password reset by email will not work: use `setup.py reset-admin`). It is for experiments you can
afford to back up and rebuild, not a high-availability service. The free image has no change
requests or approvals.
