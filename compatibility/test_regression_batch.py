"""Batch runner safety, classification, reporting and resume tests."""
import hashlib
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import regression_batch


class BatchTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.binary = self.root / "gorobot"
        self.binary.write_bytes(b"native-test-binary-v1")
        (self.root / "testdata").mkdir()
        (self.root / "robot").mkdir()
        (self.root / "testdata" / "valid.robot").write_text("*** Test Cases ***\nExample\n    No Operation\n")
        (self.root / "testdata" / "vars.resource").write_text("*** Variables ***\n${X}    1\n")
        (self.root / "robot" / "runner.robot").write_text("*** Test Cases ***\nRunner\n")
        self.manifest = {"schema": 1, "revision": "a" * 40, "files": [
            {"path": "robot/runner.robot", "classification": "reference-runner", "kind": "robot"},
            {"path": "testdata/valid.robot", "classification": "fixture-dependency", "kind": "robot"},
            {"path": "testdata/vars.resource", "classification": "fixture-dependency", "kind": "resource"},
        ]}
        for item in self.manifest["files"]:
            item["sha256"] = hashlib.sha256((self.root / item["path"]).read_bytes()).hexdigest()

    def test_selects_only_fixture_dependencies(self):
        names = [name for name, _ in regression_batch.candidates(self.manifest, self.root)]
        self.assertEqual(names, ["testdata/valid.robot", "testdata/vars.resource"])

    def test_rejects_parent_traversal(self):
        self.manifest["files"].append({"path": "../outside.robot", "kind": "robot",
                                       "classification": "fixture-dependency"})
        with self.assertRaises(ValueError):
            regression_batch.candidates(self.manifest, self.root)

    def test_rejects_modified_fixture(self):
        (self.root / "testdata" / "valid.robot").write_text("changed")
        with self.assertRaisesRegex(ValueError, "differs from inventory"):
            regression_batch.candidates(self.manifest, self.root)

    def test_rejects_missing_hash(self):
        del self.manifest["files"][1]["sha256"]
        with self.assertRaisesRegex(ValueError, "missing SHA-256"):
            regression_batch.candidates(self.manifest, self.root)

    def test_rejects_duplicate_entries(self):
        self.manifest["files"].append(self.manifest["files"][1].copy())
        with self.assertRaises(ValueError):
            regression_batch.candidates(self.manifest, self.root)

    def test_reports_mismatch_without_certifying_parity(self):
        with patch.object(regression_batch, "compare", side_effect=[
                {"diagnosticParity": True}, {"diagnosticParity": False}]):
            result = regression_batch.run_batch(self.manifest, self.root, self.binary)
        self.assertEqual((result["matched"], result["mismatched"]), (1, 1))
        self.assertFalse(result["astParityCertified"])
        self.assertFalse(result["nativeExecutionCertified"])

    def test_resume_does_not_reexecute_completed_cases(self):
        with patch.object(regression_batch, "compare", return_value={"diagnosticParity": True}) as call:
            first = regression_batch.run_batch(self.manifest, self.root, self.binary, limit=1)
            second = regression_batch.run_batch(self.manifest, self.root, self.binary, previous=first)
        self.assertEqual(call.call_count, 2)
        self.assertEqual(second["selected"], 2)

    def test_resume_rejects_changed_inventory_same_revision(self):
        with patch.object(regression_batch, "compare", return_value={"diagnosticParity": True}):
            first = regression_batch.run_batch(self.manifest, self.root, self.binary, limit=1)
        self.manifest["files"][1]["status"] = "changed"
        with self.assertRaisesRegex(ValueError, "does not match"):
            regression_batch.run_batch(self.manifest, self.root, self.binary, previous=first)

    def test_resume_rejects_other_revision(self):
        with self.assertRaises(ValueError):
            regression_batch.run_batch(self.manifest, self.root, self.binary,
                                       previous={"schema": 1, "revision": "wrong",
                                                 "root": str(self.root), "results": []})

    def test_resume_rejects_rebuilt_native_binary(self):
        with patch.object(regression_batch, "compare", return_value={"diagnosticParity": True}):
            first = regression_batch.run_batch(self.manifest, self.root, self.binary)
        self.binary.write_bytes(b"native-test-binary-v2")
        with self.assertRaisesRegex(ValueError, "does not match"):
            regression_batch.run_batch(self.manifest, self.root, self.binary, previous=first)

    def test_resume_retries_mismatched_fixtures(self):
        with patch.object(regression_batch, "compare", side_effect=[
                {"diagnosticParity": False}, {"diagnosticParity": True}, {"diagnosticParity": True}]) as call:
            first = regression_batch.run_batch(self.manifest, self.root, self.binary)
            second = regression_batch.run_batch(self.manifest, self.root, self.binary, previous=first)
        self.assertEqual(call.call_count, 3)
        self.assertEqual(second["matched"], 2)

    def test_atomic_report_roundtrip(self):
        path = self.root / "reports" / "result.json"
        regression_batch.atomic_json(path, {"schema": 1, "results": []})
        self.assertEqual(json.loads(path.read_text())["schema"], 1)
        self.assertFalse(list(path.parent.glob("*.tmp")))


if __name__ == "__main__":
    unittest.main()
