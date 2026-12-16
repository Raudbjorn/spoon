import unittest
from pathlib import Path
from unittest.mock import patch

import hotspots
from test_prevalence import diff


class HotspotTest(unittest.TestCase):
    def test_lineage_and_author_overlap(self):
        first = diff("one.go").replace("func X", "func X() {")
        second = first.replace("one.go", "two.go")
        cases = [
            ({"commit1", "author1"}, first + first),
            ({"commit1", "commit2", "author2"}, first),
            ({"commit2", "author3"}, first),  # grandchild
            ({"commit4", "author1"}, first),
            ({"commit5", "author5"}, first + second),
            ValueError("unknown author"),
            ({"commit1", "author1"}, first),  # separate upstream
        ]
        rows = [dict(id=str(i), fork=f"fork-{i}", project="A" if i < 6 else "B") for i in range(7)]
        with patch.object(hotspots, "evidence", side_effect=cases):
            totals, raw, retained = hotspots.count(rows, Path("."))
        key = ("A", "one.go", "func X() {")
        self.assertEqual(len(raw[key]), 5)
        self.assertEqual(retained[key], {"0", "4"})
        self.assertEqual(retained["A", "two.go", key[2]], {"4"})
        self.assertEqual(retained["B", "one.go", key[2]], {"6"})
        self.assertEqual(totals["A"], dict(sample=6, unknown=1, related=3,
                                            with_context=2, with_symbol=2))

    def test_duplicate_manifest_fork(self):
        rows = [dict(id=str(i), fork=name, project="A") for i, name in enumerate(("X", "x"))]
        with patch.object(hotspots, "evidence", return_value=({"one"}, "")):
            with self.assertRaises(ValueError):
                hotspots.count(rows, Path("."))

    def test_declaration_labels_are_conservative(self):
        self.assertEqual(hotspots.symbol("func (e *Event) ParsePayload()"), "Event.ParsePayload")
        self.assertEqual(hotspots.symbol("export async function read(x)"), "read")
        self.assertEqual(hotspots.symbol("var ("), "")
        self.assertEqual(hotspots.symbol("describe('read')"), "")
