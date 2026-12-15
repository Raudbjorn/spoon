"""Score a per-fork assignment for each labelled diff hunk, in Git diff order."""

import csv
import json
import sys
from collections import Counter
from pathlib import Path
from statistics import mean


def gold():
    with Path(__file__).with_name("gold.tsv").open(encoding="utf-8", newline="") as f:
        rows = list(csv.DictReader(f, delimiter="\t"))
    if len({r["id"] for r in rows}) != len(rows) or len({r["head"] for r in rows}) != len(rows):
        raise ValueError("duplicate range")
    for row in rows:
        units = row["units"]
        if (not len(units) == len(row["files"]) == len(row["roles"])
                or set(row["roles"]) - set("STCDGLX") or row["split"] not in ("dev", "test")
                or not any(u.isupper() for u in units)
                or any(u not in "ABCDE?-" for u in units) or not row["rationale"]):
            raise ValueError(f"invalid annotation {row['id']}")
    return rows


def score(row, predicted):
    """B-cubed precision, recall and F1 for a single fork."""
    if len(predicted) != len(row["units"]):
        raise ValueError(f"incomplete prediction for {row['id']}")
    pairs = [(u, v) for u, v in zip(row["units"], predicted) if u not in "?-"]
    actual = Counter(u for u, _ in pairs)
    proposed = Counter(v for _, v in pairs)
    common = Counter(pairs)
    precision = mean(common[u, v] / proposed[v] for u, v in pairs)
    recall = mean(common[u, v] / actual[u] for u, v in pairs)
    return precision, recall, 2 * precision * recall / (precision + recall)


def validate(predictions):
    if not isinstance(predictions, dict):
        raise ValueError("provide a JSON object indexed by range ID")
    for key, groups in predictions.items():
        if not isinstance(groups, list) or any(
            type(group) not in (int, str) or (isinstance(group, str) and not group.strip())
            for group in groups
        ):
            raise ValueError(f"expected an array of integer or nonempty string group IDs for {key}")
    return predictions


def report(rows, name, predictions):
    if set(predictions) != {r["id"] for r in rows}:
        raise ValueError("predictions must cover the exact set of ranges")
    for split in ("dev", "test"):
        results = [score(r, predictions[r["id"]]) for r in rows if r["split"] == split]
        print(name, split, len(results), *(f"{mean(metric):.4f}" for metric in zip(*results)))


if __name__ == "__main__":
    rows = gold()
    report(rows, "single", {r["id"]: "A" * len(r["files"]) for r in rows})
    report(rows, "file", {r["id"]: r["files"] for r in rows})
    if len(sys.argv) > 1:
        report(rows, "candidate", validate(json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))))
