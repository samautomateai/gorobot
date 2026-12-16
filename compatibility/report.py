"""Generate compatibility evidence; fail closed on missing or duplicate fixtures."""
import json
import os
import re
from html import escape
from pathlib import Path

ROOT = Path(__file__).resolve().parent


def validate(scope, reference, parser):
    fixtures = scope["fixtures"]
    names = [f["file"] for f in fixtures]
    if any(not isinstance(name, str) for name in names):
        raise ValueError("scope: fixture paths must be strings")
    if not names or len(names) != len(set(names)):
        raise ValueError("scope: empty or duplicate fixture declarations")
    allowed_folders = {"fixtures", "parser-fixtures", "invalid-parser-fixtures"}
    for name in names:
        path = Path(name)
        if (path.is_absolute() or len(path.parts) != 2
                or path.parts[0] not in allowed_folders
                or path.suffix != ".robot"
                or any(part in (".", "..") for part in name.replace(chr(92), "/").split("/"))
                or chr(92) in name):
            raise ValueError(f"scope: unsafe or unsupported fixture path: {name!r}")
    if any(type(f.get(kind, False)) is not bool for f in fixtures for kind in ("reference", "parser")):
        raise ValueError("scope: fixture check flags must be booleans")
    if any(not f.get("reference") and not f.get("parser") for f in fixtures):
        raise ValueError("scope: every fixture must declare at least one check")
    reference_names = [Path(f["file"]).stem for f in fixtures if f.get("reference")]
    parser_names = [Path(f["file"]).name for f in fixtures if f.get("parser")]
    if len(reference_names) != len(set(reference_names)) or len(parser_names) != len(set(parser_names)):
        raise ValueError("scope: ambiguous fixture identities")
    expected = {kind: {Path(f["file"]).stem if kind == "reference" else Path(f["file"]).name
                       for f in scope["fixtures"] if f.get(kind)}
                for kind in ("reference", "parser")}
    if not isinstance(reference, list) or not isinstance(parser, dict) or not isinstance(parser.get("fixtures"), list):
        raise ValueError("results: invalid reference or parser evidence structure")
    rows = []
    for kind, items, field in (("reference", reference, "passed"), ("parser", parser["fixtures"], "matched")):
        if any(not isinstance(item, dict) or not isinstance(item.get("fixture"), str) for item in items):
            raise ValueError(f"{kind}: malformed fixture evidence")
        names = [item["fixture"] for item in items]
        if len(names) != len(set(names)) or set(names) != expected[kind]:
            raise ValueError(f"{kind}: missing, duplicate or unexpected fixtures")
        rows.extend((kind, item["fixture"], item.get(field) is True) for item in items)
    if parser.get("scope") != scope["parserScope"]:
        raise ValueError("unexpected parser scope")
    return rows


def make_evidence(scope, rows, commit):
    if not isinstance(commit, str) or re.fullmatch(r"[0-9a-f]{64}", commit) is None:
        raise ValueError("64-character SHA-256 commit required for acceptance evidence")
    if scope["nativeExecutionCertified"] is not False:
        raise ValueError("M1 cannot certify native execution")
    return {
        "schema": 1,
        "commit": commit,
        "referenceVersion": scope["reference"],
        "parserScope": scope["parserScope"],
        "nativeExecutionCertified": False,
        "total": len(rows),
        "passed": sum(ok for _, _, ok in rows),
        "fixtures": [{"kind": kind, "fixture": name, "passed": ok} for kind, name, ok in rows],
    }


def main():
    scope = json.loads((ROOT / "scope.json").read_text(encoding="utf-8"))
    actual = {str(p.relative_to(ROOT).as_posix()) for folder in ("fixtures", "parser-fixtures", "invalid-parser-fixtures") for p in (ROOT / folder).glob("*.robot")}
    if actual != {f["file"] for f in scope["fixtures"]}:
        raise ValueError("fixture inventory differs from repository")
    out = ROOT / "results"
    rows = validate(scope, json.loads((out / "reference.json").read_text(encoding="utf-8")),
                    json.loads((out / "parser.json").read_text(encoding="utf-8")))
    evidence = make_evidence(scope, rows, os.environ.get("GITHUB_SHA"))
    (out / "compatibility-evidence.json").write_text(json.dumps(evidence, indent=2) + "\n", encoding="utf-8")
    body = "".join(f"<tr><td>{escape(kind)}</td><td>{escape(name)}</td><td>{'Pass' if ok else 'Fail'}</td></tr>" for kind, name, ok in rows)
    (out / "compatibility.html").write_text(
        '<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>GoRobot compatibility evidence</title>'
        '<style>body{font:16px system-ui;max-width:960px;margin:40px auto;padding:16px;color:#172033}table{border-collapse:collapse;width:100%}td,th{padding:12px;border-bottom:1px solid #ccc;text-align:left}</style>'
        '<h1>GoRobot compatibility evidence</h1><p>Reference RF 7.5.1; declarations, calls and blocks. Native execution is not certified.</p>'
        f'<p>{sum(ok for _, _, ok in rows)} / {len(rows)} checks passed.</p><table><thead><tr><th>Scope</th><th>Fixture</th><th>Result</th></tr></thead><tbody>{body}</tbody></table></html>',
        encoding="utf-8")
    return 0 if all(ok for _, _, ok in rows) else 1


if __name__ == "__main__":
    raise SystemExit(main())
