"""Strict M2 settings/variables projection against Robot Framework 7.5.1.

Compare semantic names, values and source lines. Unsupported syntax fails closed.
This is a scoped parity gate, not full Robot Framework AST certification.
"""
import argparse
import json
import subprocess
import sys
from pathlib import Path

from robot.api import get_model
from robot.parsing.lexer.tokens import Token

from parser_reference import differences

IGNORED = {Token.SEPARATOR, Token.EOL, Token.EOS, Token.COMMENT, Token.CONTINUATION}
SECTION_TYPES = {"SETTING HEADER": "settings", "VARIABLE HEADER": "variables"}


def reference_declarations(path):
    result = {"settings": [], "variables": []}
    model = get_model(str(path))
    for section in model.sections:
        kind = SECTION_TYPES.get(section.header.type)
        if not kind:
            continue
        for item in section.body:
            errors = getattr(item, "errors", ()) or ()
            if errors:
                raise ValueError(f"unsupported reference syntax at line {item.lineno}: {errors}")
            tokens = [token for token in item.tokens if token.type not in IGNORED]
            if not tokens:
                continue
            if any(token.type == Token.ERROR for token in tokens):
                raise ValueError(f"reference token error at line {item.lineno}")
            result[kind].append({"name": tokens[0].value,
                                 "arguments": [token.value for token in tokens[1:]],
                                 "line": item.lineno})
    return result


def native_declarations(model):
    return {key: [{"name": row["name"], "arguments": row.get("arguments") or [],
                   "line": row["line"]} for row in model.get(key) or []]
            for key in ("settings", "variables")}


def compare_declarations(path, native_model):
    expected = reference_declarations(path)
    actual = native_declarations(native_model)
    diff = differences(expected, actual)
    return {"fixture": str(path), "matched": not diff, "differences": diff,
            "reference": expected, "candidate": actual,
            "scope": "settings-and-variables-v1", "fullASTCertified": False}


def compare_file(path, binary):
    process = subprocess.run([str(binary.resolve()), "parse", str(path.resolve())],
                             capture_output=True, text=True, encoding="utf-8",
                             timeout=30, check=False)
    if process.returncode:
        return {"fixture": str(path), "matched": False,
                "error": "native parse failed", "exitCode": process.returncode,
                "stderr": process.stderr.strip()}
    try:
        return compare_declarations(path, json.loads(process.stdout))
    except (ValueError, KeyError, TypeError) as exc:
        return {"fixture": str(path), "matched": False, "error": str(exc)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("fixtures", nargs="+", type=Path)
    args = parser.parse_args()
    if not args.binary.is_file():
        parser.error("native binary not found")
    if any(not p.is_file() for p in args.fixtures):
        parser.error("fixture not found")
    results = [compare_file(path, args.binary) for path in args.fixtures]
    report = {"schema": 1, "referenceVersion": "7.5.1",
              "scope": "settings-and-variables-v1",
              "matched": sum(item["matched"] is True for item in results),
              "total": len(results), "fullASTCertified": False,
              "nativeExecutionCertified": False, "results": results}
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print(f"Settings/variables AST: {report['matched']}/{report['total']} matched")
    return 0 if results and all(item["matched"] for item in results) else 1


if __name__ == "__main__":
    sys.exit(main())
