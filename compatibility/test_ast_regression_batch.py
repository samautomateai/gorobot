"""Upstream structural AST batch regression tests."""
import hashlib
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import ast_regression_batch


class ASTBatchTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.binary = self.root / "gorobot"
        self.binary.write_bytes(b"native-test-binary-v1")
        (self.root / "testdata").mkdir()
        (self.root / "testdata" / "a.robot").write_text("*** Test Cases ***\nA\n")
        (self.root / "testdata" / "b.robot").write_text("*** Test Cases ***\nB\n")
        self.manifest = {"schema": 1, "revision": "f" * 40, "files": [
            {"path": f"testdata/{name}.robot", "kind": "robot",
             "classification": "fixture-dependency",
             "sha256": hashlib.sha256((self.root / "testdata" / f"{name}.robot").read_bytes()).hexdigest()}
            for name in ("a", "b")
        ]}

    def test_comparison_and_mismatch_count(self):
        with patch.object(ast_regression_batch, "compare", side_effect=[
                {"matched": True, "differences": []},
                {"matched": False, "differences": [{"path": "/tests/0/name"}]}]):
            result = ast_regression_batch.run(self.manifest, self.root, self.binary)
        self.assertEqual((result["matched"], result["mismatched"]), (1, 1))
        self.assertEqual(result["results"][1]["differences"][0]["path"], "/tests/0/name")
        self.assertFalse(result["astParityCertified"])

    def test_resume_only_new_fixture(self):
        with patch.object(ast_regression_batch, "compare", return_value={"matched": True}) as call:
            first = ast_regression_batch.run(self.manifest, self.root, self.binary, limit=1)
            second = ast_regression_batch.run(self.manifest, self.root, self.binary, previous=first)
        self.assertEqual(call.call_count, 2)
        self.assertEqual(second["matched"], 2)

    def test_rejects_modified_manifest(self):
        with patch.object(ast_regression_batch, "compare", return_value={"matched": True}):
            first = ast_regression_batch.run(self.manifest, self.root, self.binary)
        self.manifest["files"][0]["status"] = "changed"
        with self.assertRaisesRegex(ValueError, "does not match"):
            ast_regression_batch.run(self.manifest, self.root, self.binary, previous=first)

    def test_fails_closed_on_fixture_change(self):
        (self.root / "testdata" / "a.robot").write_text("tampered")
        with self.assertRaisesRegex(ValueError, "differs from inventory"):
            ast_regression_batch.run(self.manifest, self.root, self.binary)

    def test_parser_exception_is_reported(self):
        with patch.object(ast_regression_batch, "compare", side_effect=ValueError("bad AST")):
            result = ast_regression_batch.run(self.manifest, self.root, self.binary)
        self.assertEqual(result["mismatched"], 2)
        self.assertEqual(result["results"][0]["error"], "bad AST")

    def test_resume_rejects_rebuilt_native_binary(self):
        with patch.object(ast_regression_batch, "compare", return_value={"matched": True}):
            first = ast_regression_batch.run(self.manifest, self.root, self.binary)
        self.binary.write_bytes(b"native-test-binary-v2")
        with self.assertRaisesRegex(ValueError, "does not match"):
            ast_regression_batch.run(self.manifest, self.root, self.binary, previous=first)

    def test_resume_retries_mismatched_fixtures(self):
        with patch.object(ast_regression_batch, "compare", side_effect=[
                {"matched": False}, {"matched": True}, {"matched": True}]) as call:
            first = ast_regression_batch.run(self.manifest, self.root, self.binary)
            second = ast_regression_batch.run(self.manifest, self.root, self.binary, previous=first)
        self.assertEqual(call.call_count, 3)
        self.assertEqual(second["matched"], 2)

    def test_limit_is_validated(self):
        with self.assertRaises(ValueError):
            ast_regression_batch.run(self.manifest, self.root, self.binary, limit=-1)


if __name__ == "__main__":
    unittest.main()
