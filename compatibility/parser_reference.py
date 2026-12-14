"""Compare native declaration parsing with the official RF parser."""
import argparse
import json
import subprocess
from pathlib import Path

from robot.api import get_model
from robot.parsing.model.blocks import TestCase, Keyword, TestCaseSection
from robot.parsing.model.statements import KeywordCall
from robot.api.parsing import ModelVisitor


class Calls(ModelVisitor):
    def __init__(self):
        self.items = []

    def visit_KeywordCall(self, node):
        self.items.append({"name": node.keyword, "arguments": list(node.args),
                           "assignments": list(node.assign), "line": node.lineno})


BLOCKS = {"If", "For", "While", "Try", "Group"}


def reference_blocks(body):
    result = []
    for node in body:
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
    return {"name": item.name, "kind": kind, "line": item.lineno, "calls": visitor.items, "blocks": reference_blocks(item.body)}


ROOT = Path(__file__).resolve().parent


def reference(path):
    result = {"tests": [], "keywords": []}
    model = get_model(str(path))
    for section in model.sections:
        for item in section.body:
            if isinstance(item, TestCase):
                kind = "task" if isinstance(section, TestCaseSection) and section.header.type == "TASK HEADER" else "test"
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


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--binary", required=True, type=Path)
    args = p.parse_args()
    results = []
    for path in sorted([*(ROOT / "fixtures").glob("*.robot"), *(ROOT / "parser-fixtures").glob("*.robot")]):
        try:
            expected = reference(path)
            run = subprocess.run([str(args.binary.resolve()), "parse", str(path)],
                                 capture_output=True, text=True, encoding="utf-8",
                                 timeout=30, check=True)
            actual = normalize(json.loads(run.stdout))
            results.append({"fixture": path.name, "matched": expected == actual,
                            "reference": expected, "candidate": actual})
        except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as exc:
            results.append({"fixture": path.name, "matched": False, "error": str(exc)})
    for path in sorted((ROOT / "invalid-parser-fixtures").glob("*.robot")):
        try:
            run = subprocess.run([str(args.binary.resolve()), "parse", str(path)],
                                 capture_output=True, text=True, encoding="utf-8", timeout=30)
            results.append({"fixture": path.name, "scope": "native-negative",
                            "matched": run.returncode == 1 and bool(run.stderr.strip()),
                            "diagnostic": run.stderr})
        except (OSError, subprocess.SubprocessError) as exc:
            results.append({"fixture": path.name, "matched": False, "error": str(exc)})
    out = ROOT / "results"
    out.mkdir(exist_ok=True)
    (out / "parser.json").write_text(json.dumps({"scope": "declarations-calls-blocks-v3", "fixtures": results}, indent=2), encoding="utf-8")
    return 0 if results and all(r["matched"] for r in results) else 1


if __name__ == "__main__":
    raise SystemExit(main())
