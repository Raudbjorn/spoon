import os
import subprocess
import tempfile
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

    def test_quoted_path_and_crlf(self):
        change = diff("code.go").replace("--- a/code.go", r'--- "a/src/caf\303\251.go"')
        self.assertEqual(prevalence.anchors(change.replace("\n", "\r\n")), {("src/café.go", "func X")})

    def test_diff_preferences_do_not_change_counts(self):
        with tempfile.TemporaryDirectory() as root:
            repo = Path(root) / "000"

            def git(*args):
                return subprocess.check_output(
                    ["git", "-c", "user.name=Test", "-c", "user.email=t@example.invalid",
                     "-c", "commit.gpgSign=false", *args], cwd=repo, timeout=10
                ).decode().strip()

            repo.mkdir()
            git("init", "-q")
            source = repo / "test.go"
            for line in ["old", "new"]:
                source.write_text(f"func Example() {{\n\n\n\n\n  {line}\n}}\n", encoding="utf-8")
                git("add", "test.go")
                git("commit", "-qm", line)
            row = dict(id="000", base=git("rev-parse", "HEAD~"), head=git("rev-parse", "HEAD"), ahead=1)
            clone = Path(root) / "001"
            git("clone", "--bare", "-q", ".", str(clone))
            for setting in ("diff.noprefix=true", "diff.context=0", "color.diff=always", "log.showSignature=true"):
                name, value = setting.split("=")
                git("-C", str(clone), "config", name, value)
            _, patch_text = prevalence.evidence(Path(root), dict(row, id="001"))
            self.assertIn("@@ -3,5 +3,5 @@", patch_text)
            self.assertEqual(prevalence.anchors(patch_text), {("test.go", "func Example() {")})

            attrs = Path(root) / "attributes"
            attrs.write_text("*.go diff=custom\n", encoding="utf-8")
            config = Path(root) / "gitconfig"
            for option in ("xfuncname = ^never$", "binary = true"):
                config.write_text(f'[core]\nattributesFile = "{attrs}"\n[diff "custom"]\n{option}\n', encoding="utf-8")
                with self.subTest(option=option), patch.dict(os.environ, GIT_CONFIG_GLOBAL=str(config)):
                    _, actual = prevalence.evidence(Path(root), dict(row, id="001"))
                    self.assertEqual(prevalence.anchors(actual), prevalence.anchors(patch_text))
