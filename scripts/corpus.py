"""Reconstruct historical corrections in memory, without logging source text."""

from concurrent.futures import ThreadPoolExecutor
from contextlib import closing
from email.utils import format_datetime, parsedate_to_datetime
from hashlib import sha256
from http.client import HTTPSConnection, HTTPException
import json
from math import ceil
from pathlib import Path
import re
from socket import timeout
import sys
from threading import Semaphore
import time
from urllib.parse import quote, urlsplit


MANIFEST = Path(__file__).resolve().parents[1] / "testdata/evaluation/sources.jsonl"
HOST = "raw.githubusercontent.com"
MAX_BYTES = 256 * 1024
MAX_RETRY_SECONDS = 120
MAX_TOTAL_WAIT_SECONDS = 240
# Pairs, documents, and pull requests per split.
EXPECTED = {"development": (56, 49, 47), "evaluation": (35, 30, 28), "validation": (44, 44, 44)}


class CorpusError(ValueError):
    """A public diagnosis without source text, paths or exception details."""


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
        for key in (("path", repo.lower(), path.casefold()), ("pr", repo.lower(), row["pr"]), row["commit"]):
            if splits.setdefault(key, split) != split:
                raise ValueError("split overlap")
    for name, expected in EXPECTED.items():
        if counts([r for r in rows if r["split"] == name]) != expected:
            raise ValueError("unexpected split counts")
    return rows


def retry_delay(value, backoff):
    if value is None:
        return backoff
    value = value.strip(" \t")
    seconds = re.fullmatch(r"0*([0-9]{1,3})", value)
    if seconds:
        delay = int(seconds[1])
    elif re.fullmatch(r"\w{3}, \d{2} \w{3} \d{4} \d{2}:\d{2}:\d{2} GMT", value, re.ASCII):
        try:
            date = parsedate_to_datetime(value)
        except (TypeError, ValueError):
            return None
        if format_datetime(date, usegmt=True) != value:
            return None
        delay = ceil(date.timestamp() - time.time())
    else:
        return None
    return max(delay, backoff) if delay <= MAX_RETRY_SECONDS else None


def bounded_body(response):
    data = response.read(MAX_BYTES + 1)
    return data if len(data) <= MAX_BYTES and not response.length else None


def contents(path):
    _, owner, repo, revision, filename = path.split("/", 4)
    endpoint = f"/repos/{owner}/{repo}/contents/{filename}?ref={revision}"
    headers = {"User-Agent": "typolice-corpus", "Accept": "application/vnd.github.raw+json"}
    try:
        with closing(HTTPSConnection("api.github.com", timeout=15)) as connection:
            connection.request("GET", endpoint, headers=headers)
            with connection.getresponse() as response:
                if response.status == 200:
                    return bounded_body(response)
    except (OSError, HTTPException, ValueError):
        return None
    return None


def fetch(url, api_budget):
    remaining = MAX_TOTAL_WAIT_SECONDS
    server_errors = 0
    history = []
    path = urlsplit(url).path
    for attempt, delay in enumerate((1, 2, 60, None), start=1):
        try:
            with closing(HTTPSConnection(HOST, timeout=15)) as connection:
                connection.request("GET", path)
                with connection.getresponse() as response:
                    status = response.status
                    if status == 200:
                        data = bounded_body(response)
                        if data is None:
                            reason = "invalid size or incomplete response"
                            break
                        return data
                    if type(status) is not int or not 100 <= status <= 599:
                        raise ValueError
                    reason = f"HTTP {status}"
                    retry_after = response.getheader("Retry-After")
                    if status in (500, 502, 503, 504) and retry_after is None:
                        server_errors += 1
                    if status not in (408, 429, 500, 502, 503, 504) or delay is None:
                        break
                    delay = retry_delay(retry_after, delay)
                    if delay is None:
                        reason += ", unusable Retry-After"
                        break
        except (TimeoutError, timeout):
            reason = "timeout"
        except ConnectionResetError:
            reason = "connection reset"
        except (OSError, HTTPException, ValueError):
            reason = "transport error"
            break
        if delay is not None:
            if delay > remaining:
                reason += ", retry wait limit"
                break
            remaining -= delay
            history.append(reason)
            time.sleep(delay)
    if server_errors == 4 and api_budget.acquire(blocking=False):
        data = contents(path)
        if data is not None:
            print("Corpus transfer used the GitHub Contents API after four server errors", file=sys.stderr)
            return data
        reason += ", Contents API failed"
    previous = " following " + ", ".join(history) if history else ""
    raise CorpusError(f"Corpus transfer failed ({reason}, attempt {attempt}){previous}")


def edit_kind(original, replacement):
    a, b = original.casefold(), replacement.casefold()
    if a == b:
        return "case"
    a, b = "".join(a.split()), "".join(b.split())
    if a == b:
        return "spacing"
    if "".join(filter(str.isalnum, a)) == "".join(filter(str.isalnum, b)):
        return "punctuation"
    i = next((i for i, (x, y) in enumerate(zip(a, b)) if x != y), min(len(a), len(b)))
    if len(a) + 1 == len(b) and a[i:] == b[i+1:]:
        return "omission"
    if len(a) == len(b) + 1 and a[i+1:] == b[i:]:
        return "insertion"
    if len(a) == len(b) and a[i:i+2][::-1] == b[i:i+2] and a[i+2:] == b[i+2:]:
        return "transposition"
    return "other"


def correction(row, before, after):
    start, old, new = row["span"]
    if (start + old > len(before) or start + new > len(after)
            or before[:start] != after[:start] or before[start + old:] != after[start + new:]
            or before == after):
        raise ValueError("unexpected change")
    before[:start].decode("utf-8")
    original = before[start:start + old].decode("utf-8")
    replacement = after[start:start + new].decode("utf-8")
    if edit_kind(original, replacement) != row["kind"]:
        raise ValueError("incorrect edit kind")
    return row, before.decode("utf-8"), after.decode("utf-8")


def load():
    """Return (metadata, before, after) triples in manifest order or fail as a unit."""
    stage = "manifest"
    try:
        rows = sources()
        requests = {}
        for i, row in enumerate(rows):
            for side, (revision, number) in enumerate((("parent", "before"), ("commit", "after"))):
                url = f"https://{HOST}/{row['repo']}/{row[revision]}/{quote(row['path'])}"
                requests.setdefault(url, []).append((i, side, row[number]))

        # Spend at most four anonymous API requests across the entire run.
        api_budget = Semaphore(4)

        def read_document(url):
            try:
                data = fetch(url, api_budget)
            except CorpusError as error:
                first, side, _ = requests[url][0]
                revision = "after" if side else "before"
                raise CorpusError(f"{error} at manifest line {first + 1} ({revision})") from None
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

        stage = "row verification"
        lines = {}
        with ThreadPoolExecutor(max_workers=4) as pool:
            for selected in pool.map(read_document, requests):
                lines.update(selected)
        return [correction(row, lines[i, 0], lines[i, 1]) for i, row in enumerate(rows)]
    except CorpusError:
        raise
    except (OSError, ValueError, TypeError, LookupError, AttributeError, OverflowError, RecursionError):
        raise CorpusError(f"Corpus {stage} failed") from None


def main():
    try:
        rows = [row for row, _, _ in load()]
    except CorpusError as error:
        sys.exit(str(error))
    pairs, docs, prs = counts(rows)
    print(f"examples={2 * pairs} pairs={pairs} documents={docs} pull_requests={prs}")


if __name__ == "__main__":
    if len(sys.argv) != 1:
        sys.exit("usage: python3 scripts/corpus.py")
    main()
