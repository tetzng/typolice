"""Exercise accuracy checks on synthetic data without fetching any documents."""

from contextlib import redirect_stdout
from io import StringIO
import json
import unittest
from unittest.mock import Mock, patch

import accuracy


ROW = {"id": "demo", "category": "readme", "kind": "omission", "split": "development",
       "repo": "mdn/translated-content", "path": "doc", "pr": "1", "span": [4, 9, 12]}
PAIR = ROW, "例 サーバ private", "例 サーバー private"
FIXTURE = {"id": "generated", "text": "private", "expected": []}


class AccuracyTest(unittest.TestCase):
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
        self.assertEqual(len(results), 22)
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
