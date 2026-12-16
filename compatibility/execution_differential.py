"""Execution differential gate: run fixtures on reference Robot Framework and
on the native GoRobot binary, then compare per-test status and message.

Usage:
    python compatibility/execution_differential.py --gorobot BIN --output OUT.json PATH...

Each PATH (file or directory suite) is executed by both engines. The gate
fails when any test differs in status or message, or when the set of tests
differs. Evidence is written as JSON for CI artefacts.
"""
from __future__ import annotations

import argparse
import json
import subprocess
import sys
import tempfile
import xml.etree.ElementTree as ET
from pathlib import Path


def collect(xml_path: Path) -> dict[str, dict[str, str]]:
    """Return {test long name: {status, message, tags}} from an output.xml."""
    root = ET.parse(xml_path).getroot()
    results: dict[str, dict[str, str]] = {}

    def walk(suite: ET.Element, prefix: str) -> None:
        name = suite.get("name", "")
        long = f"{prefix}.{name}" if prefix else name
        for child in suite:
            if child.tag == "suite":
                walk(child, long)
            elif child.tag == "test":
                status = child.find("status")
                tags = sorted(t.text or "" for t in child.findall("tag"))
                results[f"{long}.{child.get('name')}"] = {
                    "status": status.get("status") if status is not None else "",
                    "message": (status.text or "") if status is not None else "",
                    "tags": tags,
                }
        suite_status = suite.find("status")
        results[f"{long} (suite)"] = {
            "status": suite_status.get("status") if suite_status is not None else "",
            "message": (suite_status.text or "") if suite_status is not None else "",
            "tags": [],
        }

    top = root.find("suite")
    if top is not None:
        walk(top, "")
    return results


def run_reference(path: Path, out: Path, extra: list[str] | None = None) -> int:
    cmd = [sys.executable, "-m", "robot", "--output", str(out), "--log", "NONE", "--report", "NONE",
           "--consolewidth", "78", *(extra or []), str(path)]
    return subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, check=False).returncode


def run_native(binary: str, path: Path, out: Path, extra: list[str] | None = None) -> int:
    cmd = [binary, "run", "--output", str(out), "--log", "NONE", "--report", "NONE", *(extra or []), str(path)]
    return subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, check=False).returncode


def compare(reference: dict, native: dict) -> list[dict]:
    mismatches = []
    for name in sorted(set(reference) | set(native)):
        ref, nat = reference.get(name), native.get(name)
        if ref is None or nat is None:
            mismatches.append({"test": name, "reference": ref, "native": nat, "reason": "missing"})
            continue
        for field in ("status", "message", "tags"):
            if ref[field] != nat[field]:
                mismatches.append({"test": name, "field": field, "reference": ref[field], "native": nat[field]})
    return mismatches


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--gorobot", required=True)
    parser.add_argument("--output", required=True)
    parser.add_argument("--option", action="append", default=[],
                        help="extra command line option passed to both engines (repeatable)")
    parser.add_argument("paths", nargs="+")
    args = parser.parse_args(argv)
    evidence = {"schema": 1, "fixtures": [], "passed": 0, "failed": 0}
    with tempfile.TemporaryDirectory() as tmp:
        for i, p in enumerate(args.paths):
            path = Path(p)
            ref_xml, nat_xml = Path(tmp, f"ref{i}.xml"), Path(tmp, f"nat{i}.xml")
            ref_rc = run_reference(path, ref_xml, args.option)
            nat_rc = run_native(args.gorobot, path, nat_xml, args.option)
            entry = {"fixture": path.as_posix(), "options": args.option, "referenceRc": ref_rc, "nativeRc": nat_rc}
            if not ref_xml.exists() or not nat_xml.exists():
                entry["passed"] = False
                entry["error"] = "output.xml missing"
            else:
                ref, nat = collect(ref_xml), collect(nat_xml)
                mism = compare(ref, nat)
                if ref_rc != nat_rc:
                    mism.append({"test": "(exit code)", "reference": ref_rc, "native": nat_rc})
                entry["tests"] = len([k for k in ref if not k.endswith("(suite)")])
                entry["mismatches"] = mism
                entry["passed"] = not mism
            evidence["fixtures"].append(entry)
            evidence["passed" if entry["passed"] else "failed"] += 1
    Path(args.output).parent.mkdir(parents=True, exist_ok=True)
    Path(args.output).write_text(json.dumps(evidence, indent=2) + "\n", encoding="utf-8")
    for f in evidence["fixtures"]:
        mark = "PASS" if f["passed"] else "FAIL"
        print(f"[{mark}] {f['fixture']} ({f.get('tests', 0)} tests)")
        for m in f.get("mismatches", []):
            print("    " + json.dumps(m))
    return 0 if evidence["failed"] == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
