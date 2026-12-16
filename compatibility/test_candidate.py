import sys
import tempfile
import unittest
from pathlib import Path
from candidate import execute


class CandidateTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        root = Path(self.temp.name)
        self.fixture = root / "suite.robot"
        self.fixture.write_text("*** Test Cases ***", encoding="utf-8")
        self.reference = root / "reference.xml"
        self.reference.write_text('<robot><suite name="S"/></robot>', encoding="utf-8")
        self.output = root / "candidate.xml"

    def run_double(self, code, expected=0, timeout=5):
        return execute([sys.executable, "-c", code], self.fixture,
                       self.reference, self.output, expected, timeout)

    def test_match(self):
        result = self.run_double("import pathlib,sys; pathlib.Path(sys.argv[2]).write_text('<robot><suite name=\"S\"/></robot>')")
        self.assertTrue(result["matched"])

    def test_expected_nonzero(self):
        result = self.run_double("import pathlib,sys; pathlib.Path(sys.argv[2]).write_text('<robot><suite name=\"S\"/></robot>'); sys.exit(1)", expected=1)
        self.assertTrue(result["matched"])

    def test_missing_and_stale(self):
        self.output.write_bytes(self.reference.read_bytes())
        self.assertFalse(self.run_double("pass")["matched"])
        self.assertFalse(self.output.exists())

    def test_malformed(self):
        self.assertFalse(self.run_double("import pathlib,sys; pathlib.Path(sys.argv[2]).write_text('<robot')")["matched"])

    def test_mismatch(self):
        self.assertFalse(self.run_double("import pathlib,sys; pathlib.Path(sys.argv[2]).write_text('<robot><suite name=\"different\"/></robot>')")["matched"])

    def test_wrong_exit(self):
        self.assertEqual(self.run_double("raise SystemExit(2)")["error"], "unexpected exit code")

    def test_timeout(self):
        self.assertFalse(self.run_double("import time; time.sleep(5)", timeout=0.1)["matched"])

    def test_protect_reference(self):
        result = execute([sys.executable], self.fixture, self.reference, self.reference, 0)
        self.assertFalse(result["matched"])
        self.assertTrue(self.reference.exists())
