# Docket on your own Flagsmith

How to run real experiments through a self-hosted Flagsmith and let Docket audit, gate and ship them.

Everything here was run, not read off a page: Flagsmith **2.294.0** (free self-hosted image),
the Flagsmith Python SDK **6.7.0**, Docket **0.1.0**. The command output quoted below was captured by
`demo/groundtruth.py` into `demo/groundtruth-runs/<run>/REPORT.md`. Whatever was **not** run is
labelled *not verified*. What the run found in Docket itself, and the fixes, are in section 9.

## 1. What you need

- Docker with Compose v2 and Python 3.9+ to run Flagsmith (`deploy/flagsmith/setup.py` is stdlib-only).
- Python 3.11+ for Docket (stdlib-only too): `pip install "git+https://github.com/LangerSword/docket"`.
- The Flagsmith SDK in **your app** (`flagsmith==6.7.0` was used here), never in Docket.

## 2. Start a persistent Flagsmith

```sh
python3 deploy/flagsmith/setup.py
```

It generates every secret randomly into `deploy/flagsmith/.env` (mode 0600, gitignored, never
printed), starts Postgres + the API on `127.0.0.1:8100` + the task processor, creates the first admin,
an organisation, a project, an environment and the Postgres warehouse connection, then prints:

`setup.py status` prints the same: the containers, their health, the Flagsmith version and the environment key.

Load the Docket variables without printing the password (bash/zsh, then fish):

```sh
eval "$(python3 deploy/flagsmith/setup.py env)"
python3 deploy/flagsmith/setup.py env --shell fish | source
```

Re-running `setup.py` changes nothing; `down` stops it, `backup` dumps the database, `destroy` deletes
everything after you type the project name. Details and production notes: `deploy/flagsmith/README.md`.

**Using a Flagsmith you already run instead?** It needs: experimentation switched on
(`GET <base>/version/` must say `"experimentation_enabled": true`; this one also says
`"is_saas": false, "is_enterprise": false`, so no paid plan was involved), the task processor running
(`TASK_RUN_METHOD=TASK_PROCESSOR` plus a `run-task-processor` container), a
`WAREHOUSE_CREDENTIALS_SECRET`, and a Postgres warehouse connection on the environment (section 4).

## 3. Point your app's SDK at it

> **The pitfall.** The SDK's default events endpoint is Flagsmith Cloud
> (`https://events.api.flagsmith.com/`, read from the SDK source). An app that only sets `api_url` sends
> a self-hosted environment's exposures and conversions to Cloud, and your experiment stays empty
> while the dashboard looks healthy. Set the events URL explicitly. The SDK appends `v1/events`, so it
> must end in `/api/`.

```python
from flagsmith import Flagsmith
from flagsmith.analytics import EventProcessorConfig

flagsmith = Flagsmith(
    environment_key=ENV_KEY,                       # the public key setup.py printed
    api_url="http://localhost:8100/api/v1",
    enable_events=True,
    event_processor_config=EventProcessorConfig(
        events_api_url="http://localhost:8100/api/",   # NOT the default; the SDK adds v1/events
        max_buffer_items=2000,
        flush_interval_seconds=1.0,
    ),
)

flags = flagsmith.get_identity_flags(identifier=user_id)   # the SDK buckets the user
flag = flags.get_flag("checkout_cta")
variant = flag.variant or "control"                        # control comes back as "control"
flagsmith.track_exposure_event(feature_name="checkout_cta", identifier=user_id, value=variant)
# ... later, with the SAME identifier:
flagsmith.track_event("purchase_completed", identifier=user_id, value=1)
flagsmith.flush_events()      # and flagsmith.close() on shutdown, or buffered events are lost
```

Rules that every failure below comes from (all of them are `docket audit` checks):

1. `get_identity_flags` does **not** send an exposure (read from the SDK). You call
   `track_exposure_event` with the variant **key**.
2. A variation without a key is served with `flag.variant = None` (observed). The snippet above then
   records those users as `control`, and the treatment arm never appears. Key every variation.
3. The conversion event name is case-sensitive and must equal the metric's `definition.event`; the
   identifier must equal the exposure's.
4. Start the experiment before sending traffic (the harness waits 3 s after the start).
5. SDK 6.7.0 also has `get_experiment_flag()`, which records the exposure itself. *Not verified here.*

With the same recipe `demo/groundtruth.py` pushed 60,000 synthetic users through the SDK (8 threads,
one unique identifier per user per experiment) and Flagsmith recorded exactly the exposures and
conversions that were sent, every time (the "reconciled" column of the report).

## 4. Create the warehouse connection, metrics and experiment

Everything is the REST API (`demo/groundtruth.py` does exactly this). The UI shows the same objects;
this guide does not describe UI clicks, because none were verified. Get a token with
`python3 deploy/flagsmith/setup.py token` (`/api/v1/auth/login/` returns the same token each time).

```sh
BASE=http://localhost:8100; ENV=<environment key>; PID=<project id>
TOKEN=$(python3 deploy/flagsmith/setup.py token 2>/dev/null)
post() { curl -fsS -X POST "$BASE/api/v1$1" -H "Authorization: Token $TOKEN" -H 'Content-Type: application/json' -d "$2"; }

# once per environment: events stay in Flagsmith's own Postgres
post /environments/$ENV/warehouse-connections/ '{"warehouse_type":"postgres","config":{"source":"flagsmith_database"}}'

# a multivariate feature; control is the feature's own value, only treatments are variations
post /projects/$PID/features/ '{"name":"checkout_cta","type":"MULTIVARIATE","initial_value":"control","default_enabled":true}'
post /projects/$PID/features/$FID/mv-options/ \
  '{"feature":'$FID',"type":"unicode","string_value":"bold-cta-v2","key":"bold_cta","default_percentage_allocation":50}'

# metrics: the event name the app sends is the metric's definition
post /environments/$ENV/experiment-metrics/ '{"name":"purchase_completed","description":"","aggregation":"occurrence","direction":"up","definition":{"version":1,"event":"purchase_completed"}}'
post /environments/$ENV/experiment-metrics/ '{"name":"refund_requested","description":"","aggregation":"occurrence","direction":"down","definition":{"version":1,"event":"refund_requested"}}'

# the experiment: first metric = primary, the rest are guardrails; 50% of identities get the variation
post /environments/$ENV/experiments/ '{"feature":'$FID',"name":"Checkout CTA","hypothesis":"...",
  "metrics":[{"metric":"'$PURCHASE_ID'","expected_direction":"increase"},{"metric":"'$REFUND_ID'","expected_direction":"not_increase"}],
  "experiment_rollout":{"enabled":true,"rollout_percentage":100,
    "feature_state_value":{"value":"control","type":"string"},
    "multivariate_feature_state_values":[{"multivariate_feature_option":'$OPTION_ID',"percentage_allocation":50}]}}'
post /environments/$ENV/experiments/$XID/start/ ''
```

Results are computed asynchronously. After your traffic:

```sh
post /environments/$ENV/experiments/$XID/results/refresh/ ''     # 202
curl -s "$BASE/api/v1/environments/$ENV/experiments/$XID/results/" -H "Authorization: Token $TOKEN"
# {"results": null} until the payload exists; then results.payload.metrics[], results.as_of
```

In this setup the payload was readable about half a second after the refresh request (the table in the
report has the per-experiment time). Flagsmith allows one refresh per five minutes per experiment
(`429` otherwise, per Docket's README; the harness never needed a second one).
**Docket never refreshes**: `docket gate` reads the stored snapshot, and says `unreachable` (exit 3) until
one exists.

A metric where lower is better (errors, latency) is `"direction":"down"` with
`"expected_direction":"decrease"` on the experiment *and* `expected_direction = "decrease"` in
`docket.toml`. See known issue 4 before relying on that.

## 5. Write `docket.toml`

This is the file the harness generates for each experiment (every generated file loads in Docket,
`tests/test_groundtruth_and_deploy.py`):

```toml
[flagsmith]
base = "http://localhost:8100"
environment = "<environment key>"

[experiment]
id = 42
dashboard = "http://localhost:8100"
project = 1                       # only for the deep link in `docket report`

[rule]
n_min = 50                        # identities per arm before a result exists
c_min = 5                         # conversions per arm
win_threshold = 0.95
expected_direction = "increase"   # "decrease" for a lower-is-better primary
weights = { control = 50, bold_cta = 50 }     # control + your variation KEYS
guardrails = [
  { metric_id = 2, name = "refund_requested", expected_direction = "not_increase", tolerance = 0.0 },
]
```

Credentials come from the environment, never the file: `DOCKET_TOKEN`, or `DOCKET_EMAIL` +
`DOCKET_PASSWORD` (both paths were exercised). A guardrail is only enforced if it is declared here by
**metric id**: adding a metric to the experiment in Flagsmith is not enough.

## 6. Audit, gate, ship

```sh
docket audit --events-url http://localhost:8100/api/     # the URL your SDK was given
docket gate                                              # exit 0 only for `winner`
docket ship --confirm --sign --record record.json        # only runs on `winner`
docket verify record.json                                # needs $DOCKET_SIGNING_KEY
docket release check                                     # with docket.release.toml: a whole docket
```

A clean experiment, as printed by the real run:

Real output of `docket audit` on a clean experiment is in `demo/groundtruth-runs/<run>/REPORT.md` under "lift: audit".

And `docket gate` on it: `DECISION: WINNER (exit 0)`, with the lift, the 95% interval and the chance to win (same file, "lift: gate").

The failures the ground-truth run planted, and what Docket printed:

A lift that regresses refunds is refused: `DECISION: GUARDRAIL (exit 2)`, "guardrail metric refund_requested moved the wrong way" (same file, "guardrail: gate").

A variation without a key is an audit BLOCK on `variant keys`, with the fix (same file, "keyless: audit").

Exposures lost from one arm are an audit BLOCK on `sample ratio` and the gate says `broken` (same file, "srm").

`docket release check` over an A/A, a real lift and a guardrail case is `BLOCKED (exit 2)`, and `release ship` then refuses without touching Flagsmith (same file, "Release docket and refusals").

A wrong `--events-url` fails the audit, with the fix:

`docket audit --events-url https://events.api.flagsmith.com/` BLOCKs on `events url` with "point the SDK's events URL at <your instance>/api/".

Exit codes are the contract: gate `0` winner, `1` collecting/inconclusive, `2` broken/losing/guardrail,
`3` unreachable; audit `2` on any BLOCK; release `0` cleared, `1` not ready, `2` blocked, `3` unreachable.

## 7. The GitHub Action

```yaml
name: Release gate
on: pull_request
permissions: { contents: read, pull-requests: write }
jobs:
  docket:
    runs-on: ubuntu-latest        # must be able to reach your Flagsmith, see below
    steps:
      - uses: actions/checkout@v4
      - uses: LangerSword/docket/action@v1
        with:
          base: ${{ secrets.FLAGSMITH_BASE }}
          token: ${{ secrets.FLAGSMITH_TOKEN }}       # python3 deploy/flagsmith/setup.py token
          env: ${{ vars.FLAGSMITH_ENV_KEY }}
          experiment: "42"
          events-url: ${{ secrets.FLAGSMITH_EVENTS_URL }}   # e.g. https://flags.example.com/api/
```

- It runs `docket audit` and `docket gate` (never `ship`), fails the job on anything but `winner`, and
  comments the result on the pull request. Guardrails and weights come from the `docket.toml` committed
  in your repository (`config:` defaults to `docket.toml`); without it the gate has no guardrails.
- **Reachability.** A GitHub-hosted runner cannot reach `localhost:8100`. `base` must be a URL the
  runner can open: a self-hosted runner next to Flagsmith, or Flagsmith behind HTTPS. Neither was set up
  here, so *the action itself was not run on GitHub*.
- What was verified: `demo/replay_action.sh` replays the action's shell steps (audit, gate, the comment
  body) on this machine against the real stack, and the package installs with `pip` from a clean copy:

(`demo/replay_action.sh`, if present in your checkout; the output was not kept.)

## 8. Flagsmith Cloud and other limits

Only what was observed or what Docket's README already says:

- **Self-hosted free image, observed:** experimentation works with `EXPERIMENTATION_ENABLED=true`;
  `POST .../create-change-request/` answers **405** (no approval workflow: that is why `docket ship`
  and its signed record exist); a second project in the same organisation was refused (**403**), so one
  organisation + one project is the shape here; there is no email provider, so password reset by mail is
  unavailable (`setup.py reset-admin` replaces it).
- **Docket's README adds:** scheduled changes are paid-only.
- **Flagsmith Cloud / hosted: not tested.** I never ran Docket against Cloud. Which plans include
  experiments, whether the REST endpoints Docket calls (`experiments`, `results`,
  `warehouse-connections/.../events`) exist there, and what the event or API limits are, is for Flagsmith
  to say. Check their pricing and docs before assuming this guide applies.

## 9. What the real run found, and what Docket does now

Docket 0.1.0 against Flagsmith 2.294.0. The ground-truth run found four bugs in Docket; each is fixed, covered by a
test in `tests/test_groundtruth_and_deploy.py`, and was re-checked on the live stack.

1. **`docket ship` did not roll the winner out to SDK clients.** The experiment's rollout is a system segment
   override that outranks the environment's default feature state, survives `complete`, can no longer be edited
   once completed (`400`) and cannot be deleted (`409`). `ship` wrote only the default state, so REST reported
   "completed, 100%" while fresh SDK identities stayed on the 50/50 split. **Fixed:** `ship` (and `release ship`)
   first PATCHes `/environments/$ENV/experiments/$XID/rollout/` to the winner at 100%, then completes. Live check
   (`demo/verify_real_ship.py --ship`): fresh users served before `{control: 46, bold-cta-v2: 54}`, after
   `{bold-cta-v2: 100}`, signed record verified, experiment `completed`.
2. **`gate`/`audit`/`report`/`release check` crashed** (`AttributeError`) on `"inference": {"<arm>": null}`.
   **Fixed:** a missing inference is a state (`collecting`, or the audit's BLOCK on a misspelled metric).
3. **The primary metric was position 0 of `results.payload.metrics`,** an order Flagsmith leaves to Postgres.
   **Fixed:** Docket uses the experiment's declared primary (its first metric); `[rule] primary_metric_id`
   overrides it.
4. **A lower-is-better primary with a real improvement was reported `losing`.** Flagsmith's `chance_to_win` is
   already direction-aware; Docket inverted it again. **Fixed:** it is used as given. Live: a -41% error-rate
   improvement is now `winner`.

Older experiments shipped with the old `ship` stay on the split: a completed experiment's rollout cannot be edited
(known issue 1 above, `400`), so a feature that was shipped before the fix needs a new experiment or a change in
Flagsmith's own UI.

Re-check any time: `~/gt-venv/bin/python demo/groundtruth.py --no-ship`.

## 10. Troubleshooting

| you see | cause | fix |
|---|---|---|
| experiment stays empty, dashboard looks healthy | SDK events go to Flagsmith Cloud | `events_api_url=<base>/api/`; `docket audit --events-url` blocks a Cloud URL |
| audit BLOCK `variant keys` | a variation has no key; the SDK serves it `variant=None` | set a key on every variation |
| audit BLOCK `metric events` | the metric's event name is not in the warehouse (typo, case) | fix the name in the metric or in the app |
| audit BLOCK `sample ratio` | one arm loses exposures (identity, redirects, dropped events) | find the lost arm; do not act on the result |
| gate `unreachable` (3) | no results snapshot yet | `POST .../results/refresh/`, then gate again |
| gate `collecting` (1) | below 50 identities / 5 conversions per arm | keep collecting (but see known issue 2) |
| gate `inconclusive` (1) with `no inference for any treatment` | the treatment arm has no exposures at all | usually a keyless variation: run the audit |
| `ship` says SHIPPED but users still see the old split | the experiment was shipped by Docket before the rollout fix (section 9) | start a new experiment; a completed rollout cannot be edited |
