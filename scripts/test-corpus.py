"""Run the corpus loader against synthetic sources without network access."""

from contextlib import redirect_stdout
from hashlib import sha256
from io import BytesIO, StringIO
import json
import unittest
from unittest.mock import Mock, patch

import corpus


def hashes(*lines):
    return [sha256(line).hexdigest() for line in lines]


BEFORE = "例 teh!".encode()
AFTER = "例 the!".encode()
ROW = {
    "id": "demo-1", "category": "readme", "kind": "transposition", "split": "development",
    "repo": "owner/project", "path": "docs/a b.md", "pr": "10", "approval": None, "license": "MIT",
    "parent": "a" * 40, "commit": "b" * 40, "before": 2, "after": 1,
    "span": [4, 3, 3], "hashes": hashes(BEFORE, AFTER),
}


class CorpusTest(unittest.TestCase):
    def setUp(self):
        self.addCleanup(patch.stopall)
        self.manifest = patch.object(corpus, "MANIFEST").start()
        self.connection = patch.object(corpus, "HTTPSConnection").start()
        patch.dict(corpus.EXPECTED, {"development": (1, 1, 1)}, clear=True).start()
        self.responses = {f"/owner/project/{rev * 40}/docs/a%20b.md": body for rev, body in
                          (("a", b"intro\n" + BEFORE + b"\r\ntail"), ("b", AFTER + b"\n"))}
        self.after = f"/owner/project/{ROW['commit']}/docs/a%20b.md"
        self.status = 200

        def connect(host, timeout):
            self.assertEqual(host, "raw.githubusercontent.com")
            self.assertGreater(timeout, 0)
            connection = Mock()

            def request(method, path):
                self.assertEqual(method, "GET")
                response = BytesIO(self.responses[path])
                response.status = self.status
                response.length = 0
                connection.getresponse.return_value = response

            connection.request.side_effect = request
            return connection

        self.connection.side_effect = connect
        self.rows(ROW)

    def rows(self, *rows):
        self.manifest.read_text.return_value = "\n".join(map(json.dumps, rows))

    def test_pair_and_summary(self):
        self.assertEqual(corpus.load(), [(ROW, BEFORE.decode(), AFTER.decode())])
        stdout = StringIO()
        with redirect_stdout(stdout):
            corpus.main()
        self.assertEqual(stdout.getvalue(), "examples=2 pairs=1 documents=1 pull_requests=1\n")

    def test_shared_document_in_manifest_order(self):
        corpus.EXPECTED["development"] = (2, 1, 1)
        other = {**ROW, "id": "demo-2", "before": 3, "after": 2, "span": [0, 4, 5],
                 "hashes": hashes(b"tail", b"trail")}
        self.responses[self.after] += b"trail"
        self.rows(other, ROW)
        self.assertEqual(corpus.load(), [(other, "tail", "trail"), (ROW, BEFORE.decode(), AFTER.decode())])

    def test_invalid_manifest_before_fetch(self):
        for change in ({"repo": "other.host/../project"}, {"path": "../path"}, {"commit": "main"},
                       {"parent": "a" * 39}, {"before": 0}, {"span": [-1, 3, 3]}, {"after": True}):
            self.rows({**ROW, **change})
            with self.assertRaises(ValueError):
                corpus.load()
        self.rows()
        with self.assertRaises(ValueError):
            corpus.load()
        self.connection.assert_not_called()

    def test_split_and_line_uniqueness(self):
        corpus.EXPECTED["evaluation"] = (1, 1, 1)
        other = {**ROW, "id": "demo-2", "split": "evaluation", "pr": "11", "path": "file",
                 "commit": "c" * 40, "hashes": hashes(b"one", b"two")}
        for field in ("id", "pr", "path", "commit"):
            self.rows(ROW, {**other, field: ROW[field]})
            with self.assertRaises(ValueError):
                corpus.load()
        self.rows(ROW, {**other, "hashes": hashes(AFTER, b"three")})
        with self.assertRaises(ValueError):
            corpus.load()
        self.connection.assert_not_called()

    def test_hash_line_and_span(self):
        for change in ({"hashes": hashes(b"x", AFTER)}, {"hashes": hashes(BEFORE, b"y")},
                       {"before": 4}, {"span": [1, 6, 6]}, {"span": [4, 2, 2]}, {"span": [4, 8, 8]}):
            self.rows({**ROW, **change})
            with self.assertRaises(ValueError):
                corpus.load()
        for invalid in (AFTER + b"other", b"\xe4\xbe\x8b \xffhe!"):
            self.responses[self.after] = invalid
            self.rows({**ROW, "hashes": hashes(BEFORE, invalid)})
            with self.assertRaises(ValueError):
                corpus.load()

    def test_fetch_failure_is_private(self):
        for status, body in ((302, AFTER), (404, AFTER), (200, AFTER + b"\n" + b"x" * corpus.MAX_BYTES)):
            self.status = status
            self.responses[self.after] = body
            stdout = StringIO()
            with redirect_stdout(stdout), self.assertRaises(SystemExit) as failure:
                corpus.main()
            self.assertEqual(str(failure.exception), "Corpus verification failed")
            self.assertEqual(stdout.getvalue(), "")


if __name__ == "__main__":
    unittest.main()
