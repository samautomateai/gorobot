"""Inventory an upstream Robot Framework acceptance pack without changing fixtures.

The upstream checkout is supplied by the operator; no network fetch is performed.
A manifest is a conversion backlog, not evidence of GoRobot parser parity.
"""
import argparse
import hashlib
import json
from pathlib import Path

EXTENSIONS = {".robot", ".resource", ".tsv", ".rst"}


def inventory(root: Path) -> dict:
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
            "status": "not-converted",
        })
    if not cases:
        raise ValueError("no recognised Robot Framework fixture files")
    return {"schema": 1, "source": str(root.resolve()), "conversionCertified": False,
            "files": cases, "count": len(cases)}


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="path to official Robot Framework atests checkout")
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    manifest = inventory(args.source)
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    print(f"Inventoried {manifest['count']} files; zero converted or certified.")


if __name__ == "__main__":
    main()
