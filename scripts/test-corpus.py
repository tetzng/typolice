"""Run the corpus loader against synthetic sources without network access."""

from contextlib import redirect_stderr, redirect_stdout
from datetime import datetime, timezone
from hashlib import sha256
from http.client import IncompleteRead
from io import BytesIO, StringIO
import json
from ssl import SSLCertVerificationError
import unittest
from unittest.mock import Mock, call, patch

import corpus


def hashes(*lines):
    return [sha256(line).hexdigest() for line in lines]


NOW = datetime(2024, 1, 1, microsecond=250000, tzinfo=timezone.utc).timestamp()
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
        self.before = f"/owner/project/{ROW['parent']}/docs/a%20b.md"
        self.after = f"/owner/project/{ROW['commit']}/docs/a%20b.md"
        self.api = f"/repos/owner/project/contents/docs/a%20b.md?ref={ROW['commit']}"
        self.responses[self.api] = self.responses[self.after]
        self.api_status = 200
        self.requests = []
        self.failures = []
        self.retry_after = None
        self.sleep = patch("time.sleep").start()

        def connect(host, timeout):
            self.assertIn(host, ("raw.githubusercontent.com", "api.github.com"))
            self.assertEqual(timeout, 15)
            connection = Mock()

            def request(method, path, headers=None):
                self.assertEqual(method, "GET")
                self.requests.append(path)
                status = self.failures.pop(0) if path == self.after and self.failures else 200
                if host == "api.github.com":
                    self.assertEqual(path, self.api)
                    self.assertEqual(headers, {"User-Agent": "typolice-corpus", "Accept": "application/vnd.github.raw+json"})
                    status = self.api_status
                else:
                    self.assertNotEqual(path, self.api)
                if isinstance(status, Exception):
                    raise status
                response = BytesIO(self.responses[path])
                response.status = status
                response.getheader = lambda name: self.retry_after if name == "Retry-After" else None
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
        other = {**ROW, "id": "demo-2", "kind": "omission", "before": 3, "after": 2, "span": [0, 4, 5],
                 "hashes": hashes(b"tail", b"trail")}
        self.responses[self.after] += b"trail"
        self.rows(other, ROW)
        self.assertEqual(corpus.load(), [(other, "tail", "trail"), (ROW, BEFORE.decode(), AFTER.decode())])

    def test_invalid_manifest_before_fetch(self):
        for change in ({"repo": "other.host/../project"}, {"path": "../path"}, {"commit": "main"},
                       {"parent": "a" * 39}, {"before": 0}, {"span": [-1, 3, 3]}, {"after": True}):
            self.rows({**ROW, **change})
            with self.assertRaisesRegex(ValueError, "^Corpus manifest failed$"):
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
        self.rows(ROW, {**other, "path": ROW["path"].upper()})
        with self.assertRaisesRegex(corpus.CorpusError, "^Corpus manifest failed$"):
            corpus.load()
        self.rows(ROW, {**other, "hashes": hashes(AFTER, b"three")})
        with self.assertRaises(ValueError):
            corpus.load()
        self.connection.assert_not_called()

    def test_hash_line_and_span(self):
        for change in ({"hashes": hashes(b"x", AFTER)}, {"hashes": hashes(BEFORE, b"y")},
                       {"before": 4}, {"span": [1, 6, 6]}, {"span": [4, 2, 2]}, {"span": [4, 8, 8]}):
            self.rows({**ROW, **change})
            with self.assertRaisesRegex(ValueError, "^Corpus row verification failed$"):
                corpus.load()
        for invalid in (AFTER + b"other", b"\xe4\xbe\x8b \xffhe!"):
            self.responses[self.after] = invalid
            self.rows({**ROW, "hashes": hashes(BEFORE, invalid)})
            with self.assertRaisesRegex(ValueError, "^Corpus row verification failed$"):
                corpus.load()
        self.sleep.assert_not_called()

    def test_edit_label_must_describe_the_pinned_replacement(self):
        for old, new, kind in (("Typo", "typo", "case"), ("A b", "AB", "spacing"),
                               ("nodejs", "Node.js", "punctuation"), ("サバ", "サーバ", "omission"),
                               ("fizz", "fiz", "insertion"), ("teh", "the", "transposition"),
                               ("ab", "cd", "other")):
            with self.subTest(kind=kind):
                before, after = ("例 " + old).encode(), ("例 " + new).encode()
                row = {**ROW, "span": [4, len(before) - 4, len(after) - 4], "kind": kind,
                       "hashes": hashes(before, after)}
                self.responses[self.after] = after
                self.responses[self.before] = b"intro\n" + before
                self.rows(row)
                self.assertEqual(corpus.load(), [(row, before.decode(), after.decode())])
                self.rows({**row, "kind": "spacing" if kind == "case" else "case"})
                with self.assertRaisesRegex(corpus.CorpusError, "^Corpus row verification failed$"):
                    corpus.load()
        self.sleep.assert_not_called()

    def test_retry_only_the_affected_document(self):
        for error in (408, 429, 500, 502, 503, 504, TimeoutError(), ConnectionResetError()):
            with self.subTest(error=error):
                self.requests.clear()
                self.failures = [error]
                self.assertEqual(corpus.load(), [(ROW, BEFORE.decode(), AFTER.decode())])
                self.assertEqual(self.requests.count(self.after), 2)
                self.assertEqual(len(self.requests), 3)

    def assert_transfer_failure(self, detail, waits=()):
        attempts = len(waits) + 1
        previous = []
        for error in self.failures[:len(waits)]:
            if isinstance(error, int):
                previous.append(f"HTTP {error}")
            else:
                previous.append("timeout" if isinstance(error, TimeoutError) else "connection reset")
        history = " following " + ", ".join(previous) if previous else ""
        self.requests.clear()
        self.sleep.reset_mock()
        stdout = StringIO()
        with redirect_stdout(stdout), self.assertRaises(SystemExit) as failure:
            corpus.main()
        self.assertEqual(str(failure.exception),
                         f"Corpus transfer failed ({detail}, attempt {attempts}){history} at manifest line 1 (after)")
        self.assertEqual(stdout.getvalue(), "")
        self.assertEqual(self.requests.count(self.after), attempts)
        self.assertEqual(self.sleep.call_args_list, [call(wait) for wait in waits])

    def test_recover_one_pinned_file_after_repeated_server_errors(self):
        self.failures = [500, 502, 504, 503]
        err = StringIO()
        with redirect_stderr(err):
            self.assertEqual(corpus.load(), [(ROW, BEFORE.decode(), AFTER.decode())])
        self.assertEqual(err.getvalue(), "Corpus transfer used the GitHub Contents API after four server errors\n")
        self.assertEqual(self.requests.count(self.before), 1)
        self.assertEqual(self.requests.count(self.after), 4)
        self.assertEqual(self.requests.count(self.api), 1)
        self.assertEqual(self.sleep.call_args_list, [call(1), call(2), call(60)])

    def test_api_budget_limits_attempts_including_failures(self):
        budget = corpus.Semaphore(4)
        self.api_status = 503
        self.failures = [503] * 20
        for _ in range(5):
            with self.assertRaises(corpus.CorpusError):
                corpus.fetch("https://raw.githubusercontent.com" + self.after, budget)
        self.assertEqual(self.requests.count(self.after), 20)
        self.assertEqual(self.requests.count(self.api), 4)

    def test_api_cannot_bypass_transfer_or_integrity_checks(self):
        for status in (302, 403, 404, 429, 503, TimeoutError("private"), SSLCertVerificationError("private")):
            with self.subTest(status=status):
                self.failures = [503] * 4
                self.api_status = status
                self.assert_transfer_failure("HTTP 503, Contents API failed", (1, 2, 60))
                self.assertEqual(self.requests.count(self.api), 1)
        self.api_status = 200
        self.failures = [503] * 4
        self.responses[self.api] = b"x" * (corpus.MAX_BYTES + 1)
        self.assert_transfer_failure("HTTP 503, Contents API failed", (1, 2, 60))
        self.failures = [503] * 4
        self.responses[self.api] = b"private\n"
        with redirect_stderr(StringIO()), self.assertRaisesRegex(corpus.CorpusError, "^Corpus row verification failed$"):
            corpus.load()

    def test_no_fallback_after_rate_limits_or_retry_after(self):
        for first in (429, 408, TimeoutError(), ConnectionResetError()):
            self.failures = [first, 503, 503, 503]
            self.assert_transfer_failure("HTTP 503", (1, 2, 60))
            self.assertNotIn(self.api, self.requests)
        self.retry_after = "1"
        self.failures = [503] * 4
        self.assert_transfer_failure("HTTP 503", (1, 2, 60))
        self.assertNotIn(self.api, self.requests)

    def test_retry_exhaustion_is_private(self):
        for error, detail in ((429, "HTTP 429"), (TimeoutError("private"), "timeout"),
                              (ConnectionResetError("::error::private"), "connection reset")):
            with self.subTest(detail=detail):
                self.failures = [error] * 4
                self.assert_transfer_failure(detail, (1, 2, 60))

    def test_stop_before_exceeding_the_wait_limit(self):
        self.retry_after = "81"
        self.failures = [503] * 3
        self.assert_transfer_failure("HTTP 503, retry wait limit", (81, 81))
        self.retry_after = "120"
        self.failures = [429, 503, TimeoutError("private")]
        self.assert_transfer_failure("timeout, retry wait limit", (120, 120))

    @patch("time.time", return_value=NOW)
    def test_retry_after_respects_server_and_local_backoff(self, _clock):
        for value, waits in ((None, [1, 2, 60]), ("1", [1, 2, 60]), ("80", [80, 80, 80]),
                             ("2", [2, 2]), ("0", [1, 2]), (" 000120\t", [120, 120]),
                             ("Mon, 01 Jan 2024 00:00:05 GMT", [5, 5]),
                             ("Sun, 31 Dec 2023 23:59:59 GMT", [1, 2])):
            with self.subTest(value=value):
                self.sleep.reset_mock()
                self.requests.clear()
                self.retry_after = value
                self.failures = [503] * len(waits)
                self.assertEqual(corpus.load(), [(ROW, BEFORE.decode(), AFTER.decode())])
                self.assertEqual(self.sleep.call_args_list, [call(wait) for wait in waits])
                self.assertEqual(self.requests.count(self.after), len(waits) + 1)
                self.assertEqual(len(self.requests), len(waits) + 2)

    @patch("time.time", return_value=NOW)
    def test_unusable_retry_after_is_private_and_terminal(self, _clock):
        for value in ("", "-1", "+1", "1.5", "２", "121", "3600", "9" * 5000, "::error::private",
                      "2, 3", "Mon, 01 Jan 2024 00:00:05 GMT, 2", "Mon, 01 Jan 2024 00:02:01 GMT",
                      "Fri, 31 Dec 9999 23:59:59 GMT", "Wed, 31 Feb 2024 00:00:00 GMT",
                      "Tue, 01 Jan 2024 00:00:05 GMT", "Mon, 01 Jan 2024 00:00:05 UTC"):
            with self.subTest(value=value[:40]):
                self.retry_after = value
                self.failures = [429]
                self.assert_transfer_failure("HTTP 429, unusable Retry-After")

    def test_terminal_failures_are_private_and_never_retried(self):
        for error, detail in ((302, "HTTP 302"), (404, "HTTP 404"), (501, "HTTP 501"),
                              ("::error::private", "transport error"),
                              (SSLCertVerificationError("private"), "transport error"),
                              (IncompleteRead(b"private"), "transport error")):
            with self.subTest(detail=detail):
                self.failures = [error]
                self.assert_transfer_failure(detail)
        self.failures = [503, 404]
        self.assert_transfer_failure("HTTP 404", (1,))
        self.failures = [503, 503, 404]
        self.assert_transfer_failure("HTTP 404", (1, 2))
        self.retry_after = "2"
        self.failures = [404]
        self.assert_transfer_failure("HTTP 404")
        self.responses[self.after] = AFTER + b"\n" + b"x" * corpus.MAX_BYTES
        self.assert_transfer_failure("invalid size or incomplete response")


if __name__ == "__main__":
    unittest.main()
