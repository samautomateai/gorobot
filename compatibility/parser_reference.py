"""Compare native declaration parsing with the official RF parser."""
import argparse
import json
import subprocess
from pathlib import Path

from robot.api import get_model
from robot.parsing.model.blocks import TestCase, Keyword, TestCaseSection

ROOT = Path(__file__).resolve().parent


def reference(path):
    result = {"tests": [], "keywords": []}
    model = get_model(str(path))
    for section in model.sections:
        for item in section.body:
            if isinstance(item, TestCase):
                kind = "task" if isinstance(section, TestCaseSection) and section.header.type == "TASK HEADER" else "test"
                result["tests"].append({"name": item.name, "kind": kind, "line": item.lineno})
            elif isinstance(item, Keyword):
                result["keywords"].append({"name": item.name, "kind": "keyword", "line": item.lineno})
    return result


def normalize(model):
    return {key: [{field: item[field] for field in ("name", "kind", "line")}
                  for item in (model[key] or [])] for key in ("tests", "keywords")}


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--binary", required=True, type=Path)
    args = p.parse_args()
    results = []
    for path in sorted((ROOT / "fixtures").glob("*.robot")):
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
    out = ROOT / "results"
    out.mkdir(exist_ok=True)
    (out / "parser.json").write_text(json.dumps({"scope": "declarations-v1", "fixtures": results}, indent=2), encoding="utf-8")
    return 0 if results and all(r["matched"] for r in results) else 1


if __name__ == "__main__":
    raise SystemExit(main())
