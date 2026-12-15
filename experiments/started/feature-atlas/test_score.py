import unittest

from score import gold, score


class ScoreTest(unittest.TestCase):
    def test_partition_invariance_and_exclusions(self):
        row = {"id": "x", "units": "AAB?-"}
        self.assertEqual(score(row, [5, 5, 7, 7, 5]), (1, 1, 1))
        self.assertAlmostEqual(score(row, "AAAAA")[0], 5 / 9)
        self.assertAlmostEqual(score(row, "ABCDE")[1], 2 / 3)
        with self.assertRaises(ValueError):
            score(row, "AA")

    def test_gold(self):
        rows = gold()
        self.assertEqual(len(rows), 26)
        for row in rows:
            self.assertEqual(score(row, row["units"]), (1, 1, 1))
