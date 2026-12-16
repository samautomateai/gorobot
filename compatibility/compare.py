"""Compare a deliberately limited semantic subset of Robot output XML."""
import argparse
import json
from pathlib import Path
from xml.etree import ElementTree as ET

SEMANTIC = {"suite", "test", "kw", "status", "arg", "assign", "tag", "msg",
            "for", "iter", "if", "branch", "try", "while", "return", "break",
            "continue", "var", "value", "variable", "error", "errors"}
VOLATILE = {"start", "elapsed", "end", "starttime", "endtime", "timestamp",
            "source", "lineno", "id", "generated", "generator", "schemaversion"}


def normalize(node):
    return {
        "element": node.tag,
        "attributes": {k: v for k, v in sorted(node.attrib.items()) if k not in VOLATILE},
        "text": node.text or "" if node.tag in {"arg", "assign", "tag", "msg", "status",
                                               "value", "variable", "error"} else "",
        "children": [normalize(c) for c in node if c.tag in SEMANTIC],
    }


def load(path):
    root = ET.parse(path).getroot()
    if root.tag != "robot" or root.find("suite") is None:
        raise ValueError("expected Robot output with suite")
    return normalize(root)


def compare(reference, candidate):
    left, right = load(reference), load(candidate)
    return {"scope": "semantic XML subset v1", "matched": left == right,
            "reference": left, "candidate": right}


def main():
    p = argparse.ArgumentParser()
    p.add_argument("reference", type=Path)
    p.add_argument("candidate", type=Path)
    p.add_argument("--output", type=Path, required=True)
    args = p.parse_args()
    try:
        result = compare(args.reference, args.candidate)
    except (OSError, ET.ParseError, ValueError) as exc:
        result = {"matched": False, "error": str(exc)}
    args.output.write_text(json.dumps(result, indent=2), encoding="utf-8")
    return 0 if result["matched"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
