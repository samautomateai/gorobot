"""Run structural AST comparisons across a pinned upstream fixture inventory.

This runner reuses the manifest integrity checks and produces bounded mismatch
reports. It deliberately excludes upstream acceptance runners and never treats
an unsupported or failed native parse as an AST match.
"""
import argparse
import json
import subprocess
import sys
from pathlib import Path

from parser_reference import compare
from regression_batch import atomic_json, binary_fingerprint, candidates, inventory_fingerprint


def run(manifest: dict, root: Path, binary: Path, limit: int = 0,
        previous: dict | None = None) -> dict:
    fixtures = candidates(manifest, root)
    if limit < 0:
        raise ValueError("limit must be non-negative")
    if limit:
        fixtures = fixtures[:limit]
    fingerprint = inventory_fingerprint(manifest)
    executable_fingerprint = binary_fingerprint(binary)
    prior = {}
    if previous is not None:
        if (previous.get("schema") != 1 or previous.get("revision") != manifest["revision"]
                or previous.get("root") != str(root.resolve())
                or previous.get("inventoryFingerprint") != fingerprint
                or previous.get("binaryFingerprint") != executable_fingerprint):
            raise ValueError("resume report does not match pinned inventory")
        prior = {item["path"]: item for item in previous["results"]
                 if item.get("matched") is True}
    results = []
    for name, path in fixtures:
        if name in prior:
            results.append(prior[name])
            continue
        try:
            result = compare(path, binary)
            result["path"] = name
        except (OSError, ValueError, TypeError, KeyError, subprocess.SubprocessError) as exc:
            result = {"path": name, "matched": False, "error": str(exc)}
        results.append(result)
    matched = sum(item["matched"] is True for item in results)
    return {"schema": 1, "referenceVersion": "7.5.1",
            "projection": "declarations-calls-blocks-v3",
            "revision": manifest["revision"], "root": str(root.resolve()),
            "inventoryFingerprint": fingerprint,
            "binaryFingerprint": executable_fingerprint, "selected": len(fixtures),
            "matched": matched, "mismatched": len(results) - matched,
            "astParityCertified": False, "nativeExecutionCertified": False,
            "results": results}


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--inventory", required=True, type=Path)
    parser.add_argument("--root", required=True, type=Path)
    parser.add_argument("--gorobot", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--limit", default=0, type=int)
    parser.add_argument("--resume", action="store_true")
    args = parser.parse_args()
    if not args.gorobot.is_file():
        parser.error("native binary does not exist")
    manifest = json.loads(args.inventory.read_text(encoding="utf-8"))
    previous = (json.loads(args.output.read_text(encoding="utf-8"))
                if args.resume and args.output.exists() else None)
    report = run(manifest, args.root, args.gorobot, args.limit, previous)
    atomic_json(args.output, report)
    print(f"Structural AST projection: {report['matched']}/{report['selected']} matched")
    return 0 if report["mismatched"] == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
