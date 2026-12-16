"""Batch differential diagnostics for a pinned Robot Framework acceptance checkout.

Consumes the inventory manifest, executes fixture dependencies only, and writes
an atomic, resumable report. This does not certify execution or AST parity.
"""
import argparse
import hashlib
import json
import os
import subprocess
import sys
import tempfile
from collections import Counter
from pathlib import Path

from parser_differential import compare

ALLOWED_KINDS = {"robot", "resource"}
ALLOWED_CLASSIFICATIONS = {"fixture-dependency"}


def candidates(manifest: dict, root: Path) -> list[tuple[str, Path]]:
    """Reject unsafe paths and retain deterministic, runnable fixture inputs."""
    if manifest.get("schema") != 1 or not isinstance(manifest.get("files"), list):
        raise ValueError("unsupported inventory schema")
    if not manifest.get("revision"):
        raise ValueError("inventory is missing upstream revision")
    base = root.resolve(strict=True)
    selected = []
    seen = set()
    for entry in manifest["files"]:
        name = entry["path"]
        relative = Path(name)
        if (relative.is_absolute() or ".." in relative.parts or
                "\\" in name or name in seen):
            raise ValueError(f"unsafe or duplicate inventory path: {name}")
        seen.add(name)
        if (entry.get("classification") not in ALLOWED_CLASSIFICATIONS or
                entry.get("kind") not in ALLOWED_KINDS):
            continue
        target = (base / relative).resolve(strict=True)
        if not target.is_relative_to(base) or not target.is_file():
            raise ValueError(f"fixture escapes checkout: {name}")
        digest = entry.get("sha256")
        if not isinstance(digest, str) or len(digest) != 64:
            raise ValueError(f"missing SHA-256 fixture digest: {name}")
        if hashlib.sha256(target.read_bytes()).hexdigest() != digest:
            raise ValueError(f"fixture differs from inventory: {name}")
        selected.append((name, target))
    return sorted(selected)


def binary_fingerprint(executable: Path) -> str:
    """Bind resumable evidence to the exact native executable bytes."""
    digest = hashlib.sha256()
    with executable.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def inventory_fingerprint(manifest: dict) -> str:
    """Bind resumed results to the full inventory, not only the Git revision."""
    data = json.dumps(manifest["files"], sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(data.encode("utf-8")).hexdigest()


def run_batch(manifest: dict, root: Path, executable: Path, limit: int = 0,
              previous: dict | None = None) -> dict:
    selected = candidates(manifest, root)
    executable_fingerprint = binary_fingerprint(executable)
    if limit < 0:
        raise ValueError("limit must be non-negative")
    if limit:
        selected = selected[:limit]
    prior = {}
    if previous is not None:
        if (previous.get("schema") != 1 or
                previous.get("revision") != manifest["revision"] or
                previous.get("root") != str(root.resolve()) or
                previous.get("inventoryFingerprint") != inventory_fingerprint(manifest) or
                previous.get("binaryFingerprint") != executable_fingerprint):
            raise ValueError("resume report does not match checkout and revision")
        prior = {item["path"]: item for item in previous["results"]
                 if item.get("diagnosticParity") is True}
    results = []
    for name, path in selected:
        if name in prior:
            results.append(prior[name])
            continue
        try:
            outcome = compare(path, executable)
            outcome["path"] = name
        except (OSError, ValueError, TimeoutError, subprocess.SubprocessError) as exc:
            outcome = {"path": name, "diagnosticParity": False,
                       "infrastructureError": str(exc), "nativeExecutionCertified": False}
        results.append(outcome)
    counts = Counter("match" if item["diagnosticParity"] else "mismatch" for item in results)
    return {"schema": 1, "revision": manifest["revision"],
            "inventoryFingerprint": inventory_fingerprint(manifest),
            "binaryFingerprint": executable_fingerprint,
            "root": str(root.resolve()), "selected": len(selected),
            "matched": counts["match"], "mismatched": counts["mismatch"],
            "nativeExecutionCertified": False, "astParityCertified": False,
            "results": results}


def atomic_json(path: Path, report: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temp_name = None
    try:
        with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8",
                                         dir=path.parent, prefix=".regression-",
                                         suffix=".tmp", delete=False) as handle:
            temp_name = handle.name
            json.dump(report, handle, indent=2)
            handle.write("\n")
        os.replace(temp_name, path)
    finally:
        if temp_name and os.path.exists(temp_name):
            os.unlink(temp_name)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--inventory", type=Path, required=True)
    parser.add_argument("--root", type=Path, required=True)
    parser.add_argument("--gorobot", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--limit", type=int, default=0, help="first N fixtures; 0 means all")
    parser.add_argument("--resume", action="store_true")
    args = parser.parse_args()
    if not args.gorobot.is_file():
        parser.error("GoRobot executable not found")
    manifest = json.loads(args.inventory.read_text(encoding="utf-8"))
    previous = (json.loads(args.output.read_text(encoding="utf-8"))
                if args.resume and args.output.exists() else None)
    report = run_batch(manifest, args.root, args.gorobot, args.limit, previous)
    atomic_json(args.output, report)
    print(f"Compared {report['selected']} fixtures: "
          f"{report['matched']} matched, {report['mismatched']} mismatched")
    return 1 if report["mismatched"] else 0


if __name__ == "__main__":
    sys.exit(main())
