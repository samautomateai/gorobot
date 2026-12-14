"""Run official reference fixtures and record actual results."""
import json
import subprocess
import sys
from pathlib import Path
from xml.etree import ElementTree

ROOT = Path(__file__).resolve().parent
CASES = {"smoke": (1, ["PASS", "FAIL"]), "control": (0, ["PASS", "PASS"]), "variables": (0, ["PASS", "PASS"])}


def main():
    out = ROOT / "results"
    out.mkdir(exist_ok=True)
    results = []
    for name, (expected_code, expected_statuses) in CASES.items():
        xml = out / f"{name}.xml"
        xml.unlink(missing_ok=True)
        cmd = [sys.executable, "-m", "robot", "--output", str(xml), "--log", "NONE", "--report", "NONE", str(ROOT / "fixtures" / f"{name}.robot")]
        try:
            run = subprocess.run(cmd, timeout=120, check=False)
            statuses = [test.find("status").get("status") for test in ElementTree.parse(xml).findall(".//test")]
            results.append({"fixture": name, "exit_code": run.returncode, "statuses": statuses, "passed": run.returncode == expected_code and statuses == expected_statuses})
        except (OSError, subprocess.TimeoutExpired, ElementTree.ParseError, AttributeError) as exc:
            results.append({"fixture": name, "passed": False, "error": str(exc)})
    (out / "reference.json").write_text(json.dumps(results, indent=2), encoding="utf-8")
    return 0 if all(r["passed"] for r in results) else 1


if __name__ == "__main__":
    sys.exit(main())
