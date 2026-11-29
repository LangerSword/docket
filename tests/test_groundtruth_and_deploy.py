"""Hermetic tests for demo/groundtruth.py and deploy/flagsmith/setup.py.

No Docker, no network, no Flagsmith SDK. The last class holds executable repros of Docket bugs that
the ground-truth harness found against a real self-hosted Flagsmith 2.294.0. They are marked
``expectedFailure``: the suite stays green today, and once a bug is fixed the test reports an
"unexpected success", which is the cue to delete the decorator.
"""
from __future__ import annotations

import argparse
import contextlib
import importlib.util
import io
import re
import stat
import sys
import tempfile
import tomllib
import unittest
from pathlib import Path
from unittest import mock

from docket import cli
from docket.client import Flagsmith
from docket.release import load_release
from docket.rules import RuleConfig, State, decide

ROOT = Path(__file__).resolve().parent.parent


def _load(name: str, path: Path):
    spec = importlib.util.spec_from_file_location(name, path)
    assert spec is not None and spec.loader is not None, path
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module  # dataclasses with postponed annotations look the module up here
    spec.loader.exec_module(module)
    return module


gt = _load("docket_groundtruth", ROOT / "demo" / "groundtruth.py")
stack = _load("docket_flagsmith_setup", ROOT / "deploy" / "flagsmith" / "setup.py")


def scenarios() -> dict:
    return {s.key: s for s in gt.default_scenarios(gt.parse_args([]))}


class MaskerTest(unittest.TestCase):
    def test_masks_longest_first_and_ignores_short_strings(self):
        mask = gt.Masker()
        for secret in ("abcdef", "abcdefghij", "abc"):
            mask.add(secret)
        self.assertEqual(mask("x abcdefghij y abcdef z abc"), "x *** y *** z abc")


class ScenarioDesignTest(unittest.TestCase):
    def setUp(self):
        self.s = scenarios()

    def test_keys_unique_and_exactly_one_reserved_winner(self):
        keys = [s.key for s in gt.default_scenarios(gt.parse_args([]))]
        self.assertEqual(len(keys), len(set(keys)))
        self.assertEqual([k for k, s in self.s.items() if s.reserved], ["winner2"])

    def test_aa_arms_are_identical_and_may_never_win(self):
        aa = self.s["aa"]
        self.assertEqual(aa.conv["control"], aa.conv["treat"])
        self.assertEqual(aa.second["control"], aa.second["treat"])
        self.assertIn("winner", aa.expect.gate_not)

    def test_lift_is_a_real_effect_with_at_least_2500_users_per_arm(self):
        lift = self.s["lift"]
        self.assertGreaterEqual(lift.users // 2, 2500)
        self.assertGreater(lift.conv["treat"], lift.conv["control"])
        self.assertEqual(lift.second["treat"], lift.second["control"])
        self.assertNotEqual(lift.treat_key, lift.treat_value)  # ship must write the value, not the key
        self.assertEqual(lift.expect.gate, ("winner",))

    def test_reserved_winner_has_the_recipe_of_the_shipped_one(self):
        lift, spare = self.s["lift"], self.s["winner2"]
        for field in ("users", "conv", "second", "treat_key", "treat_value", "metric_event", "guardrail"):
            self.assertEqual(getattr(lift, field), getattr(spare, field), field)
        self.assertNotEqual(lift.key, spare.key)
        self.assertFalse(lift.reserved)

    def test_guardrail_scenario_lifts_purchases_but_regresses_refunds(self):
        g = self.s["guardrail"]
        self.assertGreater(g.conv["treat"], g.conv["control"])
        self.assertGreater(g.second["treat"], 3 * g.second["control"])
        self.assertEqual(g.expect.gate, ("guardrail",))

    def test_the_two_miswired_scenarios_plant_exactly_their_fault(self):
        keyless, typo = self.s["keyless"], self.s["typo"]
        self.assertIsNone(keyless.treat_key)
        self.assertNotEqual(typo.metric_event, typo.send_event)
        self.assertLess(typo.send_event.find(typo.metric_event), 1)  # the typo is a prefix of the real event
        self.assertFalse(typo.guardrail)  # the misspelled metric is the only metric
        for sc in (keyless, typo):
            self.assertIn("winner", sc.expect.gate_not)
            self.assertTrue(sc.expect.audit_block and sc.expect.fix_text)

    def test_metric_order_scenarios_depend_on_creation_order(self):
        order = [event for event, _, _ in gt.METRICS]
        self.assertLess(order.index(gt.REFUND), order.index(gt.CHECKOUT))
        self.assertLess(order.index(gt.PURCHASE), order.index(gt.CHECKOUT))
        self.assertTrue(self.s["order"].second_lower_id and self.s["hidden"].second_lower_id)
        self.assertFalse(self.s["hidden"].declare_guardrail)
        self.assertEqual(self.s["hidden"].second_event, gt.PURCHASE)

    def test_lower_is_better_scenario_improves_the_metric(self):
        down = self.s["down"]
        self.assertEqual((down.metric_direction, down.expected_direction), ("down", "decrease"))
        self.assertLess(down.conv["treat"], down.conv["control"])

    def test_unique_identifier_per_user_per_scenario(self):
        ids = {f"gt-run-{k}-{i:06d}" for k in ("aa", "lift") for i in range(3)}
        self.assertEqual(len(ids), 6)


class ParseAndJudgeTest(unittest.TestCase):
    AUDIT = (
        "[PASS  ] warehouse: postgres connection is connected\n"
        "[BLOCK ] variant keys: 1 variation(s) have no key: ['treatment']\n"
        "         fix: set a key on every variation, or it records no exposures\n"
        "BLOCKED: 1 block, 0 warn, 1 pass\n")

    def test_parse_audit(self):
        checks = gt.parse_audit(self.AUDIT)
        self.assertEqual([c["status"] for c in checks], ["pass", "block"])
        self.assertEqual(checks[1]["name"], "variant keys")
        self.assertTrue(checks[1]["fix"].startswith("set a key on every variation"))

    def fresh(self, key, **rt):
        sc = scenarios()[key]
        sc.rt.update(rt)
        return sc

    def test_winner_expected_and_given(self):
        sc = self.fresh("lift", gate_state="winner", audit_exit=0, audit_checks=[])
        self.assertEqual(gt.judge(sc), (True, []))

    def test_a_winner_in_the_aa_is_a_failure(self):
        ok, problems = gt.judge(self.fresh("aa", gate_state="winner", audit_exit=0, audit_checks=[]))
        self.assertFalse(ok)
        self.assertIn("must never happen", problems[0])

    def test_expected_winner_that_is_inconclusive_fails(self):
        ok, _ = gt.judge(self.fresh("lift", gate_state="inconclusive", audit_exit=0, audit_checks=[]))
        self.assertFalse(ok)

    def test_audit_block_must_carry_the_fix_text(self):
        good = gt.parse_audit(ParseAndJudgeTest.AUDIT)
        self.assertTrue(gt.judge(self.fresh("keyless", gate_state="inconclusive", audit_exit=2,
                                            audit_checks=good))[0])
        bad = [dict(c, fix="") for c in good]
        ok, problems = gt.judge(self.fresh("keyless", gate_state="inconclusive", audit_exit=2, audit_checks=bad))
        self.assertFalse(ok)
        self.assertIn("fix text", problems[0])

    def test_a_crash_is_a_failure_even_when_the_audit_looked_fine(self):
        sc = self.fresh("tiny", gate_state=None, audit_exit=1, audit_checks=[],
                        crashes=[{"command": "tiny: gate", "exception": "AttributeError: boom"}])
        ok, problems = gt.judge(sc)
        self.assertFalse(ok)
        self.assertIn("DOCKET CRASHED", problems[0])

    def test_deciding_on_the_wrong_metric_is_named(self):
        sc = self.fresh("order", gate_state="winner", audit_exit=0, audit_checks=[],
                        primary_mismatch={"declared_primary_metric_id": 4, "flagsmith_row_sums": {"control": 1.0},
                                          "docket_arm_totals": {"control": 2.0}, "payload_order": [2, 4],
                                          "declared_order": [4, 2]})
        ok, problems = gt.judge(sc)
        self.assertFalse(ok)
        self.assertIn("wrong metric", problems[0])

    def test_crash_detection_reads_the_last_traceback_line(self):
        cmd = gt.Cmd("x", "docket gate", 1, 0.1, "", "Traceback (most recent call last):\n  File x\nValueError: nope\n")
        self.assertEqual(gt.crash_of(cmd), "ValueError: nope")
        self.assertIsNone(gt.crash_of(gt.Cmd("x", "docket gate", 1, 0.1, "DECISION: INCONCLUSIVE", "")))


class ReconcileTest(unittest.TestCase):
    def test_reconcile_looks_metrics_up_by_id_not_by_position(self):
        sc = scenarios()["order"]
        ctx = gt.Ctx(gt.parse_args([]))
        ctx.metric_ids = {gt.CHECKOUT: 4, gt.REFUND: 2}
        # Flagsmith listed the refund metric (id 2) first, although the primary was declared first.
        sc.rt["payload"] = {"metrics": [
            {"metric_id": 2, "variants": {"control": {"n": 10, "sum": 1.0}, "treatment": {"n": 12, "sum": 2.0}}},
            {"metric_id": 4, "variants": {"control": {"n": 10, "sum": 3.0}, "treatment": {"n": 12, "sum": 5.0}}}]}
        sc.rt["traffic"] = {"recorded": {"control": {"n": 10, "primary": 3, "second": 1},
                                         "treatment": {"n": 12, "primary": 5, "second": 2}}}
        result = gt.reconcile(ctx, sc)
        self.assertTrue(result["all_match"], result)
        self.assertEqual(result["payload_metric_order"], [2, 4])

    def test_typo_scenario_expects_zero_events_on_the_misspelled_metric(self):
        sc = scenarios()["typo"]
        ctx = gt.Ctx(gt.parse_args([]))
        ctx.metric_ids = {gt.TYPO_PURCHASE: 3}
        sc.rt["payload"] = {"metrics": [{"metric_id": 3, "variants": {
            "control": {"n": 5, "sum": 0.0}, "treatment": {"n": 5, "sum": 0.0}}}]}
        sc.rt["traffic"] = {"recorded": {"control": {"n": 5, "primary": 2, "second": 0},
                                         "treatment": {"n": 5, "primary": 1, "second": 0}}}
        self.assertTrue(gt.reconcile(ctx, sc)["all_match"])

    def test_check_primary_flags_a_gate_that_used_another_metric(self):
        sc = scenarios()["order"]
        sc.rt["declared_metric_order"] = [4, 2]
        sc.rt["payload_metric_order"] = [2, 4]
        sc.rt["payload"] = {"metrics": [
            {"metric_id": 2, "variants": {"control": {"n": 10, "sum": 1.0}}},
            {"metric_id": 4, "variants": {"control": {"n": 10, "sum": 9.0}}}]}
        sc.rt["gate_json"] = {"arms": {"control": {"n": 10, "total": 1.0}}}  # Docket decided on metric 2
        gt.check_primary(None, sc)
        self.assertEqual(sc.rt["primary_mismatch"]["declared_primary_metric_id"], 4)
        sc.rt.pop("primary_mismatch")
        sc.rt["gate_json"] = {"arms": {"control": {"n": 10, "total": 9.0}}}
        gt.check_primary(None, sc)
        self.assertNotIn("primary_mismatch", sc.rt)


class ConfigFilesTest(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.ctx = gt.Ctx(gt.parse_args(["--out", self._tmp.name]))
        self.ctx.env_key, self.ctx.project_id = "EnvKey123", 1
        self.ctx.metric_ids = {gt.PURCHASE: 1, gt.REFUND: 2, gt.TYPO_PURCHASE: 3, gt.CHECKOUT: 4, gt.ERROR: 5}

    def test_every_scenario_toml_loads_in_docket(self):
        for key, sc in scenarios().items():
            sc.rt["experiment_id"] = 7
            raw, cfg = cli.load_config(gt.write_toml(self.ctx, sc))
            self.assertEqual(raw["experiment"]["id"], 7, key)
            self.assertEqual(cfg.weights, {"control": 50.0, sc.weight_key: 50.0}, key)
            self.assertEqual(cfg.expected_direction, sc.expected_direction, key)
            declared = sc.guardrail and sc.declare_guardrail
            self.assertEqual(len(cfg.guardrails), 1 if declared else 0, key)

    def test_release_toml_loads_as_a_docket(self):
        trio = [scenarios()[k] for k in ("aa", "lift", "guardrail")]
        for i, sc in enumerate(trio):
            sc.rt["experiment_id"] = 10 + i
        path = gt.write_release_toml(self.ctx, "rel", trio, "release.toml")
        raw = tomllib.loads(path.read_text())
        release = load_release(raw, RuleConfig())
        self.assertEqual([c.id for c in release.cases], [10, 11, 12])
        self.assertEqual(release.cases[1].config.weights, {"control": 50.0, "bold_cta": 50.0})

    def test_sdk_split_helpers(self):
        self.assertTrue(gt.serves_only({"variant='bold_cta' value='x' enabled=True reason='SPLIT'": 5},
                                       "bold_cta", "x"))
        self.assertFalse(gt.serves_only({"variant='bold_cta' value='x' enabled=True reason='a'": 3,
                                         "variant='control' value='control' enabled=True reason='b'": 2},
                                        "bold_cta", "x"))


class DeploySetupTest(unittest.TestCase):
    def test_secrets_are_random_and_long(self):
        a, b = stack.new_secrets(), stack.new_secrets()
        self.assertEqual(set(a), set(stack.SECRET_KEYS))
        for key in a:
            self.assertNotEqual(a[key], b[key])
            self.assertGreaterEqual(len(a[key]), 32, key)

    def test_env_round_trip_and_no_demo_secret(self):
        args = stack.build_parser().parse_args(["up", "--port", "8191"])
        config = stack.build_config(args)
        text = stack.render_env(config)
        parsed = stack.parse_env(text)
        for key, value in config.items():
            self.assertEqual(parsed[key], value, key)
        self.assertEqual(parsed["DJANGO_CSRF_TRUSTED_ORIGINS"], "http://localhost:8191")
        self.assertEqual(parsed["PREVENT_SIGNUP"], "true")
        self.assertNotIn("docket-demo-only", text)
        self.assertIn("localhost", parsed["DJANGO_ALLOWED_HOSTS"].split(","))
        self.assertNotIn("*", parsed["DJANGO_ALLOWED_HOSTS"])

    def test_https_domain_goes_into_the_allowed_hosts_and_the_csrf_origin(self):
        args = stack.build_parser().parse_args(["up", "--domain", "flags.example.com", "--https"])
        config = stack.build_config(args)
        self.assertIn("flags.example.com", config["DJANGO_ALLOWED_HOSTS"].split(","))
        self.assertEqual(config["DJANGO_CSRF_TRUSTED_ORIGINS"], "https://flags.example.com")

    def test_unsafe_values_are_refused_not_escaped(self):
        for bad in ("has space", 'quo"te', "dollar$sign", "hash#tag", "new\nline"):
            with self.assertRaises(stack.SetupError):
                stack.check_value("K", bad)

    def test_private_files_are_owner_only_and_atomic(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / ".env"
            stack.write_private(path, "A=1\n")
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
            path.chmod(0o644)
            stack.write_private(path, "A=2\n")
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
            self.assertEqual(path.read_text(), "A=2\n")
            self.assertEqual([p.name for p in Path(tmp).iterdir()], [".env"])

    def test_shell_exports_quote_for_sh_and_fish(self):
        values = {"A": "it's here", "B": "plain"}
        self.assertEqual(stack.render_exports(values, "sh"), "export A='it'\"'\"'s here'\nexport B=plain\n")
        self.assertEqual(stack.render_exports(values, "fish"), "set -gx A 'it\\'s here'\nset -gx B 'plain'\n")
        self.assertEqual(stack.render_exports(values, "dotenv"), "A=it's here\nB=plain\n")

    def test_compose_file_has_no_secret_defaults(self):
        text = (ROOT / "deploy" / "flagsmith" / "docker-compose.yml").read_text()
        for var in ("POSTGRES_PASSWORD", "DJANGO_SECRET_KEY", "WAREHOUSE_CREDENTIALS_SECRET"):
            self.assertIn("${" + var + ":?", text, var)
            self.assertNotIn("${" + var + ":-", text, var)
        self.assertIsNone(re.search(r"(PASSWORD|SECRET)[A-Z_]*:\s+[A-Za-z0-9]", text))
        self.assertNotIn("demo-only", text)
        self.assertNotIn("8000:8000", text)
        self.assertIn("name: docket-flagsmith", text)

    def test_env_file_is_gitignored(self):
        lines = (ROOT / "deploy" / "flagsmith" / ".gitignore").read_text().split()
        self.assertIn(".env", lines)
        self.assertIn("backups/", lines)

    def test_destroy_refuses_without_a_terminal_and_without_the_flag(self):
        stdin = mock.MagicMock()
        stdin.isatty.return_value = False
        with mock.patch.object(stack, "require_docker"), \
                mock.patch.object(stack, "run_compose", side_effect=AssertionError("must not run")), \
                mock.patch.object(sys, "stdin", stdin), \
                contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()) as err:
            self.assertEqual(stack.main(["destroy"]), 1)
        self.assertIn("refusing to destroy", err.getvalue())

    def test_no_arguments_means_up(self):
        with mock.patch.object(stack, "cmd_up", return_value=0) as up:
            self.assertEqual(stack.main([]), 0)
            self.assertEqual(stack.main(["--port", "8191"]), 0)
        self.assertEqual(up.call_count, 2)


# ---------------------------------------------------------------------------------------------
# Executable repros of Docket bugs found by demo/groundtruth.py on Flagsmith 2.294.0.
# ---------------------------------------------------------------------------------------------
def _payload(metrics: list) -> dict:
    return {"results": {"as_of": "2026-11-29T00:00:00Z", "is_final": False,
                        "payload": {"metrics": metrics, "srm_p_value": None}}}


def _row(metric_id: int, control: tuple, treatment: tuple, inference, key: str = "red") -> dict:
    return {"metric_id": metric_id, "inference": {key: inference},
            "variants": {"control": {"n": control[0], "sum": control[1]}, key: {"n": treatment[0], "sum": treatment[1]}}}


class DocketFindingsTest(unittest.TestCase):
    def test_null_inference_is_a_state_not_a_crash(self):
        """Flagsmith returns `"inference": {"<arm>": null}` below its floors or with zero control conversions.
        decide() dies with AttributeError, so gate, audit, report and release check all crash instead of
        saying COLLECTING (or, for a misspelled metric, letting the audit print its BLOCK)."""
        p = _payload([_row(1, (36, 7.0), (34, 4.0), None)])
        self.assertEqual(decide(p, RuleConfig()).state, State.COLLECTING)

    def test_the_primary_metric_is_the_declared_one_not_results_position_zero(self):
        """Flagsmith builds metrics[] from an unordered queryset: the order is whatever Postgres returns
        (by metric id in one run, by insertion in the next). Metric 3 is declared primary and shows nothing;
        metric 2 (a secondary, lower id) is listed first and soars. Docket calls the release on metric 2."""
        class Client:
            def experiment(self, env, experiment_id):
                return {"metrics": [{"id": 10, "metric": 3}, {"id": 11, "metric": 2}],
                        "feature": {"id": 1, "multivariate_options": [{"id": 9, "key": "red", "string_value": "red"}]},
                        "experiment_rollout": {}}

            def results(self, env, experiment_id):
                return _payload([
                    _row(2, (3000, 60.0), (3000, 300.0),
                         {"lift": 4.0, "ci_low": 2.9, "ci_high": 5.4, "chance_to_win": 1.0}),
                    _row(3, (3000, 300.0), (3000, 301.0),
                         {"lift": 0.003, "ci_low": -0.15, "ci_high": 0.16, "chance_to_win": 0.51})])

        cfg = RuleConfig(weights={"control": 50.0, "red": 50.0})
        self.assertNotEqual(cli.decide_with_client(Client(), "env", 1, cfg).state, State.WINNER)

    def test_a_real_improvement_on_a_lower_is_better_primary_is_a_winner(self):
        """For a metric with direction `down`, Flagsmith's chance_to_win is already 'chance the treatment is
        BETTER' (0.9999 here, lift -40%). Docket flips it again for expected_direction=decrease, reads 0.0001
        and answers LOSING for a clear win."""
        p = _payload([_row(5, (3000, 300.0), (3000, 180.0),
                           {"lift": -0.4, "ci_low": -0.5, "ci_high": -0.3, "chance_to_win": 0.9999})])
        self.assertEqual(decide(p, RuleConfig(expected_direction="decrease")).state, State.WINNER)

    def test_ship_moves_the_experiment_rollout_before_it_completes_the_experiment(self):
        """On Flagsmith 2.294.0 the experiment's rollout is a system segment override that outranks the
        environment default feature state, survives `complete`, cannot be edited afterwards (400) and
        cannot be deleted (409). Writing only the default state leaves every identity on the experiment's
        50/50 split. The rollout has to be PATCHed to the winner at 100% first."""
        calls: list[tuple] = []
        state = {"id": 77, "multivariate_feature_state_values": [
            {"id": 5, "multivariate_feature_option": 9, "percentage_allocation": 0.0}]}

        class Recorder(Flagsmith):
            def _call(self, method, path, body=None, headers=None, retries=2):
                calls.append((method, path, body))
                if method == "GET" and path.endswith("/experiments/1/"):
                    return {"status": "running", "feature": {"id": 5, "multivariate_options": [
                        {"id": 9, "key": "red", "string_value": "red-v2"}]}}
                if method == "GET" and "/results/" in path:
                    return _payload([_row(1, (3000, 300.0), (3000, 450.0), {
                        "lift": 0.5, "ci_low": 0.3, "ci_high": 0.7, "chance_to_win": 0.9999})])
                if method == "GET" and "/featurestates/?feature=" in path:
                    return {"results": [state]}
                if method == "GET" and path.endswith("/featurestates/77/"):
                    return state
                return {}

        recorder = Recorder(base="http://flagsmith.invalid", token="t")
        with tempfile.TemporaryDirectory() as tmp, \
                mock.patch.object(cli, "make_client", return_value=recorder), \
                contextlib.redirect_stdout(io.StringIO()):
            args = argparse.Namespace(env="env", experiment=1, confirm=True, sign=False, ledger=None, json=False,
                                      record=str(Path(tmp) / "record.json"), base=None, token=None)
            cfg = RuleConfig(weights={"control": 50.0, "red": 50.0})
            self.assertEqual(cli.cmd_ship(args, cfg), 0)
        paths = [(m, p) for m, p, _ in calls]
        patch = next((i for i, (m, p) in enumerate(paths) if m == "PATCH" and p.endswith("/experiments/1/rollout/")), None)
        complete = next(i for i, (m, p) in enumerate(paths) if m == "POST" and p.endswith("/experiments/1/complete/"))
        self.assertIsNotNone(patch, "no PATCH of the experiment rollout")
        self.assertLess(patch, complete)
        body = calls[patch][2]
        self.assertIn({"multivariate_feature_option": 9, "percentage_allocation": 100},
                      body["multivariate_feature_state_values"])
        self.assertEqual(body["feature_state_value"], {"value": "red-v2", "type": "string"})


if __name__ == "__main__":
    unittest.main()
