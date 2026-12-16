"""Libdoc differential gate: compare keyword names (and argument reprs where
requested) between Robot Framework's libdoc and `gorobot libdoc`.

Usage: python compatibility/libdoc_differential.py --gorobot BIN --output OUT.json NAME[=args] ...
Prefix a NAME with '+' to also compare argument reprs.
"""
from __future__ import annotations

import argparse
import json
import subprocess
import sys
import tempfile
from pathlib import Path


def load(cmd: list[str], out: Path) -> dict:
    proc = subprocess.run(cmd + [str(out)], capture_output=True, text=True, check=False)
    if proc.returncode != 0 or not out.exists():
        raise RuntimeError(f"{cmd[0]} failed: {proc.stdout}{proc.stderr}")
    return json.loads(out.read_text(encoding="utf-8"))


def summary(spec: dict, with_args: bool) -> dict:
    result = {}
    for kw in spec.get("keywords", []):
        result[kw["name"]] = [a["repr"] for a in kw.get("args", [])] if with_args else None
    return result


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--gorobot", required=True)
    parser.add_argument("--output", required=True)
    parser.add_argument("names", nargs="+")
    args = parser.parse_args(argv)
    evidence = {"schema": 1, "libraries": [], "failed": 0}
    with tempfile.TemporaryDirectory() as tmp:
        for i, raw in enumerate(args.names):
            with_args = raw.startswith("+")
            name = raw.lstrip("+")
            try:
                ref = summary(load([sys.executable, "-m", "robot.libdoc", "--format", "JSON", "--specdocformat", "RAW", name], Path(tmp, f"r{i}.json")), with_args)
                nat = summary(load([args.gorobot, "libdoc", "--format", "json", name], Path(tmp, f"n{i}.json")), with_args)
                mismatches = []
                for kw in sorted(set(ref) | set(nat)):
                    if kw not in nat or kw not in ref:
                        mismatches.append({"keyword": kw, "reference": kw in ref, "native": kw in nat})
                    elif ref[kw] != nat[kw]:
                        mismatches.append({"keyword": kw, "reference": ref[kw], "native": nat[kw]})
                entry = {"library": name, "args": with_args, "keywords": len(ref), "mismatches": mismatches, "passed": not mismatches}
            except Exception as exc:  # noqa: BLE001 - evidence must record every failure
                entry = {"library": name, "passed": False, "error": str(exc)}
            evidence["libraries"].append(entry)
            evidence["failed"] += 0 if entry["passed"] else 1
    Path(args.output).parent.mkdir(parents=True, exist_ok=True)
    Path(args.output).write_text(json.dumps(evidence, indent=2) + "\n", encoding="utf-8")
    for e in evidence["libraries"]:
        print(f"[{'PASS' if e['passed'] else 'FAIL'}] {e['library']} ({e.get('keywords', 0)} keywords)")
        for m in e.get("mismatches", []):
            print("    " + json.dumps(m))
        if "error" in e:
            print("    " + e["error"])
    return 0 if evidence["failed"] == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
