"""Structural Robot Framework AST parity: declarations, calls and control blocks.

This compares the declared M2 projection, not the complete Robot Framework AST.
The projection preserves source order and produces actionable JSON-pointer-like
mismatch locations. Unsupported node kinds are not silently certified.
"""
import argparse
import json
import subprocess
import sys
from pathlib import Path

from robot.api import get_model
from robot.api.parsing import ModelVisitor
from robot.parsing.model.blocks import Keyword, TestCase, TestCaseSection
from robot.parsing.model.statements import KeywordCall

BLOCKS = {"If", "For", "While", "Try", "Group"}
SUPPORTED = {"tests", "keywords"}


class Calls(ModelVisitor):
    def __init__(self):
        self.items = []

    def visit_KeywordCall(self, node):
        self.items.append({"name": node.keyword, "arguments": list(node.args),
                           "assignments": list(node.assign), "line": node.lineno})


def reference_blocks(body):
    result = []
    for node in body:
        if isinstance(node, KeywordCall):
            result.append({"kind": "call", "line": node.lineno,
                           "name": node.keyword, "arguments": list(node.args),
                           "assignments": list(node.assign)})
            continue
        if type(node).__name__ not in BLOCKS:
            continue
        entry = {"kind": node.header.type, "line": node.lineno,
                 "body": reference_blocks(node.body), "branches": []}
        branch = getattr(node, "orelse", None) or getattr(node, "next", None)
        while branch is not None:
            entry["branches"].append({"kind": branch.header.type, "line": branch.lineno,
                                      "body": reference_blocks(branch.body)})
            branch = getattr(branch, "orelse", None) or getattr(branch, "next", None)
        result.append(entry)
    return result


def candidate_blocks(nodes):
    result = []
    for node in nodes or []:
        ins = node["instruction"]
        if ins["kind"] == "call":
            result.append({"kind": "call", "line": ins["line"],
                           "name": ins["name"], "arguments": ins.get("arguments") or [],
                           "assignments": ins.get("assignments") or []})
            continue
        if ins["kind"] != "control" or ins["name"] not in {"IF", "FOR", "WHILE", "TRY", "GROUP"}:
            continue
        result.append({"kind": ins["name"], "line": ins["line"],
                       "body": candidate_blocks(node.get("body")),
                       "branches": [{"kind": b["instruction"]["name"],
                                     "line": b["instruction"]["line"],
                                     "body": candidate_blocks(b.get("body"))}
                                    for b in node.get("branches", [])]})
    return result


def declaration(item, kind):
    visitor = Calls()
    visitor.visit(item)
    return {"name": item.name, "kind": kind, "line": item.lineno,
            "calls": visitor.items, "blocks": reference_blocks(item.body)}


def reference(path):
    result = {"tests": [], "keywords": []}
    model = get_model(str(path))
    for section in model.sections:
        for item in section.body:
            if isinstance(item, TestCase):
                kind = ("task" if isinstance(section, TestCaseSection)
                        and section.header.type == "TASK HEADER" else "test")
                result["tests"].append(declaration(item, kind))
            elif isinstance(item, Keyword):
                result["keywords"].append(declaration(item, "keyword"))
    return result


def normalize(model):
    def project(item):
        result = {field: item[field] for field in ("name", "kind", "line")}
        result["calls"] = [
            {"name": call["name"], "arguments": call["arguments"] or [],
             "assignments": call.get("assignments") or [], "line": call["line"]}
            for call in (item["body"] or []) if call["kind"] == "call"
        ]
        result["blocks"] = candidate_blocks(item.get("tree"))
        return result
    return {key: [project(item) for item in (model[key] or [])]
            for key in ("tests", "keywords")}


def differences(expected, actual, path="", limit=100):
    """Return bounded, stable structural differences with exact field paths."""
    output = []

    def walk(left, right, location):
        if len(output) >= limit:
            return
        if type(left) is not type(right):
            output.append({"path": location or "/", "reason": "type",
                           "reference": left, "native": right})
        elif isinstance(left, dict):
            for key in sorted(left.keys() | right.keys()):
                child = location + "/" + key.replace("~", "~0").replace("/", "~1")
                if key not in left or key not in right:
                    output.append({"path": child, "reason": "missing-field",
                                   "reference": left.get(key), "native": right.get(key)})
                else:
                    walk(left[key], right[key], child)
                if len(output) >= limit:
                    break
        elif isinstance(left, list):
            if len(left) != len(right):
                output.append({"path": location or "/", "reason": "length",
                               "reference": len(left), "native": len(right)})
            for i, (a, b) in enumerate(zip(left, right)):
                walk(a, b, f"{location}/{i}")
                if len(output) >= limit:
                    break
        elif left != right:
            output.append({"path": location or "/", "reason": "value",
                           "reference": left, "native": right})

    if limit < 1:
        raise ValueError("limit must be positive")
    walk(expected, actual, path)
    return output


def compare(path, binary):
    expected = reference(path)
    process = subprocess.run([str(binary.resolve()), "parse", str(path.resolve())],
                             capture_output=True, text=True, encoding="utf-8",
                             timeout=30, check=False)
    if process.returncode:
        return {"fixture": str(path), "matched": False, "error": "native parse failed",
                "exitCode": process.returncode, "stderr": process.stderr.strip()}
    try:
        actual = normalize(json.loads(process.stdout))
    except (ValueError, KeyError, TypeError) as exc:
        return {"fixture": str(path), "matched": False, "error": f"invalid native AST: {exc}"}
    diff = differences(expected, actual)
    return {"fixture": str(path), "matched": not diff, "differences": diff,
            "reference": expected, "candidate": actual}


ROOT = Path(__file__).resolve().parent


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--binary", required=True, type=Path)
    p.add_argument("--output", type=Path, default=ROOT / "results" / "parser.json")
    p.add_argument("--fixture", type=Path, action="append",
                   help="specific fixture; repeatable (default: declared parser fixtures)")
    args = p.parse_args()
    if not args.binary.is_file():
        p.error("native binary does not exist")
    paths = (args.fixture if args.fixture else
             sorted([*(ROOT / "fixtures").glob("*.robot"),
                     *(ROOT / "parser-fixtures").glob("*.robot")]))
    results = []
    for path in paths:
        try:
            results.append(compare(path, args.binary))
        except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as exc:
            results.append({"fixture": str(path), "matched": False, "error": str(exc)})
    if not args.fixture:
        for path in sorted((ROOT / "invalid-parser-fixtures").glob("*.robot")):
            try:
                run = subprocess.run([str(args.binary.resolve()), "parse", str(path.resolve())],
                                     capture_output=True, text=True, encoding="utf-8", timeout=30)
                results.append({"fixture": str(path), "scope": "native-negative",
                                "matched": run.returncode == 1 and bool(run.stderr.strip()),
                                "diagnostic": run.stderr})
            except (OSError, subprocess.SubprocessError) as exc:
                results.append({"fixture": str(path), "matched": False, "error": str(exc)})
    if not args.fixture:
        for item in results:
            item["fixture"] = Path(item["fixture"]).name
    report = {"schema": 2, "scope": "declarations-calls-blocks-v3",
              "astParityCertified": False, "nativeExecutionCertified": False,
              "total": len(results), "matched": sum(bool(r["matched"]) for r in results),
              "fixtures": results}
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print(f"AST projection: {report['matched']}/{report['total']} matched")
    return 0 if results and all(r["matched"] for r in results) else 1


if __name__ == "__main__":
    sys.exit(main())
