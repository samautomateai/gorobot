"""Settings and variable declaration projection tests."""
import unittest
from pathlib import Path
from unittest.mock import patch

import ast_declarations


class DeclarationProjectionTests(unittest.TestCase):
    def test_native_settings_variables(self):
        model = {"settings": [{"name": "Library", "arguments": ["Collections"], "line": 2}],
                 "variables": [{"name": "${VALUE}", "arguments": ["hello"], "line": 4}],
                 "tests": []}
        self.assertEqual(ast_declarations.native_declarations(model), {
            "settings": [{"name": "Library", "arguments": ["Collections"], "line": 2}],
            "variables": [{"name": "${VALUE}", "arguments": ["hello"], "line": 4}]})

    def test_empty_arrays(self):
        self.assertEqual(ast_declarations.native_declarations({}),
                         {"settings": [], "variables": []})

    def test_reports_variable_mismatch(self):
        with patch.object(ast_declarations, "reference_declarations", return_value={
                "settings": [], "variables": [{"name": "${VALUE}", "arguments": ["a"], "line": 2}]}):
            result = ast_declarations.compare_declarations(Path("sample.robot"), {
                "settings": [], "variables": [{"name": "${VALUE}", "arguments": ["b"], "line": 2}]})
        self.assertFalse(result["matched"])
        self.assertEqual(result["differences"][0]["path"], "/variables/0/arguments/0")
        self.assertFalse(result["fullASTCertified"])

    def test_matching_projection(self):
        with patch.object(ast_declarations, "reference_declarations", return_value={
                "settings": [], "variables": []}):
            result = ast_declarations.compare_declarations(Path("sample.robot"), {})
        self.assertTrue(result["matched"])


if __name__ == "__main__":
    unittest.main()
