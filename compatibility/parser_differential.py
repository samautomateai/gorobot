"""Compare pinned Robot Framework parser diagnostics with native GoRobot parsing.

This is a differential diagnostic probe, not full AST equivalence certification.
"""
import argparse
import ast
import json
import subprocess
import sys
from pathlib import Path

from robot.api import get_model


def collect_errors(model) -> list[dict]:
    """Walk the full Robot AST, including nested blocks and invalid statements."""
    errors = []
    for node in ast.walk(model):
        line = getattr(node, "lineno", None)
        for message in getattr(node, "errors", ()) or ():
            errors.append({"line": line, "message": str(message)})
        for token in getattr(node, "tokens", ()) or ():
            message = getattr(token, "error", None)
            if message:
                errors.append({"line": getattr(token, "lineno", line), "message": str(message)})
    return sorted(errors, key=lambda item: (item["line"] or 0, item["message"]))


def reference(path: Path) -> dict:
    errors = collect_errors(get_model(str(path)))
    return {"hasErrors": bool(errors), "errors": errors}


def native(path: Path, executable: Path) -> dict:
    process = subprocess.run([str(executable.resolve()), "parse", str(path.resolve())],
                             capture_output=True, text=True, timeout=30, check=False)
    return {"hasErrors": process.returncode != 0,
            "exitCode": process.returncode, "stderr": process.stderr.strip()}


def compare(path: Path, executable: Path) -> dict:
    ref = reference(path)
    candidate = native(path, executable)
    parity = ref["hasErrors"] == candidate["hasErrors"] and candidate["exitCode"] in (0, 1)
    return {"path": str(path), "reference": ref, "native": candidate,
            "diagnosticParity": parity,
            "nativeExecutionCertified": False}


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("fixtures", nargs="+", type=Path)
    parser.add_argument("--gorobot", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if not args.gorobot.is_file():
        parser.error(f"GoRobot executable not found: {args.gorobot}")
    if any(not path.is_file() for path in args.fixtures):
        parser.error("all fixtures must exist as files")
    results = [compare(p, args.gorobot) for p in args.fixtures]
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps({"schema": 1, "referenceVersion": "7.5.1",
                                      "results": results}, indent=2) + "\n", encoding="utf-8")
    return 0 if all(x["diagnosticParity"] for x in results) else 1


if __name__ == "__main__":
    sys.exit(main())
