import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import drift


class DriftTest(unittest.TestCase):
    def test_upstream_history(self):
        with tempfile.TemporaryDirectory() as directory:
            repo = Path(directory)

            def git(*args):
                return subprocess.check_output(
                    ["git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
                     "-c", "commit.gpgSign=false", *args], cwd=repo, timeout=10
                ).decode().strip()

            def commit():
                git("add", "-A")
                git("commit", "-qm", "fixture")
                return git("rev-parse", "HEAD")

            git("init", "-q")
            old, new = repo / "old.go", repo / "new.go"
            old.write_text("func Read() int {\n    // stable context\n    return 1\n}\n", encoding="utf8")
            base = commit()

            def check(head, expected, path):
                self.assertEqual(drift.classify(repo, base, head, "old.go", "Read"), (expected, path))

            git("checkout", "-qb", "fork")
            old.rename(repo / "fork-only.go")
            fork = commit()
            git("checkout", "-q", "--detach", base)
            (repo / "other").touch()
            upstream = commit()
            check(upstream, "unchanged", "old.go")
            self.assertNotEqual(fork, upstream)
            old.rename(new)
            check(commit(), "moved", "new.go")
            new.write_text(new.read_text(encoding="utf8").replace("return 1", "return 2"), encoding="utf8")
            check(commit(), "moved+edited", "new.go")
            new.rename(old)
            check(commit(), "edited", "old.go")
            old.unlink()
            check(commit(), "removed", "-")
            self.assertEqual(drift.classify(repo, "", upstream, "old.go", "Read"), ("unresolved", "-"))

    def test_budget_and_cancellation(self):
        with patch.object(drift, "classify", return_value=("unchanged", "a")) as compare:
            rows = list(drift.report(Path("."), 0))
            compare.assert_not_called()
            self.assertEqual(len(rows), 24)
            self.assertTrue(all(r[-2] == "out-of-budget" for r in rows))
            rows = list(drift.report(Path("."), 1))
            self.assertEqual(compare.call_count, 1)
            self.assertEqual(rows[0][-2], "unchanged")
            self.assertEqual(rows[1][-2], "out-of-budget")
        with patch.object(drift, "classify", side_effect=[("edited", "a"), KeyboardInterrupt]):
            rows = list(drift.report(Path("."), 24))
            self.assertEqual(rows[0][-2], "edited")
            self.assertTrue(all(r[-2] == "cancelled" for r in rows[1:]))
        with patch.object(drift, "classify", side_effect=subprocess.CalledProcessError(1, "git")):
            self.assertEqual(next(drift.report(Path("."), 1))[-2], "unresolved")

    def test_ambiguous_or_incomplete_declarations(self):
        code = "func Read() {\n}\n"
        self.assertIsNone(drift.declaration(code + code, "Read"))
        self.assertIsNone(drift.declaration(code.splitlines()[0], "Read"))
