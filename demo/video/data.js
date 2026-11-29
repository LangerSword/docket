window.DATA = {
 "captures": {
  "gate_guardrail": {
   "cmd": "docket gate",
   "exit": 2,
   "out": "DECISION: GUARDRAIL  (exit 2)\n  leading variant: treatment\n  - treatment: lift +75.4%, 95% interval [+52.7%, +98.1%], chance to win 100.0%\n  - guardrail metric refund_requested moved the wrong way: [+216.9%, +451.9%] vs tolerance 0.0%\n  as of: 2026-11-29T11:11:40.060902Z"
  },
  "gate_aa": {
   "cmd": "docket gate",
   "exit": 1,
   "out": "DECISION: INCONCLUSIVE  (exit 1)\n  leading variant: treatment\n  - treatment: lift +10.6%, 95% interval [-6.3%, +27.4%], chance to win 89.0%\n  - interval still crosses zero; not enough traffic to call it\n  rough extra identities needed on the leader: ~4686\n  as of: 2026-11-29T11:11:37.505580Z"
  },
  "gate_lift": {
   "cmd": "docket gate",
   "exit": 0,
   "out": "DECISION: WINNER  (exit 0)\n  leading variant: bold_cta\n  - bold_cta: lift +51.0%, 95% interval [+31.0%, +71.0%], chance to win 100.0%\n  as of: 2026-11-29T16:52:40.526378Z"
  },
  "gate_losing": {
   "cmd": "docket gate",
   "exit": 2,
   "out": "DECISION: LOSING  (exit 2)\n  leading variant: treatment\n  - treatment: lift -38.9%, 95% interval [-49.6%, -28.3%], chance to win 0.0%\n  - treatment is losing; do not ship\n  as of: 2026-11-29T11:11:41.831830Z"
  },
  "gate_srm": {
   "cmd": "docket gate",
   "exit": 2,
   "out": "DECISION: BROKEN  (exit 2)\n  - sample ratio mismatch, p=2.54e-38: the split broke, results are not trustworthy\n  as of: 2026-11-29T11:11:42.352001Z"
  },
  "audit_keyless": {
   "cmd": "docket audit --events-url http://localhost:8100/api/",
   "exit": 2,
   "out": "[PASS  ] warehouse: postgres connection is connected\n[PASS  ] experiment: experiment is running\n[PASS  ] rollout: rollout at 100.0%\n[BLOCK ] variant keys: 1 variation(s) have no key: ['treatment']\n         fix: set a key on every variation, or it records no exposures\n[PASS  ] control variant: control is the feature's own value 'control'\n[PASS  ] allocation: variations 50%, control 50%\n[PASS  ] metric events: purchase_completed, refund_requested arrived in the warehouse\n[PASS  ] events url: events url 'http://localhost:8100/api/' targets your instance\n[WARN  ] results: results are 341 min old (refresh is throttled to 1/5 min)\n         fix: refresh results\n[PASS  ] traffic both arms: exposures per arm: {'control': 1200}\n[PASS  ] conversions: conversions recorded on every arm with enough traffic\n[WARN  ] sample ratio: split weights unknown, SRM not computable\n         fix: put configured weights in docket.toml\nBLOCKED: 1 block, 2 warn, 9 pass"
  },
  "audit_typo": {
   "cmd": "docket audit --events-url http://localhost:8100/api/",
   "exit": 2,
   "out": "[PASS  ] warehouse: postgres connection is connected\n[PASS  ] experiment: experiment is running\n[PASS  ] rollout: rollout at 100.0%\n[PASS  ] variant keys: 1 variation(s), all keyed\n[PASS  ] control variant: control is the feature's own value 'control'\n[PASS  ] allocation: variations 50%, control 50%\n[BLOCK ] metric events: never arrived: ['purchase_complete']; known: ['$flag_exposure', 'purchase_completed', 'refund_requested', 'checkout_error', 'checkout_completed']\n         fix: fix the event name (case-sensitive) or the call site that should send it\n[PASS  ] events url: events url 'http://localhost:8100/api/' targets your instance\n[WARN  ] results: results are 341 min old (refresh is throttled to 1/5 min)\n         fix: refresh results\n[PASS  ] traffic both arms: exposures per arm: {'control': 603, 'treatment': 597}\n[WARN  ] conversions: no conversions on ['control', 'treatment'] despite n >= 50\n         fix: the conversion event is not firing or uses a different identifier\n[PASS  ] sample ratio: chi-square p=0.862 against configured split\nBLOCKED: 1 block, 2 warn, 9 pass"
  },
  "audit_cloud": {
   "cmd": "docket audit --events-url https://events.api.flagsmith.com/",
   "exit": 2,
   "out": "[PASS  ] warehouse: postgres connection is connected\n[PASS  ] experiment: experiment is running\n[PASS  ] rollout: rollout at 100.0%\n[PASS  ] variant keys: 1 variation(s), all keyed\n[PASS  ] control variant: control is the feature's own value 'control'\n[PASS  ] allocation: variations 50%, control 50%\n[PASS  ] metric events: purchase_completed, refund_requested arrived in the warehouse\n[BLOCK ] events url: events url 'https://events.api.flagsmith.com/' points at Flagsmith Cloud; self-hosted events never arrive\n         fix: point the SDK's events URL at <your instance>/api/\n[PASS  ] results: results as of 0 min ago\n[PASS  ] traffic both arms: exposures per arm: {'control': 3021, 'bold_cta': 2979}\n[PASS  ] conversions: conversions recorded on every arm with enough traffic\n[PASS  ] sample ratio: chi-square p=0.588 against configured split\nBLOCKED: 1 block, 0 warn, 11 pass"
  },
  "audit_clean": {
   "cmd": "docket audit --events-url http://localhost:8100/api/",
   "exit": 0,
   "out": "[PASS  ] warehouse: postgres connection is connected\n[PASS  ] experiment: experiment is running\n[PASS  ] rollout: rollout at 100.0%\n[PASS  ] variant keys: 1 variation(s), all keyed\n[PASS  ] control variant: control is the feature's own value 'control'\n[PASS  ] allocation: variations 50%, control 50%\n[PASS  ] metric events: purchase_completed, refund_requested arrived in the warehouse\n[PASS  ] events url: events url 'http://localhost:8100/api/' targets your instance\n[PASS  ] results: results as of 0 min ago\n[PASS  ] traffic both arms: exposures per arm: {'control': 3021, 'bold_cta': 2979}\n[PASS  ] conversions: conversions recorded on every arm with enough traffic\n[PASS  ] sample ratio: chi-square p=0.588 against configured split\nPASS: 0 block, 0 warn, 12 pass"
  },
  "release_check": {
   "cmd": "docket release check",
   "exit": 2,
   "out": "RELEASE: BLOCKED  (exit 2)  gt-20261129-110020\n  experiment 39 (A/A): inconclusive, leading treatment\n    - treatment: lift +10.6%, 95% interval [-6.3%, +27.4%], chance to win 89.0%\n    - interval still crosses zero; not enough traffic to call it\n  experiment 40 (A/B real lift): winner, leading bold_cta\n    - bold_cta: lift +50.8%, 95% interval [+29.9%, +71.8%], chance to win 100.0%\n    - audit blocks: experiment\n  experiment 42 (Lift with refund regression): guardrail, leading treatment\n    - treatment: lift +75.4%, 95% interval [+52.7%, +98.1%], chance to win 100.0%\n    - guardrail metric refund_requested moved the wrong way: [+216.9%, +451.9%] vs tolerance 0.0%"
  },
  "release_ship_refused": {
   "cmd": "docket release ship --confirm",
   "exit": 2,
   "out": "RELEASE: BLOCKED  (exit 2)  gt-20261129-110020\n  experiment 39 (A/A): inconclusive, leading treatment\n    - treatment: lift +10.6%, 95% interval [-6.3%, +27.4%], chance to win 89.0%\n    - interval still crosses zero; not enough traffic to call it\n  experiment 40 (A/B real lift): winner, leading bold_cta\n    - bold_cta: lift +50.8%, 95% interval [+29.9%, +71.8%], chance to win 100.0%\n    - audit blocks: experiment\n  experiment 42 (Lift with refund regression): guardrail, leading treatment\n    - treatment: lift +75.4%, 95% interval [+52.7%, +98.1%], chance to win 100.0%\n    - guardrail metric refund_requested moved the wrong way: [+216.9%, +451.9%] vs tolerance 0.0%\nREFUSING TO RELEASE: the docket is not CLEARED"
  },
  "verify_ok": {
   "cmd": "docket verify record.json",
   "exit": 0,
   "out": "DECISION RECORD: VALID\n  valid hmac-sha256 signature, key cdb7d5289502\n  state winner (exit 0), experiment 41\n  mutation feature 41 -> bold_cta at 100%"
  },
  "verify_tampered": {
   "cmd": "docket verify tampered.json",
   "exit": 2,
   "out": "DECISION RECORD: INVALID\n  signature does not match the record; it was edited after signing"
  }
 },
 "dash": {
  "refund_control": 2.1,
  "refund_treat": 8.9,
  "refund_x": 4.3,
  "lift": "+75.4%",
  "chance": "100.0%",
  "refund_lo": "+216.9%",
  "refund_hi": "+451.9%"
 },
 "results_row": {
  "metric_id": 1,
  "inference": {
   "treatment": {
    "lift": 0.7540620685360664,
    "ci_low": 0.5270889834505632,
    "ci_high": 0.9810351536215696,
    "chance_to_win": 0.9999999999627971
   }
  }
 },
 "before": {
  "control": 102,
  "bold-cta-v2": 98
 },
 "after": {
  "bold-cta-v2": 200
 },
 "users": 200,
 "containers": [
  {
   "name": "docket-flagsmith-flagsmith-1",
   "status": "Up 7 hours (healthy)",
   "image": "docker.flagsmith.com/flagsmith/flagsmith:2.294.0"
  },
  {
   "name": "docket-flagsmith-flagsmith-task-processor-1",
   "status": "Up 7 hours (healthy)",
   "image": "docker.flagsmith.com/flagsmith/flagsmith:2.294.0"
  },
  {
   "name": "docket-flagsmith-postgres-1",
   "status": "Up 7 hours (healthy)",
   "image": "postgres:15-alpine"
  }
 ],
 "flagsmith_version": {
  "ci_commit_sha": "f5927db133c29fbb896056b0e076d52838e62e80",
  "image_tag": "2.294.0",
  "has_email_provider": false,
  "experimentation_enabled": true,
  "is_enterprise": false,
  "is_saas": false,
  "self_hosted_data": {
   "has_users": true,
   "has_logins": true
  },
  "package_versions": {
   ".": "2.294.0"
  }
 },
 "install": {
  "cmd": "curl -fsSL .../install.sh | sh -s -- --components cli,tui,desktop",
  "out": "docket 0.1.0 for linux/amd64, into ~/.local/bin\ncomponents: cli,tui,desktop\n  verified docket_0.1.0.pyz\n  verified docket-tui_0.1.0_linux_amd64.tar.gz\n  verified docket-desktop_0.1.0_linux_amd64.tar.gz\ninstalled:\n  ~/.local/bin/docket   docket 0.1.0\n  ~/.local/bin/docket-tui   docket-tui 0.1.0\n  ~/.local/bin/docket-desktop   docket-desktop 0.1.0"
 },
 "version": "0.1.0"
};
