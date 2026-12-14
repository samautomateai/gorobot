"""Fail closed on unapproved SPDX package licence declarations."""
import json
import sys

ALLOWED = {"Apache-2.0", "MIT", "BSD-2-Clause", "BSD-3-Clause", "ISC", "0BSD", "Python-2.0", "PSF-2.0", "Zlib", "Unlicense", "CC0-1.0"}

def check(document, evidence=(), robot_license=None):
    approved = {(e["repository"], e["ref"]): e["license"] for e in evidence}
    packages = document.get("packages")
    if not isinstance(packages, list) or not packages:
        raise ValueError("missing package inventory")
    rejected = []
    for package in packages:
        declared = package.get("licenseDeclared", "NOASSERTION")
        if declared == "NOASSERTION":
            name = package.get("name")
            version = package.get("versionInfo")
            purls = {r.get("referenceLocator") for r in package.get("externalRefs", []) if r.get("referenceType") == "purl"}
            if f"pkg:github/{name}@{version}" in purls:
                declared = approved.get((name, version), declared)
            elif name == "robotframework" and version == "7.5.1" and "pkg:pypi/robotframework@7.5.1" in purls:
                declared = robot_license or declared
            elif name == "github.com/samautomateai/gorobot" and "pkg:golang/github.com/samautomateai/gorobot" in purls:
                declared = package.get("licenseConcluded", declared)
            elif name == "." and package.get("SPDXID") == "SPDXRef-DocumentRoot-Directory-." and package.get("primaryPackagePurpose") == "FILE" and not purls:
                continue
        if declared not in ALLOWED:
            rejected.append((package.get("name", "<unnamed>"), declared))
    return rejected

if __name__ == "__main__":
    with open(sys.argv[1], encoding="utf-8") as stream:
        document = json.load(stream)
    with open("engineering/data/licence-evidence.json", encoding="utf-8") as stream:
        evidence = json.load(stream)
    from importlib.metadata import metadata
    rf = metadata("robotframework")
    if rf["Version"] != "7.5.1":
        raise ValueError("unexpected Robot Framework version")
    expression = rf.get("License-Expression")
    if not expression and "License :: OSI Approved :: Apache Software License" in (rf.get_all("Classifier") or []):
        expression = "Apache-2.0"
    rejected = check(document, evidence, expression)
    for name, licence in rejected:
        print(f"Review required: {name}: {licence}")
    sys.exit(bool(rejected))
