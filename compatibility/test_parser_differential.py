"""Differential probe unit tests without requiring a Go build."""
import unittest
from pathlib import Path
from unittest.mock import patch

import parser_differential


class ParserDifferentialTests(unittest.TestCase):
    def test_matching_diagnostics(self):
        with patch.object(parser_differential, "reference", return_value={"hasErrors": False, "errors": []}), \
             patch.object(parser_differential, "native", return_value={"hasErrors": False, "exitCode": 0, "stderr": ""}):
            result = parser_differential.compare(Path("sample.robot"), Path("gorobot"))
        self.assertTrue(result["diagnosticParity"])
        self.assertFalse(result["nativeExecutionCertified"])

    def test_mismatch_is_visible(self):
        with patch.object(parser_differential, "reference", return_value={"hasErrors": True, "errors": [{"line": 1}]}), \
             patch.object(parser_differential, "native", return_value={"hasErrors": False, "exitCode": 0, "stderr": ""}):
            result = parser_differential.compare(Path("invalid.robot"), Path("gorobot"))
        self.assertFalse(result["diagnosticParity"])


if __name__ == "__main__":
    unittest.main()
