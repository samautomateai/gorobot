"""Differential probe unit tests without requiring a Go build."""
import ast
import unittest
from pathlib import Path
from unittest.mock import patch

import parser_differential


class ParserDifferentialTests(unittest.TestCase):
    def test_nested_ast_errors_are_collected(self):
        class Child(ast.AST):
            _fields = ()
            lineno = 7
            errors = ["unexpected END"]

        class Root(ast.AST):
            _fields = ("child",)
            child = Child()

        self.assertEqual(parser_differential.collect_errors(Root()),
                         [{"line": 7, "message": "unexpected END"}])

    def test_reference_walks_nested_ast(self):
        class Child(ast.AST):
            _fields = ()
            lineno = 4
            errors = ["invalid syntax"]

        class Root(ast.AST):
            _fields = ("child",)
            child = Child()

        with patch.object(parser_differential, "get_model", return_value=Root()):
            result = parser_differential.reference(Path("fixture.robot"))
        self.assertTrue(result["hasErrors"])
        self.assertEqual(result["errors"][0]["line"], 4)


    def test_matching_diagnostics(self):
        with patch.object(parser_differential, "reference", return_value={"hasErrors": False, "errors": []}), \
             patch.object(parser_differential, "native", return_value={"hasErrors": False, "exitCode": 0, "stderr": ""}):
            result = parser_differential.compare(Path("sample.robot"), Path("gorobot"))
        self.assertTrue(result["diagnosticParity"])
        self.assertFalse(result["nativeExecutionCertified"])

    def test_native_usage_error_is_not_treated_as_parser_parity(self):
        with patch.object(parser_differential, "reference", return_value={"hasErrors": True, "errors": []}), \
             patch.object(parser_differential, "native", return_value={"hasErrors": True, "exitCode": 2, "stderr": "usage error"}):
            result = parser_differential.compare(Path("invalid.robot"), Path("gorobot"))
        self.assertFalse(result["diagnosticParity"])

    def test_mismatch_is_visible(self):
        with patch.object(parser_differential, "reference", return_value={"hasErrors": True, "errors": [{"line": 1}]}), \
             patch.object(parser_differential, "native", return_value={"hasErrors": False, "exitCode": 0, "stderr": ""}):
            result = parser_differential.compare(Path("invalid.robot"), Path("gorobot"))
        self.assertFalse(result["diagnosticParity"])


if __name__ == "__main__":
    unittest.main()
