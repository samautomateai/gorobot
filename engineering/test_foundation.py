import tempfile
import unittest
from pathlib import Path
from check_foundation import REQUIRED, SOURCE_PREFIXES, SOURCE_MANIFEST, check, verify_import_manifest


class FoundationInventoryTests(unittest.TestCase):
    def test_valid_inventory(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            tracked = set(REQUIRED)
            for prefix in SOURCE_PREFIXES:
                name = prefix + "inventory.py"
                tracked.add(name)
            for name in tracked:
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("present", encoding="utf-8")
            self.assertEqual(check(root, tracked), [])
            tracked.remove("LICENSE")
            self.assertIn("not tracked: LICENSE", check(root, tracked))
            tracked.add("LICENSE")
            (root / "LICENSE").unlink()
            self.assertIn("missing working-tree file: LICENSE", check(root, tracked))
            (root / "LICENSE").write_text("", encoding="utf-8")
            self.assertIn("empty required file: LICENSE", check(root, tracked))

    def test_missing_or_empty_tracked_source(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            tracked = {"internal/example.go"}
            self.assertIn("missing tracked source file: internal/example.go", check(root, tracked))
            (root / "internal").mkdir()
            (root / "internal/example.go").write_text("", encoding="utf-8")
            self.assertIn("empty tracked source file: internal/example.go", check(root, tracked))

    def test_case_insensitive_collision(self):
        with tempfile.TemporaryDirectory() as directory:
            problems = check(Path(directory), {"internal/Foo.go", "internal/foo.go"})
            self.assertTrue(any("case-insensitive path collision" in p for p in problems))

    def test_rejects_required_symlink(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "target").write_text("present", encoding="utf-8")
            (root / "LICENSE").symlink_to(root / "target")
            self.assertIn("symlink required file: LICENSE", check(root, {"LICENSE"}))

    def test_source_manifest_absence_is_explicit(self):
        with tempfile.TemporaryDirectory() as directory:
            self.assertIn("baseline absent", verify_import_manifest(Path(directory), set())[0])

    def test_source_manifest_hash_validation(self):
        import hashlib
        import json
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "internal").mkdir()
            (root / "engineering/data").mkdir(parents=True)
            (root / "internal/example.go").write_bytes(b"example")
            digest = hashlib.sha256(b"example").hexdigest()
            (root / SOURCE_MANIFEST).write_text(json.dumps({"schema": 1, "complete": True, "source": "approved archive", "files": {"internal/example.go": digest}}), encoding="utf-8")
            tracked = {SOURCE_MANIFEST, "internal/example.go"}
            self.assertEqual(verify_import_manifest(root, tracked), [])
            (root / "internal/example.go").write_bytes(b"modified")
            self.assertIn("hash mismatch", verify_import_manifest(root, tracked)[0])

    def test_source_manifest_rejects_bad_hash(self):
        import json
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "engineering/data").mkdir(parents=True)
            (root / SOURCE_MANIFEST).write_text(json.dumps({"schema": 1, "files": {"internal/example.go": "not-a-hash"}}), encoding="utf-8")
            self.assertTrue(any("invalid entry" in problem for problem in verify_import_manifest(root, {SOURCE_MANIFEST})))

    def test_manifest_requires_completeness_and_provenance(self):
        import json
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "engineering/data").mkdir(parents=True)
            (root / SOURCE_MANIFEST).write_text(json.dumps({"schema": 1, "files": {"internal/a.go": "a" * 64}}), encoding="utf-8")
            problems = verify_import_manifest(root, {SOURCE_MANIFEST})
            self.assertTrue(any("complete=true" in p for p in problems))
            self.assertTrue(any("source provenance" in p for p in problems))

    def test_manifest_rejects_unlisted_source(self):
        import json
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "engineering/data").mkdir(parents=True)
            (root / SOURCE_MANIFEST).write_text(json.dumps({"schema": 1, "complete": True, "source": "archive", "files": {"internal/a.go": "a" * 64}}), encoding="utf-8")
            problems = verify_import_manifest(root, {SOURCE_MANIFEST, "internal/a.go", "internal/b.go"})
            self.assertTrue(any("undeclared tracked sources" in p for p in problems))

    def test_missing_source_root(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            tracked = set(REQUIRED)
            for name in tracked:
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("present", encoding="utf-8")
            self.assertIn("no tracked Go/Python source: internal/", check(root, tracked))


if __name__ == "__main__":
    unittest.main()
