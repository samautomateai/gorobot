"""Corpus mismatch classification contracts."""
import unittest

from corpus_categories import category_for, summarise


class CorpusCategoriesTests(unittest.TestCase):
    def test_multiple_categories_and_source_line(self):
        item = {"matched": False, "differences": [
            {"path": "/tests/0/calls/0/name"},
            {"path": "/tests/0/blocks/0/body/0/name"},
            {"path": "/tests/0/line"}]}
        self.assertEqual(category_for(item), ["keyword-calls", "nested-control-flow", "source-position"])

    def test_parse_failure(self):
        self.assertEqual(category_for({"error": "native parse failed", "exitCode": 1}), ["native-parse"])

    def test_aggregate_counts_are_per_fixture(self):
        report = {"revision": "abc", "binaryFingerprint": "def", "selected": 2,
                  "matched": 1, "mismatched": 1, "results": [
                      {"path": "a.robot", "matched": True},
                      {"path": "b.robot", "matched": False,
                       "differences": [{"path": "/tests/0/calls/0/name"},
                                       {"path": "/tests/0/calls/1/name"}]}]}
        result = summarise(report)
        self.assertEqual([(x["category"], x["fixtures"]) for x in result["categories"]],
                         [("keyword-calls", 1), ("matched", 1)])


if __name__ == "__main__":
    unittest.main()
