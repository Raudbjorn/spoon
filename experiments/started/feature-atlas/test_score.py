import unittest

from score import gold, score, validate


class ScoreTest(unittest.TestCase):
    def test_partition_invariance_and_exclusions(self):
        row = {"id": "x", "units": "AAB?-"}
        self.assertEqual(score(row, [5, 5, 7, 7, 5]), (1, 1, 1))
        self.assertAlmostEqual(score(row, "AAAAA")[0], 5 / 9)
        self.assertAlmostEqual(score(row, "ABCDE")[1], 2 / 3)
        with self.assertRaises(ValueError):
            score(row, "AA")

    def test_json_assignments(self):
        for bad in ({"0": "same"}, [None], [False], [1.2], [""], ["  "], "AA", [[0]]):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                validate({"000": bad})
        self.assertEqual(validate({"000": [1, "A"]}), {"000": [1, "A"]})

    def test_gold(self):
        rows = gold()
        self.assertEqual(len(rows), 26)
        for row in rows:
            self.assertEqual(score(row, row["units"]), (1, 1, 1))
