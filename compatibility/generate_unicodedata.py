"""Dump the canonical Unicode data needed for NFC normalization as JSON.

Usage: python compatibility/generate_unicodedata.py [OUTPUT]

Robot Framework normalizes strings to NFC (robot.utils.safe_str). GoRobot has
no dependencies, so the canonical decompositions, combining classes,
primary composites and full case foldings of the reference Python's unicodedata are embedded by
internal/pyexpr. Regenerate it with the reference Python when the Unicode
version needs updating; the file records the unidata_version it came from.
"""

import json
import sys
import unicodedata


def main():
    decomp, ccc, comp, fold = {}, {}, {}, {}
    for cp in range(sys.maxunicode + 1):
        ch = chr(cp)
        if 0xAC00 <= cp <= 0xD7A3:
            continue  # Hangul syllables are handled algorithmically.
        folded, lowered = ch.casefold(), ch.lower()
        if folded != lowered or len(lowered) != 1:
            fold[cp] = folded
        c = unicodedata.combining(ch)
        if c:
            ccc[cp] = c
        d = unicodedata.decomposition(ch)
        if d and not d.startswith("<"):
            parts = [int(x, 16) for x in d.split()]
            decomp[cp] = parts
            if len(parts) == 2 and unicodedata.normalize("NFC", "".join(map(chr, parts))) == ch:
                comp[f"{parts[0]},{parts[1]}"] = cp
    data = {"unidata_version": unicodedata.unidata_version, "decomposition": decomp,
            "combining": ccc, "composition": comp, "casefold": fold}
    out = json.dumps(data, sort_keys=True, separators=(",", ":")) + "\n"
    if len(sys.argv) > 1:
        with open(sys.argv[1], "w", encoding="utf-8", newline="\n") as f:
            f.write(out)
    else:
        sys.stdout.write(out)


if __name__ == "__main__":
    main()
