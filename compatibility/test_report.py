import unittest
from report import validate


class ReportTests(unittest.TestCase):
    def setUp(self):
        self.scope = {"parserScope": "v3", "fixtures": [{"file": "fixtures/a.robot", "reference": True, "parser": True}]}
        self.reference = [{"fixture": "a", "passed": True}]
        self.parser = {"scope": "v3", "fixtures": [{"fixture": "a.robot", "matched": True}]}

    def test_valid(self):
        self.assertEqual(len(validate(self.scope, self.reference, self.parser)), 2)

    def test_missing(self):
        with self.assertRaises(ValueError):
            validate(self.scope, [], self.parser)

    def test_duplicate(self):
        with self.assertRaises(ValueError):
            validate(self.scope, self.reference * 2, self.parser)

    def test_wrong_scope(self):
        self.parser["scope"] = "wrong"
        with self.assertRaises(ValueError):
            validate(self.scope, self.reference, self.parser)

    def test_failed(self):
        self.reference[0]["passed"] = False
        self.assertFalse(validate(self.scope, self.reference, self.parser)[0][2])
