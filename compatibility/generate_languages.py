"""Dump Robot Framework's built-in language translations as JSON.

Usage: python compatibility/generate_languages.py [OUTPUT]

The output is embedded by internal/syntax so localisation matches the
reference implementation exactly. CI regenerates it with the pinned Robot
Framework and fails when the committed file differs.
"""

import json
import sys

from robot.conf.languages import En, Language


def entry(lang):
    return {
        "code": lang.code,
        "name": lang.name,
        "headers": {k: v for k, v in lang().headers.items() if k},
        "settings": {k: v for k, v in lang().settings.items() if k},
        "bdd": sorted(lang().bdd_prefixes),
        "true": sorted(lang.true_strings),
        "false": sorted(lang.false_strings),
        "deprecations": {k: v[0] for k, v in sorted(lang.deprecations.items())},
    }


def main():
    langs = [entry(c) for c in Language.__subclasses__()]
    out = json.dumps(langs, indent=1, ensure_ascii=False, sort_keys=True) + "\n"
    if len(sys.argv) > 1:
        with open(sys.argv[1], "w", encoding="utf-8", newline="\n") as f:
            f.write(out)
    else:
        sys.stdout.write(out)


if __name__ == "__main__":
    main()
