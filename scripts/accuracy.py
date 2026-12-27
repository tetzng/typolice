"""Score verified corrections and generated fixtures separately. Never log source text."""

import argparse
from collections import defaultdict
from contextlib import contextmanager
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

import corpus


ROOT = Path(__file__).resolve().parents[1]
BASELINE = ROOT / "testdata/evaluation/baseline.jsonl"
PROFILES = {
    "prose": [],
    "near": ["-near-spelling"],
    "policy": ["-near-spelling", "-developer"],
    "configured": ["-near-spelling", "-developer"],
    "technical": ["-near-spelling", "-developer"],
}


@contextmanager
def checking(stage):
    try:
        yield
    except corpus.CorpusError as error:
        sys.exit(str(error))
    except (OSError, ValueError, TypeError, LookupError, AttributeError, OverflowError,
            RuntimeError, subprocess.SubprocessError):
        sys.exit(f"Accuracy {stage} failed")


def technical_terms():
    with (ROOT / "testdata/evaluation/technical.json").open(encoding="utf-8") as config:
        terms = json.load(config)["jaUsage"]
    if not isinstance(terms, dict) or not terms or "サーバー" in terms:
        raise ValueError
    return terms


def pair(row, before, after, configured, markdown_code, terms=None):
    start, old, new = row["span"]
    label = {"start": start, "end": start + old,
             "typo": before.encode()[start:start + old].decode(),
             "preferred": after.encode()[start:start + new].decode()}
    policy = {"category": row["category"]}
    if configured:
        usage = dict(terms or {})
        if row["repo"].lower() == "mdn/translated-content":
            usage["サーバー"] = ["サーバ"]
        if usage:
            policy["jaUsage"] = usage
        if row["category"] == "code_comment_or_example" and not markdown_code:
            policy["format"] = "line-comments"
    return [
        {**policy, "id": row["id"] + "-before", "text": before, "expected": [label]},
        {**policy, "id": row["id"] + "-after", "text": after, "expected": []},
    ]


def generated(split):
    path = ROOT / f"testdata/prose/{split}.json"
    examples = []
    for row in json.loads(path.read_text(encoding="utf-8")):
        if not re.fullmatch("[A-Za-z0-9_.-]+", row["id"]):
            raise ValueError
        labels = [{"start": hit["range"][0], "end": hit["range"][1],
                   "typo": hit["typo"], "preferred": hit["preferred"]} for hit in row["expected"]]
        # Match TestProseExamples, which uses CheckDocument for both fixture formats.
        examples.append({"id": row["id"], "category": "generated", "text": row["text"],
                         "expected": labels})
    return examples


def counts(tp, fp, fn):
    if any(type(n) is not int or n < 0 for n in (tp, fp, fn)):
        raise ValueError
    return tp, fp, fn


def score(scorer, profile, examples):
    data = "".join(json.dumps(ex) + "\n" for ex in examples)
    process = subprocess.run([scorer, "-details", *PROFILES[profile]], input=data.encode(),
                             capture_output=True, check=True, timeout=90)
    results = json.loads(process.stdout)["examples"]
    if (not examples or not isinstance(results, dict) or len(results) != len(examples)
            or results.keys() != {ex["id"] for ex in examples}):
        raise ValueError
    scores = {key: counts(**value) for key, value in results.items()}
    for ex in examples:
        tp, _, fn = scores[ex["id"]]
        if tp + fn != len(ex["expected"]):
            raise ValueError
    return scores


def ratio(n, d):
    return f"{n / d:.2%}" if d else "n/a"


def summary(name, group, values, docs, pairs):
    tp, fp, fn = map(sum, zip(*values))
    print(f"| {name} | {group} | {len(values)} | {docs} | {pairs} | {tp + fn} | {tp + fp} | "
          f"{tp} | {fp} | {fn} | {ratio(tp, tp + fp)} | {ratio(tp, tp + fn)} |")


def evaluate(scorer, markdown_code):
    splits = defaultdict(list)
    terms = technical_terms()
    for item in corpus.load():
        splits[item[0]["split"]].append(item)
    if markdown_code:
        print("Configured and technical profiles use Markdown for code examples.\n")
    print("| Dataset/split/profile | Group | Examples | Docs | Pairs | Labels | Predictions | "
          "TP | FP | FN | Precision | Recall |")
    print("|" + "---|" * 12)
    results = {}
    for split, items in splits.items():
        for profile in PROFILES:
            name = f"real/{split}/{profile}"
            examples = []
            groups = defaultdict(list)
            for row, before, after in items:
                examples.extend(pair(row, before, after, profile in ("policy", "configured", "technical"),
                                     markdown_code or profile == "policy",
                                     terms if profile == "technical" else None))
                for group in ("all", row["category"], row["kind"]):
                    groups[group].append(row)
            scores = score(scorer, profile, examples)
            for group, rows in groups.items():
                values = [scores[r["id"] + suffix] for r in rows for suffix in ("-before", "-after")]
                pairs, docs, _ = corpus.counts(rows)
                summary(name, group, values, docs, pairs)
            results.update({f"{name}/{key}": v for key, v in scores.items()})
    for split in ("tuning", "held-out"):
        with checking("fixtures"):
            examples = generated(split)
        for profile in ("prose", "near", "configured"):
            name = f"generated/{split}/{profile}"
            scores = score(scorer, profile, examples)
            summary(name, "all", scores.values(), len(examples), "-")
            results.update({f"{name}/{key}": v for key, v in scores.items()})
    print()
    return results


def compare(results, baseline):
    previous = {}
    for line in baseline.read_text(encoding="utf-8").splitlines():
        key, tp, fp, fn = json.loads(line)
        if key in previous:
            raise ValueError
        previous[key] = counts(tp, fp, fn)
    if previous.keys() != results.keys():
        sys.exit("Accuracy baseline and measured IDs differ")
    failed = False
    print("Changes from baseline (TP, FP, FN)")
    for key, current in sorted(results.items()):
        old = previous[key]
        if current != old:
            regression = current[0] < old[0] or current[1] > old[1] or current[2] > old[2]
            failed |= regression
            print(f"- {'Regression' if regression else 'Improvement'} `{key}` {old} -> {current}")
    if previous == results:
        print("- No changes")
    if failed:
        sys.exit("Accuracy regression")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--scorer", type=Path, help="use a prebuilt internal/evaluate binary")
    parser.add_argument("--markdown-code", action="store_true", help="keep code examples in Markdown")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--baseline", type=Path, default=BASELINE)
    mode.add_argument("--write-baseline", type=Path, metavar="PATH")
    mode.add_argument("--report-only", action="store_true")
    args = parser.parse_args()
    with checking("scorer"), tempfile.TemporaryDirectory() as directory:
        scorer = args.scorer or Path(directory) / "evaluate"
        if not args.scorer:
            with checking("scorer build"):
                subprocess.run(["go", "build", "-mod=readonly", "-o", scorer, "./internal/evaluate"],
                               cwd=ROOT, check=True, capture_output=True)
        results = evaluate(scorer.resolve(), args.markdown_code)
    with checking("baseline"):
        if args.write_baseline:
            lines = (json.dumps([k, *v], separators=(",", ":")) + "\n" for k, v in sorted(results.items()))
            args.write_baseline.write_text("".join(lines), encoding="utf-8")
        elif not args.report_only:
            compare(results, args.baseline)


if __name__ == "__main__":
    main()
