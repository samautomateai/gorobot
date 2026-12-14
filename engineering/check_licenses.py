"""Fail closed on unapproved SPDX package licence declarations."""
import json
import sys

ALLOWED = {"Apache-2.0", "MIT", "BSD-2-Clause", "BSD-3-Clause", "ISC", "0BSD", "Python-2.0", "PSF-2.0", "Zlib", "Unlicense", "CC0-1.0"}

def check(document):
    packages = document.get("packages")
    if not isinstance(packages, list) or not packages:
        raise ValueError("missing package inventory")
    rejected = []
    for package in packages:
        declared = package.get("licenseDeclared", "NOASSERTION")
        if declared not in ALLOWED:
            rejected.append((package.get("name", "<unnamed>"), declared))
    return rejected

if __name__ == "__main__":
    with open(sys.argv[1], encoding="utf-8") as stream:
        rejected = check(json.load(stream))
    for name, licence in rejected:
        print(f"Review required: {name}: {licence}")
    sys.exit(bool(rejected))
