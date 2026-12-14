import unittest
from check_licenses import check

class LicenseTests(unittest.TestCase):
    def test_allowed(self):
        self.assertEqual(check({"packages": [{"name": "a", "licenseDeclared": "MIT"}]}), [])
    def test_unknown_and_copyleft(self):
        self.assertEqual(len(check({"packages": [{"name": "a"}, {"name": "b", "licenseDeclared": "GPL-3.0-only"}]})), 2)
    def test_empty(self):
        with self.assertRaises(ValueError):
            check({"packages": []})
