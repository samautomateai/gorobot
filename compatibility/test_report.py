import unittest
from report import validate, make_evidence


class ReportTests(unittest.TestCase):
    def setUp(self):
        self.scope = {"reference": "7.5.1", "parserScope": "v3", "fixtures": [{"file": "fixtures/a.robot", "reference": True, "parser": True}]}
        self.reference = [{"fixture": "a", "passed": True}]
        self.parser = {"scope": "v3", "fixtures": [{"fixture": "a.robot", "matched": True}]}

    def test_valid(self):
        self.assertEqual(len(validate(self.scope, self.reference, self.parser)), 2)

    def test_duplicate_scope_declaration(self):
        self.scope["fixtures"].append(dict(self.scope["fixtures"][0]))
        with self.assertRaisesRegex(ValueError, "duplicate fixture"):
            validate(self.scope, self.reference, self.parser)

    def test_empty_scope(self):
        self.scope["fixtures"] = []
        with self.assertRaisesRegex(ValueError, "empty"):
            validate(self.scope, [], {"scope": "v3", "fixtures": []})

    def test_unchecked_scope_fixture(self):
        self.scope["fixtures"][0] = {"file": "fixtures/a.robot"}
        with self.assertRaisesRegex(ValueError, "at least one check"):
            validate(self.scope, self.reference, self.parser)

    def test_missing(self):
        with self.assertRaises(ValueError):
            validate(self.scope, [], self.parser)

    def test_duplicate(self):
        with self.assertRaises(ValueError):
            validate(self.scope, self.reference * 2, self.parser)

    def test_rejects_unsafe_fixture_paths(self):
        for name in ("../outside.robot", "/tmp/outside.robot",
                     "fixtures/../outside.robot", "fixtures/subdir/a.robot",
                     "fixtures/a.txt", "other/a.robot", "fixtures\\\\a.robot"):
            with self.subTest(name=name):
                self.scope["fixtures"][0]["file"] = name
                with self.assertRaisesRegex(ValueError, "unsafe or unsupported"):
                    validate(self.scope, self.reference, self.parser)

    def test_rejects_non_string_path(self):
        self.scope["fixtures"][0]["file"] = None
        with self.assertRaisesRegex(ValueError, "must be strings"):
            validate(self.scope, self.reference, self.parser)

    def test_rejects_non_boolean_scope_flag(self):
        self.scope["fixtures"][0]["reference"] = "false"
        with self.assertRaisesRegex(ValueError, "must be booleans"):
            validate(self.scope, self.reference, self.parser)

    def test_rejects_ambiguous_reference_stems(self):
        self.scope["fixtures"].append({"file": "parser-fixtures/a.robot", "reference": True})
        with self.assertRaisesRegex(ValueError, "ambiguous fixture identities"):
            validate(self.scope, self.reference, self.parser)

    def test_unexpected_reference_fixture(self):
        self.reference.append({"fixture": "unexpected", "passed": True})
        with self.assertRaises(ValueError):
            validate(self.scope, self.reference, self.parser)

    def test_duplicate_parser_fixture(self):
        self.parser["fixtures"].append(dict(self.parser["fixtures"][0]))
        with self.assertRaises(ValueError):
            validate(self.scope, self.reference, self.parser)

    def test_missing_parser_fixture(self):
        self.parser["fixtures"] = []
        with self.assertRaises(ValueError):
            validate(self.scope, self.reference, self.parser)

    def test_parser_mismatch_is_not_a_pass(self):
        self.parser["fixtures"][0]["matched"] = False
        rows = validate(self.scope, self.reference, self.parser)
        self.assertEqual(rows[1], ("parser", "a.robot", False))

    def test_non_boolean_pass_is_not_a_pass(self):
        self.reference[0]["passed"] = 1
        self.parser["fixtures"][0]["matched"] = "true"
        self.assertEqual([row[2] for row in validate(self.scope, self.reference, self.parser)], [False, False])

    def test_rejects_invalid_result_structures(self):
        for reference, parser in (({}, self.parser), (self.reference, []),
                                  (self.reference, {"scope": "v3"})):
            with self.subTest(reference=reference, parser=parser):
                with self.assertRaisesRegex(ValueError, "invalid reference or parser"):
                    validate(self.scope, reference, parser)

    def test_rejects_malformed_result_entries(self):
        for bad in (None, {"fixture": None}, {"fixture": 123}, "a"):
            with self.subTest(bad=bad):
                with self.assertRaisesRegex(ValueError, "malformed fixture evidence"):
                    validate(self.scope, [bad], self.parser)

    def test_missing_parser_scope_fails_closed(self):
        self.parser.pop("scope")
        with self.assertRaisesRegex(ValueError, "unexpected parser scope"):
            validate(self.scope, self.reference, self.parser)

    def test_wrong_scope(self):
        self.parser["scope"] = "wrong"
        with self.assertRaises(ValueError):
            validate(self.scope, self.reference, self.parser)

    def test_failed(self):
        self.reference[0]["passed"] = False
        self.assertFalse(validate(self.scope, self.reference, self.parser)[0][2])

    def test_evidence_exact_sha256(self):
        rows = validate(self.scope, self.reference, self.parser)
        self.scope["nativeExecutionCertified"] = False
        evidence = make_evidence(self.scope, rows, "a" * 64)
        self.assertEqual(evidence["commit"], "a" * 64)
        self.assertEqual(evidence["passed"], 2)
        self.assertFalse(evidence["nativeExecutionCertified"])

    def test_evidence_rejects_missing_or_short_commit(self):
        self.scope["nativeExecutionCertified"] = False
        for commit in (None, "", "a" * 40, "g" * 64):
            with self.subTest(commit=commit), self.assertRaises(ValueError):
                make_evidence(self.scope, [], commit)

    def test_evidence_rejects_native_certification(self):
        self.scope["nativeExecutionCertified"] = True
        with self.assertRaises(ValueError):
            make_evidence(self.scope, [], "a" * 64)
