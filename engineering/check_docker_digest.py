"""Compare the Dockerfile builder pin with the registry's resolved manifest digest."""
import re
import sys
from pathlib import Path


def verify(dockerfile: str, inspect: str) -> None:
    pins = re.findall(r"^FROM\\s+docker\\.io/library/golang:1\\.27\\.5@(sha256:[0-9a-f]{64})\\s+AS\\s+build\\s*$", dockerfile, re.MULTILINE)
    digests = re.findall(r"^Digest:\\s*(sha256:[0-9a-f]{64})\\s*$", inspect, re.MULTILINE)
    if len(pins) != 1 or len(digests) != 1:
        raise ValueError("expected exactly one pinned Go builder and one registry manifest digest")
    if pins[0] != digests[0]:
        raise ValueError(f"Docker builder digest mismatch: pinned={pins[0]}, upstream={digests[0]}")


if __name__ == "__main__":
    try:
        verify(Path(sys.argv[1]).read_text(encoding="utf-8"),
               Path(sys.argv[2]).read_text(encoding="utf-8"))
    except (ValueError, OSError, IndexError) as exc:
        print(f"Docker provenance gate failed: {exc}", file=sys.stderr)
        raise SystemExit(1)
    print("Docker builder pin matches the resolved registry manifest digest.")
