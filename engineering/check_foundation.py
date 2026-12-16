"""Verify the minimum M0 foundation inventory against tracked Git files.

This does not certify completeness against an external source archive.
"""
from pathlib import Path
import subprocess
import sys
import hashlib
import json

REQUIRED = (
    ".github/workflows/ci.yml",
    ".github/workflows/task.yml",
    "AGENTS.md",
    "CLAUDE.md",
    "Dockerfile",
    "LICENSE",
    "Taskfile.yml",
    "compatibility/report.py",
    "compatibility/scope.json",
    "compatibility/requirements.txt",
    "cmd/gorobot-report/main.go",
    "engineering/data/progress.json",
    "engineering/templates/report.html",
    "go.mod",
    "openspec/config.yaml",
    "renovate.json",
    "reports/index.html",
    "reports/ledger.html",
    "reports/roadmap.html",
    "toolchains/runtimes.lock.json",
)
SOURCE_MANIFEST = "engineering/data/source-import-manifest.json"
SOURCE_PREFIXES = ("cmd/", "internal/", "compatibility/", "engineering/")


def check(root: Path, tracked: set[str]) -> list[str]:
    problems = []
    for name in REQUIRED:
        if name not in tracked:
            problems.append(f"not tracked: {name}")
        elif (root / name).is_symlink():
            problems.append(f"symlink required file: {name}")
        elif not (root / name).is_file():
            problems.append(f"missing working-tree file: {name}")
        elif (root / name).stat().st_size == 0:
            problems.append(f"empty required file: {name}")
    for prefix in SOURCE_PREFIXES:
        sources = sorted(name for name in tracked
                         if name.startswith(prefix) and name.endswith((".go", ".py")))
        if not sources:
            problems.append(f"no tracked Go/Python source: {prefix}")
        for name in sources:
            path = root / name
            if path.is_symlink():
                problems.append(f"symlink source file: {name}")
            elif not path.is_file():
                problems.append(f"missing tracked source file: {name}")
            elif path.stat().st_size == 0:
                problems.append(f"empty tracked source file: {name}")
    folded = {}
    for name in sorted(tracked):
        key = name.casefold()
        if key in folded and folded[key] != name:
            problems.append(f"case-insensitive path collision: {folded[key]} / {name}")
        folded[key] = name
    return problems


def verify_import_manifest(root: Path, tracked: set[str]) -> list[str]:
    """Optional external-source baseline; absence is explicitly not approval."""
    manifest_path = root / SOURCE_MANIFEST
    if SOURCE_MANIFEST not in tracked:
        return ["source import baseline absent: external completeness not certified"]
    try:
        data = json.loads(manifest_path.read_text(encoding="utf-8"))
        if data.get("schema") != 1 or not isinstance(data.get("files"), dict) or not data["files"]:
            return ["source import baseline: invalid schema or empty files"]
        problems = []
        if data.get("complete") is not True:
            problems.append("source import baseline: complete=true declaration required")
        if not isinstance(data.get("source"), str) or not data["source"].strip():
            problems.append("source import baseline: source provenance required")
        declared = set(data["files"])
        actual = {name for name in tracked
                  if name.startswith(SOURCE_PREFIXES) and name.endswith((".go", ".py"))}
        missing = sorted(actual - declared)
        if missing:
            problems.append("source import baseline: undeclared tracked sources: " + ", ".join(missing))
        for name, digest in data["files"].items():
            if (not isinstance(name, str) or not name.startswith(SOURCE_PREFIXES)
                    or not name.endswith((".go", ".py"))
                    or "/" not in name or name.startswith("/")
                    or chr(92) in name or any(part in (".", "..") for part in name.split("/"))
                    or not isinstance(digest, str) or len(digest) != 64
                    or any(c not in "0123456789abcdef" for c in digest)):
                problems.append(f"source import baseline: invalid entry {name!r}")
                continue
            if name not in tracked or not (root / name).is_file() or (root / name).is_symlink():
                problems.append(f"source import baseline: missing tracked file {name}")
            elif hashlib.sha256((root / name).read_bytes()).hexdigest() != digest:
                problems.append(f"source import baseline: hash mismatch {name}")
        return problems
    except (OSError, ValueError, TypeError) as exc:
        return [f"source import baseline: unreadable or malformed ({exc})"]


def main() -> int:
    root = Path(__file__).resolve().parent.parent
    output = subprocess.check_output(["git", "ls-files", "-z"], cwd=root)
    tracked = set(output.decode("utf-8").rstrip("\0").split("\0"))
    problems = check(root, tracked)
    for problem in problems:
        print(problem, file=sys.stderr)
    if problems:
        return 1
    print(f"M0 foundation inventory: {len(REQUIRED)} required files and {len(SOURCE_PREFIXES)} source roots verified as tracked and present.")
    manifest_problems = verify_import_manifest(root, tracked)
    for problem in manifest_problems:
        print(problem, file=sys.stderr)
    if manifest_problems and SOURCE_MANIFEST in tracked:
        return 1
    print("External source-import completeness is NOT certified." if SOURCE_MANIFEST not in tracked else "Source import baseline hashes verified; external provenance still requires review.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
