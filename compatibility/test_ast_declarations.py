"""M2 declaration parity tests with real Robot Framework model fixtures."""
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import ast_declarations


class DeclarationProjectionTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)

    def fixture(self, content):
        path = self.root / "sample.robot"
        path.write_text(content, encoding="utf-8")
        return path

    def test_reference_suite_settings(self):
        path = self.fixture("*** Settings ***\nLibrary    Collections\nDocumentation    Demo suite\n")
        actual = ast_declarations.reference_declarations(path)
        self.assertEqual(actual["settings"], [
            {"name": "Library", "arguments": ["Collections"], "line": 2},
            {"name": "Documentation", "arguments": ["Demo suite"], "line": 3}])

    def test_reference_scalar_list_dictionary(self):
        path = self.fixture("*** Variables ***\n${VALUE}    hello\n@{ITEMS}    a    b\n&{MAP}    key=value\n")
        actual = ast_declarations.reference_declarations(path)
        self.assertEqual(actual["variables"], [
            {"name": "${VALUE}", "arguments": ["hello"], "line": 2},
            {"name": "@{ITEMS}", "arguments": ["a", "b"], "line": 3},
            {"name": "&{MAP}", "arguments": ["key=value"], "line": 4}])

    def test_native_settings_variables(self):
        model = {"settings": [{"name": "Library", "arguments": ["Collections"], "line": 2}],
                 "variables": [{"name": "${VALUE}", "arguments": ["hello"], "line": 4}]}
        self.assertEqual(ast_declarations.native_declarations(model)["variables"][0]["name"],
                         "${VALUE}")

    def test_reports_variable_mismatch(self):
        with patch.object(ast_declarations, "reference_declarations", return_value={
                "settings": [], "variables": [{"name": "${VALUE}", "arguments": ["a"], "line": 2}]}):
            result = ast_declarations.compare_declarations(Path("sample.robot"), {
                "settings": [], "variables": [{"name": "${VALUE}", "arguments": ["b"], "line": 2}]})
        self.assertFalse(result["matched"])
        self.assertEqual(result["differences"][0]["path"], "/variables/0/arguments/0")

    def test_native_process_failure_is_mismatch(self):
        with patch.object(ast_declarations.subprocess, "run") as run:
            run.return_value.returncode = 1
            run.return_value.stderr = "bad"
            result = ast_declarations.compare_file(Path("sample.robot"), Path("gorobot"))
        self.assertFalse(result["matched"])
        self.assertEqual(result["exitCode"], 1)

    def test_invalid_native_json_is_mismatch(self):
        with patch.object(ast_declarations.subprocess, "run") as run:
            run.return_value.returncode = 0
            run.return_value.stdout = "{invalid"
            result = ast_declarations.compare_file(Path("sample.robot"), Path("gorobot"))
        self.assertFalse(result["matched"])


if __name__ == "__main__":
    unittest.main()
