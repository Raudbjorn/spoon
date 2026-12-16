"""Count recurring upstream contexts in a bounded sample of public fork ranges."""

import codecs
import csv
import os
import re
import subprocess
import sys
from collections import Counter, defaultdict
from pathlib import Path

HERE = Path(__file__).resolve().parent
NOISE = re.compile(r"(^|/)(\.github|vendor|dist|node_modules|docs|generated)/|\.(md|lock|sum|min\.js)$|(^|/)(package-lock\.json|github-accessors\.go)$", re.I)


def ranges():
    with (HERE / "ranges.tsv").open(encoding="utf-8", newline="") as f:
        yield from csv.DictReader(f, delimiter="\t")


def evidence(root: Path, row: dict):
    """Read only already fetched revisions. Never execute the sampled projects."""
    if not re.fullmatch("[0-9]{3}", row["id"]):
        raise ValueError("invalid range id")
    repo = root / row["id"]
    if not (repo / "HEAD").is_file():
        raise ValueError("missing bare repository")
    base, head = row["base"], row["head"]
    if not re.fullmatch(r"[0-9a-f]{80}", base + head) or len(base) != 40:
        raise ValueError("invalid revision")

    # Keep repository-local partial-clone settings without inheriting user diff drivers.
    env = dict(PATH=os.environ.get("PATH", os.defpath),
               GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull, GIT_ATTR_NOSYSTEM="1")

    def git(*args):
        return subprocess.check_output(
            ["git", "--no-lazy-fetch", "-c", f"core.attributesFile={os.devnull}", "-C", str(repo), *args],
            env=env, timeout=30, stderr=subprocess.PIPE,
        )

    git("merge-base", "--is-ancestor", base, head)
    lines = git("log", "--no-show-signature", "--format=%H%x09%ae", base + ".." + head).splitlines()
    if len(lines) != int(row["ahead"]):
        raise ValueError("incomplete history")
    identities = set()
    for line in lines:
        commit, author = line.split(b"\t", 1)
        author = author.strip().lower()
        if not author:
            raise ValueError("unknown author")
        identities.update((commit, author))
    patch = git("diff", "--no-ext-diff", "--no-textconv", "--no-renames",
                "--default-prefix", "--no-color", "--unified=3", "--inter-hunk-context=0",
                "--diff-algorithm=myers", base, head)
    return identities, patch.decode(errors="replace")


def anchors(patch: str):
    """Count upstream file + exact Git header text once per range."""
    found = set()
    path = None
    for line in patch.replace("\r\n", "\n").split("\n"):
        if line.startswith("diff --git "):
            path = ""
        elif path == "" and line.startswith("--- "):
            old = line[4:].removesuffix("\t")
            if old.startswith('"') and old.endswith('"'):
                old = codecs.escape_decode(old[1:-1].encode())[0].decode(errors="surrogateescape")
            path = old[2:] if old.startswith("a/") else None
        elif path and line.startswith("@@ ") and not NOISE.search(path):
            _, sep, context = line.partition(" @@ ")
            if sep and context.strip():
                found.add((path, context.strip()))
    return found


def measure(rows, root: Path):
    counts = Counter()
    seen = set()
    touches = Counter()
    for row in rows:
        counts["sample"] += 1
        try:
            identities, patch = evidence(root, row)
        except (ValueError, subprocess.CalledProcessError, subprocess.TimeoutExpired):
            counts["unknown"] += 1
            continue
        related = not seen.isdisjoint(identities)
        seen.update(identities)
        if related:
            counts["related"] += 1
            continue
        counts["retained"] += 1
        keys = anchors(patch)
        counts["with_context"] += bool(keys)
        touches.update(keys)
    counts["distinct"] = len(touches)
    counts["shared"] = sum(n >= 2 for n in touches.values())
    return counts


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(f"Usage: {sys.argv[0]} REPOSITORY_ROOT")
    groups = defaultdict(list)
    for item in ranges():
        groups[item["project"]].append(item)
    for project, rows in groups.items():
        result = measure(rows, Path(sys.argv[1]))
        print(project, *(result[k] for k in "sample unknown related retained with_context distinct shared".split()))
