"""Tests for the upstream acceptance-pack inventory."""
import tempfile
import unittest
from pathlib import Path

from regression_inventory import classify, inventory, upstream_revision


class RegressionInventoryTests(unittest.TestCase):
    def test_inventory_records_hash_and_explicitly_unconverted_status(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "suite").mkdir()
            (root / "suite/example.robot").write_text("*** Test Cases ***\nExample\n    No Operation\n")
            (root / "suite/helper.resource").write_text("*** Keywords ***\nHelper\n    No Operation\n")
            (root / "notes.txt").write_text("not a fixture")
            data = inventory(root)
            self.assertEqual(data["count"], 2)
            self.assertFalse(data["conversionCertified"])
            self.assertEqual([x["path"] for x in data["files"]], ["suite/example.robot", "suite/helper.resource"])
            self.assertTrue(all(x["status"] == "not-converted" and len(x["sha256"]) == 64 for x in data["files"]))

    def test_revision_required_from_git_checkout(self):
        with tempfile.TemporaryDirectory() as directory:
            with self.assertRaisesRegex(ValueError, "Git checkout"):
                upstream_revision(Path(directory))

    def test_inventory_carries_revision(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "test.robot").write_text("*** Test Cases ***\\nTest\\n    No Operation\\n")
            self.assertEqual(inventory(root, revision="a" * 40)["revision"], "a" * 40)

    def test_classification_keeps_runner_and_data_separate(self):
        self.assertEqual(classify("robot/tags/test_tags.robot"), "reference-runner")
        self.assertEqual(classify("testdata/tags/test_tags.robot"), "fixture-dependency")
        self.assertEqual(classify("testresources/example.resource"), "fixture-dependency")
        self.assertEqual(classify("README.rst"), "review-required")

    def test_rejects_empty_pack(self):
        with tempfile.TemporaryDirectory() as directory:
            with self.assertRaisesRegex(ValueError, "no recognised"):
                inventory(Path(directory))

    def test_rejects_symlinks(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "a.robot").write_text("x")
            (root / "link.robot").symlink_to(root / "a.robot")
            with self.assertRaisesRegex(ValueError, "symlink"):
                inventory(root)


if __name__ == "__main__":
    unittest.main()
