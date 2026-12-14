import tempfile
import unittest
from pathlib import Path

import execution_differential as ed

XML = """<?xml version="1.0" encoding="UTF-8"?>
<robot><suite id="s1" name="Top"><suite id="s1-s1" name="Child">
<test id="s1-s1-t1" name="T"><tag>b</tag><tag>a</tag><status status="FAIL">boom</status></test>
<status status="FAIL"/></suite><status status="FAIL"/></suite></robot>
"""


class ExecutionDifferentialTests(unittest.TestCase):
    def test_collect_reads_nested_tests_and_suites(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp, "out.xml")
            path.write_text(XML, encoding="utf-8")
            res = ed.collect(path)
        self.assertEqual(res["Top.Child.T"], {"status": "FAIL", "message": "boom", "tags": ["a", "b"]})
        self.assertEqual(res["Top (suite)"]["status"], "FAIL")

    def test_compare_reports_field_and_missing_mismatches(self):
        ref = {"A": {"status": "PASS", "message": "", "tags": []}, "B": {"status": "PASS", "message": "", "tags": []}}
        nat = {"A": {"status": "FAIL", "message": "x", "tags": []}}
        mism = ed.compare(ref, nat)
        self.assertIn({"test": "A", "field": "status", "reference": "PASS", "native": "FAIL"}, mism)
        self.assertTrue(any(m.get("reason") == "missing" for m in mism))
        self.assertEqual(ed.compare(ref, ref), [])


if __name__ == "__main__":
    unittest.main()
