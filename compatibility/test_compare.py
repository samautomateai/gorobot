import tempfile
import unittest
from pathlib import Path

from compare import compare


class CompareTests(unittest.TestCase):
    def test_semantics(self):
        with tempfile.TemporaryDirectory() as tmp:
            a, b = Path(tmp) / "a.xml", Path(tmp) / "b.xml"
            template = '<robot><suite name="S"><test name="T"><kw name="Log"><arg>{}</arg><status status="PASS" elapsed="{}"/></kw><status status="{}"/></test></suite></robot>'
            a.write_text(template.format("hello", 1, "PASS"), encoding="utf-8")
            for arg, elapsed, status, expected in [
                ("hello", 2, "PASS", True),
                ("changed", 1, "PASS", False),
                ("hello", 1, "FAIL", False),
            ]:
                b.write_text(template.format(arg, elapsed, status), encoding="utf-8")
                self.assertEqual(compare(a, b)["matched"], expected)

    def test_invalid_root(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "invalid.xml"
            p.write_text("<other/>", encoding="utf-8")
            with self.assertRaises(ValueError):
                compare(p, p)


if __name__ == "__main__":
    unittest.main()
