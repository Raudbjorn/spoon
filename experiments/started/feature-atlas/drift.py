"""Replay a bounded sample of upstream changes to recurring declarations."""

import argparse
from pathlib import Path
import re
import subprocess

from hotspots import symbol
from prevalence import ranges


TARGETS = {
    "google/go-github": "ff7ebada8437b2dabbe4edb9600c370dd46e85a8",
    "hyparam/hyparquet": "19a6ee9700df2cdb66cbd8223a708ffd62d1f46c",
}

# Freeze the named, retained cases in HOTSPOTS.md so replay needs only upstream Git.
CASES = [
    ("github/event.go", "Event.ParsePayload", "204 210"),
    ("github/github.go", "Client", "201 208"),
    ("github/messages_test.go", "TestParseWebHook", "204 210"),
    ("src/column.js", "readColumn", "003 004"),
    ("src/column.js", "readPage", "003 004"),
    ("src/query.js", "parquetQuery", "008 012"),
    ("src/read.js", "parquetRead", "004 006"),
    ("src/rowgroup.js", "assembleAsync", "004 006"),
    ("src/rowgroup.js", "readRowGroup", "001 003 004 006"),
    ("src/types.d.ts", "ParquetQueryOperator", "004 012"),
    ("src/utils.js", "flatten", "004 010"),
]


def declaration(text: str, name: str) -> str | None:
    # shortcut: the pilot uses top-level braced declarations, use a parser for other layouts.
    lines = text.splitlines()
    matches = [i for i, line in enumerate(lines) if symbol(line) == name]
    if len(matches) != 1 or not lines[matches[0]].endswith("{"):
        return None
    start = matches[0]
    for i in range(start + 1, len(lines)):
        if lines[i].rstrip() == "}":
            return "\n".join(lines[start:i + 1])
        if symbol(lines[i]):
            break
    return None


def classify(repo: Path, base: str, target: str, path: str, name: str) -> tuple[str, str]:
    """Use the upstream base and target only. No fork rename evidence enters this comparison."""
    if not all(re.fullmatch("[0-9a-f]{40}", rev) for rev in (base, target)):
        return "unresolved", "-"

    def git(*args):
        proc = subprocess.run(
            ["git", "--no-lazy-fetch", "--no-replace-objects", "-C", str(repo), *args],
            timeout=10, check=True, capture_output=True,
        )
        # Git can exit successfully after skipping rename detection due to its limit.
        if proc.stderr:
            raise subprocess.SubprocessError("Git reported incomplete evidence")
        return proc.stdout.decode("utf-8")

    git("merge-base", "--is-ancestor", base, target)
    old = declaration(git("cat-file", "blob", f"{base}:{path}"), name)
    if old is None:
        return "unresolved", "-"
    new_path = path
    if not git("ls-tree", target, "--", path):
        # A pathspec here would hide rename destinations.
        changes = git("diff", "--name-status", "--no-ext-diff", "--no-textconv",
                      "--find-renames=50%", "-l1000", "--diff-filter=DR", "-z", base, target).split("\0")
        records = iter(changes)
        for status in records:
            if not status:
                break
            source = next(records)
            destination = next(records) if status.startswith("R") else None
            if source == path:
                if status == "D":
                    return "removed", "-"
                new_path = destination
                break
        if not new_path or new_path == path:
            return "unresolved", "-"
    new = declaration(git("cat-file", "blob", f"{target}:{new_path}"), name)
    if new is None:
        return "unresolved", new_path
    if path != new_path:
        return ("moved" if old == new else "moved+edited"), new_path
    return ("unchanged" if old == new else "edited"), new_path


def report(root: Path, budget: int):
    rows = {row["id"]: row for row in ranges()}
    cancelled = False
    for path, name, ids in CASES:
        for ident in ids.split():
            row = rows[ident]
            project, base = row["project"], row["base"]
            target = TARGETS[project]
            if cancelled or budget <= 0:
                result = "cancelled" if cancelled else "out-of-budget", "-"
            else:
                budget -= 1
                try:
                    result = classify(root / project.split("/")[1], base, target, path, name)
                except (subprocess.SubprocessError, OSError, UnicodeError):
                    result = "unresolved", "-"
                except KeyboardInterrupt:
                    cancelled = True
                    result = "cancelled", "-"
            yield ident, project, base, target, path, name, *result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("--budget", type=int, default=0, help="maximum number of anchor comparisons")
    args = parser.parse_args()
    if args.budget < 0:
        parser.error("budget must be nonnegative")
    for result in report(args.root, args.budget):
        print(*result, sep="\t", flush=True)
