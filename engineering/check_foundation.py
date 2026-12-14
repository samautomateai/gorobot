"""Verify the minimum M0 foundation inventory against tracked Git files.

This does not certify completeness against an external source archive.
"""
from pathlib import Path
import subprocess
import sys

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
SOURCE_PREFIXES = ("cmd/", "internal/", "compatibility/", "engineering/")


def check(root: Path, tracked: set[str]) -> list[str]:
    problems = []
    for name in REQUIRED:
        if name not in tracked:
            problems.append(f"not tracked: {name}")
        elif not (root / name).is_file():
            problems.append(f"missing working-tree file: {name}")
        elif (root / name).stat().st_size == 0:
            problems.append(f"empty required file: {name}")
    for prefix in SOURCE_PREFIXES:
        if not any(name.startswith(prefix) and name.endswith((".go", ".py")) for name in tracked):
            problems.append(f"no tracked Go/Python source: {prefix}")
    return problems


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
    print("External source-import completeness is NOT certified.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
