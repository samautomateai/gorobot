"""Inventory an upstream Robot Framework acceptance pack without changing fixtures.

The upstream checkout is supplied by the operator; no network fetch is performed.
A manifest is a conversion backlog, not evidence of GoRobot parser parity.
"""
import argparse
import hashlib
import json
import subprocess
from pathlib import Path

EXTENSIONS = {".robot", ".resource", ".tsv", ".rst"}


def classify(path: str) -> str:
    """Conservative routing, not a claim of native compatibility."""
    parts = path.lower().split("/")
    if "testdata" in parts or "testresources" in parts or "resources" in parts:
        return "fixture-dependency"
    if "robot" in parts:
        return "reference-runner"
    return "review-required"



def upstream_revision(root: Path) -> str:
    checkout = root.resolve()
    try:
        result = subprocess.run(["git", "-C", str(checkout), "rev-parse", "HEAD"],
                                capture_output=True, text=True, check=True)
    except (OSError, subprocess.CalledProcessError) as exc:
        raise ValueError("upstream regression pack must be a Git checkout") from exc
    revision = result.stdout.strip()
    if len(revision) not in (40, 64) or any(c not in "0123456789abcdef" for c in revision):
        raise ValueError("invalid upstream Git revision")
    return revision


def inventory(root: Path, revision: str | None = None) -> dict:
    if not root.is_dir():
        raise ValueError(f"not a directory: {root}")
    cases = []
    for path in sorted(root.rglob("*")):
        if path.is_symlink():
            raise ValueError(f"symlink in regression pack: {path}")
        if not path.is_file() or path.suffix.lower() not in EXTENSIONS:
            continue
        relative = path.relative_to(root).as_posix()
        content = path.read_bytes()
        cases.append({
            "path": relative,
            "sha256": hashlib.sha256(content).hexdigest(),
            "bytes": len(content),
            "kind": path.suffix.lower().lstrip("."),
            "classification": classify(relative),
            "status": "not-converted",
        })
    if not cases:
        raise ValueError("no recognised Robot Framework fixture files")
    return {"schema": 1, "source": str(root.resolve()), "revision": revision, "conversionCertified": False,
            "files": cases, "count": len(cases)}


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="path to official Robot Framework atests checkout")
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    manifest = inventory(args.source, revision=upstream_revision(args.source))
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    print(f"Inventoried {manifest['count']} files; zero converted or certified.")


if __name__ == "__main__":
    main()
