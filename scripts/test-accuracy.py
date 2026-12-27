"""Exercise accuracy checks on synthetic data without fetching any documents."""

from contextlib import redirect_stderr, redirect_stdout
from io import StringIO
import json
import runpy
import subprocess
import unittest
from unittest.mock import Mock, patch

import accuracy


ROW = {"id": "demo", "category": "readme", "kind": "omission", "split": "development",
       "repo": "mdn/translated-content", "path": "doc", "pr": "1", "span": [4, 9, 12]}
PAIR = ROW, "例 サーバ private", "例 サーバー private"
FIXTURE = {"id": "generated", "text": "private", "expected": []}


class AccuracyTest(unittest.TestCase):
    def assert_failure(self, message, *args):
        output = StringIO()
        with (patch("sys.argv", ["accuracy.py", *args]), redirect_stdout(output),
              redirect_stderr(output), self.assertRaises(SystemExit) as failure):
            runpy.run_path(accuracy.__file__, run_name="__main__")
        self.assertEqual(str(failure.exception), message)
        self.assertNotIn("private", output.getvalue())

    def test_failures_before_the_first_table(self):
        build = subprocess.CalledProcessError(1, ["private"], stderr=b"::error::private")
        with patch.object(accuracy.subprocess, "run", side_effect=build):
            self.assert_failure("Accuracy scorer build failed")
        scorer = ("--scorer", "private")
        with patch.object(accuracy.corpus, "sources", side_effect=ValueError("::error::private")):
            self.assert_failure("Corpus manifest failed", *scorer)
        source = {**ROW, "parent": "a", "commit": "b", "before": 1, "after": 1, "hashes": ["a", "b"]}
        with patch.object(accuracy.corpus, "sources", return_value=[source]):
            with (patch.object(accuracy.corpus, "HTTPSConnection", side_effect=TimeoutError("private")),
                  patch("time.sleep")):
                self.assert_failure("Corpus transfer failed (timeout, attempt 4) following timeout, timeout, timeout "
                                    "at manifest line 1 (before)",
                                    *scorer)
            with patch.object(accuracy.corpus, "fetch", return_value=b"private"):
                self.assert_failure("Corpus row verification failed", *scorer)

    def test_scorer_fixtures_and_baseline_failures(self):
        scorer = ("--scorer", "private")
        with (patch.object(accuracy.corpus, "load", return_value=[PAIR]) as load,
              patch.object(accuracy.subprocess, "run") as run,
              patch.object(accuracy.Path, "read_text", return_value="::error::private") as read):
            run.return_value.stdout = b"::error::private"
            self.assert_failure("Accuracy scorer failed", *scorer)
            load.return_value = []
            self.assert_failure("Accuracy fixtures failed", *scorer)
            read.side_effect = [json.dumps([FIXTURE]), json.dumps([FIXTURE]), "::error::private"]
            run.return_value.stdout = b'{"examples": {"generated": {"tp":0, "fp":0, "fn":0}}}'
            self.assert_failure("Accuracy baseline failed", *scorer)

    def test_byte_ranges_controls_and_policy_scope(self):
        before, after = accuracy.pair(*PAIR, True, False)
        self.assertEqual(before["expected"], [{"start": 4, "end": 13, "typo": "サーバ", "preferred": "サーバー"}])
        self.assertEqual(after["expected"], [])
        self.assertNotEqual(before["id"], after["id"])
        for ex in (before, after):
            self.assertEqual(ex["jaUsage"], {"サーバー": ["サーバ"]})
            self.assertNotIn("format", ex)
        for ex in accuracy.pair(*PAIR, False, False):
            self.assertNotIn("jaUsage", ex)
        code = {**ROW, "category": "code_comment_or_example", "repo": "owner/example"}
        for configured, markdown in ((True, False), (False, False), (True, True)):
            for ex in accuracy.pair(code, *PAIR[1:], configured, markdown):
                self.assertNotIn("jaUsage", ex)
                self.assertEqual(ex.get("format"), "line-comments" if configured and not markdown else None)

    def test_technical_profile_augments_only_the_selected_policy(self):
        terms = accuracy.technical_terms()
        self.assertIn("デバック", terms["デバッグ"])
        for repo in ("mdn/translated-content", "owner/book"):
            row = {**ROW, "repo": repo}
            for ex in accuracy.pair(row, *PAIR[1:], True, False, terms):
                self.assertIn("デバッグ", ex["jaUsage"])
                self.assertEqual("サーバー" in ex["jaUsage"], repo == ROW["repo"])
        self.assertNotIn("サーバー", terms)

    def test_summary_keeps_sources_and_profiles_separate(self):
        def scorer(args, input, **kwargs):
            examples = [json.loads(line) for line in input.splitlines()]
            if "jaUsage" in examples[0]:
                self.assertIn("-near-spelling", args)
                self.assertIn("-developer", args)
            scores = {}
            for ex in examples:
                hit = int("-developer" in args and "jaUsage" in ex and bool(ex["expected"]))
                fp = int("-near-spelling" in args and ex["id"] == "generated")
                scores[ex["id"]] = {"tp": hit, "fp": fp, "fn": len(ex["expected"]) - hit}
            return Mock(stdout=json.dumps({"examples": scores}))

        output = StringIO()
        other = {**ROW, "id": "other", "kind": "spacing"}
        with (patch.object(accuracy.corpus, "load", return_value=[PAIR, (other, *PAIR[1:])]),
              patch.object(accuracy.Path, "read_text", return_value=json.dumps([FIXTURE])),
              patch.object(accuracy.subprocess, "run", side_effect=scorer), redirect_stdout(output)):
            results = accuracy.evaluate("scorer", False)
        self.assertEqual(len(results), 26)
        self.assertEqual(results["real/development/technical/demo-before"], (1, 0, 0))
        self.assertFalse(any(k.startswith("generated/") and "/technical/" in k for k in results))
        self.assertEqual(results["generated/tuning/near/generated"], (0, 1, 0))
        self.assertEqual(results["real/development/near/demo-before"], (0, 0, 1))
        self.assertIn("| real/development/configured | all | 4 | 1 | 2 | 2 | 2 | 2 | 0 | 0 | 100.00% | 100.00% |",
                      output.getvalue())
        self.assertIn("| real/development/prose | omission | 2 | 1 | 1 | 1 | 0 | 0 | 0 | 1 | n/a | 0.00% |",
                      output.getvalue())
        self.assertIn("| generated/held-out/prose | all | 1 | 1 | - | 0 | 0 | 0 | 0 | 0 | n/a | n/a |",
                      output.getvalue())
        self.assertNotIn("private", output.getvalue())

    def test_invalid_scorer_output(self):
        for result in ({}, {"other": {}}, {"generated": {"tp": 1, "fp": 0, "fn": 0}},
                       {"generated": {"tp": 0, "fp": -1, "fn": 0}}):
            with patch.object(accuracy.subprocess, "run") as run:
                run.return_value.stdout = json.dumps({"examples": result})
                with self.assertRaises(ValueError):
                    accuracy.score("scorer", "prose", [FIXTURE])

    def test_regressions_cannot_be_offset_by_improvements(self):
        baseline = Mock()
        baseline.read_text.return_value = '["a",0,2,2]\n["b",1,0,0]\n'
        improved = {"a": (2, 0, 0), "b": (1, 0, 0)}
        output = StringIO()
        with redirect_stdout(output):
            accuracy.compare(improved, baseline)
            for score in ((0, 0, 0), (1, 1, 0), (1, 0, 1)):
                with self.assertRaises(SystemExit):
                    accuracy.compare({**improved, "b": score}, baseline)
            with self.assertRaises(SystemExit):
                accuracy.compare({"a": (0, 2, 2), "c": (1, 0, 0)}, baseline)
        self.assertIn("Regression `b`", output.getvalue())
        self.assertIn("Improvement `a`", output.getvalue())


if __name__ == "__main__":
    unittest.main()
