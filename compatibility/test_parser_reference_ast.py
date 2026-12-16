"""Structural AST comparison unit tests (pinned RF imported by reference harness)."""
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import parser_reference


class StructuralASTTests(unittest.TestCase):
    def test_nested_call_projection(self):
        native = [{"instruction": {"kind": "control", "name": "IF", "line": 2},
                   "body": [{"instruction": {"kind": "call", "name": "Log",
                                            "line": 3, "arguments": ["hello"],
                                            "assignments": []}}],
                   "branches": [{"instruction": {"kind": "control", "name": "ELSE", "line": 4},
                                 "body": [{"instruction": {"kind": "call", "name": "Fail",
                                                          "line": 5, "arguments": ["bad"]}}]}]}]
        result = parser_reference.candidate_blocks(native)
        self.assertEqual(result[0]["body"][0]["name"], "Log")
        self.assertEqual(result[0]["branches"][0]["body"][0]["name"], "Fail")
        self.assertEqual(result[0]["branches"][0]["body"][0]["arguments"], ["bad"])

    def test_nested_call_mismatch_path(self):
        native = [{"kind": "IF", "body": [{"kind": "call", "name": "Log"}]}]
        reference = [{"kind": "IF", "body": [{"kind": "call", "name": "Fail"}]}]
        self.assertEqual(parser_reference.differences(reference, native)[0]["path"],
                         "/0/body/0/name")

    def test_equal_nested_structure(self):
        expected = {"tests": [{"name": "Demo", "calls": [{"name": "Log", "line": 3}]}]}
        self.assertEqual(parser_reference.differences(expected, expected), [])

    def test_reports_precise_nested_call_mismatch(self):
        left = {"tests": [{"calls": [{"name": "Log", "arguments": ["a"]}]}]}
        right = {"tests": [{"calls": [{"name": "Fail", "arguments": ["b"]}]}]}
        diff = parser_reference.differences(left, right)
        self.assertEqual([x["path"] for x in diff],
                         ["/tests/0/calls/0/arguments/0", "/tests/0/calls/0/name"])

    def test_missing_field_and_length(self):
        diff = parser_reference.differences({"tests": [1, 2], "keywords": []},
                                            {"tests": [1], "settings": []})
        self.assertEqual({x["reason"] for x in diff}, {"missing-field", "length"})

    def test_type_mismatch(self):
        self.assertEqual(parser_reference.differences({"x": []}, {"x": {}})[0]["reason"],
                         "type")

    def test_diff_limit(self):
        self.assertEqual(len(parser_reference.differences([0, 0, 0], [1, 1, 1], limit=2)), 2)
        with self.assertRaises(ValueError):
            parser_reference.differences([], [], limit=0)

    def test_candidate_normalization_preserves_order(self):
        model = {"tests": [{"name": "Demo", "kind": "test", "line": 2,
                            "body": [{"kind": "setting", "name": "[Tags]", "line": 3},
                                     {"kind": "call", "name": "Log", "line": 4,
                                      "arguments": ["x"], "assignments": []}],
                            "tree": []}], "keywords": []}
        result = parser_reference.normalize(model)
        self.assertEqual(result["tests"][0]["calls"],
                         [{"name": "Log", "line": 4, "arguments": ["x"], "assignments": []}])

    def test_native_process_failure_is_not_ast_match(self):
        with patch.object(parser_reference, "reference", return_value={"tests": [], "keywords": []}), \
             patch.object(parser_reference.subprocess, "run") as run:
            run.return_value.returncode = 1
            run.return_value.stderr = "parse failed"
            result = parser_reference.compare(Path("sample.robot"), Path("gorobot"))
        self.assertFalse(result["matched"])
        self.assertEqual(result["exitCode"], 1)

    def test_invalid_native_json_is_failure(self):
        with patch.object(parser_reference, "reference", return_value={"tests": [], "keywords": []}), \
             patch.object(parser_reference.subprocess, "run") as run:
            run.return_value.returncode = 0
            run.return_value.stdout = "not-json"
            result = parser_reference.compare(Path("sample.robot"), Path("gorobot"))
        self.assertFalse(result["matched"])
        self.assertIn("invalid native AST", result["error"])


if __name__ == "__main__":
    unittest.main()
