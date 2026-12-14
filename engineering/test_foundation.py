import tempfile
import unittest
from pathlib import Path
from check_foundation import REQUIRED, SOURCE_PREFIXES, check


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
