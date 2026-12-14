"""Compare pinned Robot Framework parser diagnostics with native GoRobot parsing.

This is a differential diagnostic probe, not full AST equivalence certification.
"""
import argparse
import json
import subprocess
import sys
from pathlib import Path

from robot.api import get_model


def reference(path: Path) -> dict:
    model = get_model(str(path))
    errors = []
    for node in model:
        for token in getattr(node, "tokens", ()):
            if getattr(token, "error", None):
                errors.append({"line": token.lineno, "message": token.error})
    return {"hasErrors": bool(errors), "errors": errors}


def native(path: Path, executable: Path) -> dict:
    process = subprocess.run([str(executable), "parse", str(path)],
                             capture_output=True, text=True, timeout=30, check=False)
    return {"hasErrors": process.returncode != 0,
            "exitCode": process.returncode, "stderr": process.stderr.strip()}


def compare(path: Path, executable: Path) -> dict:
    ref = reference(path)
    candidate = native(path, executable)
    return {"path": str(path), "reference": ref, "native": candidate,
            "diagnosticParity": ref["hasErrors"] == candidate["hasErrors"],
            "nativeExecutionCertified": False}


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("fixtures", nargs="+", type=Path)
    parser.add_argument("--gorobot", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    results = [compare(p, args.gorobot) for p in args.fixtures]
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps({"schema": 1, "referenceVersion": "7.5.1",
                                      "results": results}, indent=2) + "\n", encoding="utf-8")
    return 0 if all(x["diagnosticParity"] for x in results) else 1


if __name__ == "__main__":
    sys.exit(main())
