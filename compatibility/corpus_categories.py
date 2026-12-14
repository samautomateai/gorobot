"""Aggregate official upstream AST mismatches by actionable syntax category."""
import argparse
import json
from collections import Counter, defaultdict
from pathlib import Path

CATEGORIES = (
    ("native-parse", ("native parse failed",)),
    ("source-position", ("/line",)),
    ("keyword-calls", ("/calls",)),
    ("nested-control-flow", ("/blocks",)),
    ("test-declarations", ("/tests",)),
    ("keyword-declarations", ("/keywords",)),
)


def category_for(item):
    error = str(item.get("error", "")).lower()
    if "native parse" in error or item.get("exitCode") is not None:
        return ["native-parse"]
    if error:
        return ["infrastructure-or-reference"]
    categories = set()
    for diff in item.get("differences", []):
        path = diff.get("path", "")
        if path.endswith("/line"):
            categories.add("source-position")
        elif "/blocks" in path:
            categories.add("nested-control-flow")
        elif "/calls" in path:
            categories.add("keyword-calls")
        elif "/tests" in path:
            categories.add("test-declarations")
        elif "/keywords" in path:
            categories.add("keyword-declarations")
        else:
            categories.add("other-ast")
    return sorted(categories) or (["matched"] if item.get("matched") else ["unclassified"])


def summarise(report):
    counts = Counter()
    examples = defaultdict(list)
    for item in report["results"]:
        for category in category_for(item):
            counts[category] += 1
            if len(examples[category]) < 12:
                examples[category].append(item["path"])
    return {"schema": 1, "revision": report["revision"],
            "binaryFingerprint": report["binaryFingerprint"],
            "selected": report["selected"], "matched": report["matched"],
            "mismatched": report["mismatched"],
            "categories": [{"category": key, "fixtures": counts[key],
                            "examples": examples[key]} for key in sorted(counts)],
            "astParityCertified": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("report", type=Path)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    report = json.loads(args.report.read_text(encoding="utf-8"))
    result = summarise(report)
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
    for entry in result["categories"]:
        print(f'{entry["category"]}: {entry["fixtures"]} fixtures')
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
