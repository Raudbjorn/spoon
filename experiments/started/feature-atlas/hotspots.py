"""Count independently recurring hunk contexts in the fixed public pilot."""

from collections import Counter, defaultdict
from pathlib import Path
import re
import subprocess
import sys

from prevalence import anchors, evidence, ranges


# A display label for the Go and JS/TS declarations in this sample only.
DECLARATION = re.compile(
    r"^(?:export\s+)?(?:async\s+)?"
    r"(?:func(?:\s+\((?:\w+\s+)?\*?(\w+)\))?|function|type)"
    r"\s+([a-zA-Z_$][\w$]*)\s*(?:[({\[<:=]|(?:struct|interface)\b)"
)


def symbol(header: str) -> str:
    match = DECLARATION.match(header)
    if not match:
        return ""
    receiver, name = match.groups()
    return f"{receiver}.{name}" if receiver else name


def count(rows, root: Path):
    totals = defaultdict(Counter)
    seen = defaultdict(set)
    raw = defaultdict(set)
    retained = defaultdict(set)
    fork_keys = set()
    range_ids = set()
    for row in rows:
        fork = row["project"], row["fork"].casefold()
        if fork in fork_keys or row["id"] in range_ids:
            raise ValueError("require one unique manifest ID per distinct project fork")
        fork_keys.add(fork)
        range_ids.add(row["id"])
        project = row["project"]
        stats = totals[project]
        stats["sample"] += 1
        try:
            identities, patch = evidence(root, row)
            keys = anchors(patch)
        except (ValueError, subprocess.CalledProcessError, subprocess.TimeoutExpired):
            stats["unknown"] += 1
            continue
        # Use the pilot's project-wide first occurrence rule, including
        # identities on skipped descendants so their own children stay grouped.
        related = not seen[project].isdisjoint(identities)
        seen[project].update(identities)
        stats["related"] += related
        if not related:
            stats["with_context"] += bool(keys)
            stats["with_symbol"] += any(symbol(header) for _, header in keys)
        for path, header in keys:
            key = project, path, header
            raw[key].add(row["id"])
            if not related:
                retained[key].add(row["id"])
    return totals, raw, retained


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(f"Usage: {sys.argv[0]} REPOSITORY_ROOT")
    totals, raw, retained = count(ranges(), Path(sys.argv[1]))
    for project, stats in totals.items():
        print(project, *(stats[k] for k in "sample unknown related with_context with_symbol".split()))
    for key, ids in sorted(raw.items()):
        if len(ids) >= 2:
            project, path, header = key
            print(project, path, symbol(header) or "-", len(ids), len(retained[key]),
                  ",".join(sorted(retained[key])), ",".join(sorted(ids - retained[key])) or "-")
