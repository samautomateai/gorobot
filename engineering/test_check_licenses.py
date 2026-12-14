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

    def test_exact_action(self):
        evidence = [{"repository": "actions/a", "ref": "abc", "license": "MIT"}]
        package = {"name": "actions/a", "versionInfo": "abc", "externalRefs": [{"referenceType": "purl", "referenceLocator": "pkg:github/actions/a@abc"}]}
        self.assertEqual(check({"packages": [package]}, evidence), [])
        package["versionInfo"] = "def"
        self.assertTrue(check({"packages": [package]}, evidence))
    def test_explicit_rejection_not_overridden(self):
        package = {"name": "robotframework", "versionInfo": "7.5.1", "licenseDeclared": "GPL-3.0-only"}
        self.assertTrue(check({"packages": [package]}, robot_license="Apache-2.0"))
