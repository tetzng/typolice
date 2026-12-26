"""Reconstruct historical corrections in memory, without logging source text."""

from concurrent.futures import ThreadPoolExecutor
from contextlib import closing
from hashlib import sha256
from http.client import HTTPSConnection, HTTPException
import json
from pathlib import Path
import re
import sys
from urllib.parse import quote, urlsplit


MANIFEST = Path(__file__).resolve().parents[1] / "testdata/evaluation/sources.jsonl"
HOST = "raw.githubusercontent.com"
MAX_BYTES = 256 * 1024
# Pairs, documents, and pull requests per split.
EXPECTED = {"development": (56, 49, 47), "evaluation": (35, 30, 28)}


def counts(rows):
    return (len(rows), len({(r["repo"].lower(), r["path"]) for r in rows}),
            len({(r["repo"].lower(), r["pr"]) for r in rows}))


def metadata(fields):
    row = dict(fields)
    required = {"id", "category", "kind", "split", "repo", "path", "pr", "approval",
                "license", "parent", "commit", "before", "after", "span", "hashes"}
    if (len(row) != len(fields) or row.keys() != required
            or not re.fullmatch("[a-z0-9-]+", row["id"])
            or row["category"] not in {"japanese_technical_article", "english_how_to",
                                      "readme", "code_comment_or_example"}
            or row["kind"] not in {"case", "omission", "insertion", "spacing", "punctuation",
                                   "transposition", "other"}
            or not re.fullmatch("[A-Za-z0-9.-]+", row["license"])
            or row["approval"] is not None and not re.fullmatch("pullrequestreview-[0-9]+", row["approval"])):
        raise ValueError("invalid source metadata")
    return row


def sources():
    rows = [json.loads(line, object_pairs_hook=metadata)
            for line in MANIFEST.read_text(encoding="utf-8").splitlines()]
    ids, hashes, splits = set(), set(), {}
    for row in rows:
        repo, path, split = row["repo"], row["path"], row["split"]
        start, old, new = row["span"]
        before, after = row["hashes"]
        if (not re.fullmatch(r"[\w-]+/[\w.-]+", repo, re.ASCII)
                or repo.split("/")[1] in (".", "..")
                or any(part in ("", ".", "..") for part in path.split("/"))
                or not re.fullmatch("[1-9][0-9]*", row["pr"])
                or not all(re.fullmatch("[0-9a-f]{40}", row[k]) for k in ("parent", "commit"))
                or row["parent"] == row["commit"] or split not in EXPECTED
                or not all(type(n) is int and n > 0 for n in (row["before"], row["after"], old, new))
                or type(start) is not int or start < 0):
            raise ValueError("invalid source coordinates")
        if row["id"] in ids:
            raise ValueError("duplicate id")
        ids.add(row["id"])
        for digest in (before, after):
            if not re.fullmatch("[0-9a-f]{64}", digest) or digest in hashes:
                raise ValueError("invalid or duplicate line hash")
            hashes.add(digest)
        for key in (("path", repo.lower(), path), ("pr", repo.lower(), row["pr"]), row["commit"]):
            if splits.setdefault(key, split) != split:
                raise ValueError("split overlap")
    for name, expected in EXPECTED.items():
        if counts([r for r in rows if r["split"] == name]) != expected:
            raise ValueError("unexpected split counts")
    return rows


def fetch(url):
    with closing(HTTPSConnection(HOST, timeout=15)) as connection:
        connection.request("GET", urlsplit(url).path)
        with connection.getresponse() as response:
            if response.status != 200:
                raise ValueError("source unavailable")
            data = response.read(MAX_BYTES + 1)
            if len(data) > MAX_BYTES or response.length:
                raise ValueError("oversized or incomplete source")
            return data


def correction(row, before, after):
    start, old, new = row["span"]
    if (start + old > len(before) or start + new > len(after)
            or before[:start] != after[:start] or before[start + old:] != after[start + new:]
            or before == after):
        raise ValueError("unexpected change")
    before[:start].decode("utf-8")
    before[start:start + old].decode("utf-8")
    after[start:start + new].decode("utf-8")
    return row, before.decode("utf-8"), after.decode("utf-8")


def load():
    """Return (metadata, before, after) triples in manifest order or fail as a unit."""
    try:
        rows = sources()
        requests = {}
        for i, row in enumerate(rows):
            for side, (revision, number) in enumerate((("parent", "before"), ("commit", "after"))):
                url = f"https://{HOST}/{row['repo']}/{row[revision]}/{quote(row['path'])}"
                requests.setdefault(url, []).append((i, side, row[number]))

        def read_document(url):
            data = fetch(url)
            lines = data.split(b"\n", max(n for _, _, n in requests[url]))
            selected = {}
            for i, side, n in requests[url]:
                line = lines[n - 1]
                if n < len(lines):
                    line = line.removesuffix(b"\r")
                if sha256(line).hexdigest() != rows[i]["hashes"][side]:
                    raise ValueError("line hash mismatch")
                selected[i, side] = line
            return selected

        lines = {}
        with ThreadPoolExecutor(max_workers=4) as pool:
            for selected in pool.map(read_document, requests):
                lines.update(selected)
        return [correction(row, lines[i, 0], lines[i, 1]) for i, row in enumerate(rows)]
    except (OSError, HTTPException, ValueError, TypeError, LookupError, AttributeError, OverflowError):
        raise ValueError("Corpus verification failed") from None


def main():
    try:
        rows = [row for row, _, _ in load()]
    except ValueError as error:
        sys.exit(str(error))
    pairs, docs, prs = counts(rows)
    print(f"examples={2 * pairs} pairs={pairs} documents={docs} pull_requests={prs}")


if __name__ == "__main__":
    if len(sys.argv) != 1:
        sys.exit("usage: python3 scripts/corpus.py")
    main()
