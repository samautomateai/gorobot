import unittest
from parser_reference import normalize


class NormalizeTests(unittest.TestCase):
    def test_projection(self):
        self.assertEqual(normalize({"tests": [{"name": "Demo", "kind": "test", "line": 2, "body": []}], "keywords": None}),
                         {"tests": [{"name": "Demo", "kind": "test", "line": 2, "calls": [], "blocks": []}], "keywords": []})

    def test_missing_field(self):
        with self.assertRaises(KeyError):
            normalize({"tests": [{"name": "Demo"}], "keywords": []})
