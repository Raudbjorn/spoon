import unittest
from pathlib import Path
from unittest.mock import patch

import prevalence


def diff(path):
    return f"diff --git a/{path} b/{path}\n--- a/{path}\n+++ b/{path}\n@@ -1 +1 @@ func X\n-a\n+b\n"


class PrevalenceTest(unittest.TestCase):
    def test_count_independent_edits_once(self):
        change = diff("code.go")
        evidence = [
            ({"a", "1"}, change + change),
            ({"b", "1"}, change),  # mirror
            ({"a", "3"}, change),  # shared author
            ({"c", "4"}, change),
            ({"d", "5"}, diff("Cargo.lock")),
            ValueError("missing patch"),
        ]
        with patch.object(prevalence, "evidence", side_effect=evidence):
            counts = prevalence.measure(range(6), Path("."))
        self.assertEqual(counts, dict(sample=6, unknown=1, related=2, retained=3,
                                      with_context=2, distinct=1, shared=1))

    def test_new_file_and_header_like_content(self):
        patch = diff("new.go").replace("--- a/new.go", "--- /dev/null")
        patch += "--- a/other.go\n@@ -10 +11 @@ func Y\n"
        self.assertEqual(prevalence.anchors(patch), set())
