# Native execution (M3–M6, M11, M12 slice)

`gorobot run [options] PATH...` executes Robot Framework suites natively in Go.
Python is never launched for execution.

## Packages

| Package | Responsibility |
| --- | --- |
| `internal/pyexpr` | Python-compatible values (`str`/`repr`, truthiness, equality, ordering) and the expression subset used by `IF`/`WHILE` conditions, `Evaluate`, `Should Be True` and `${{ }}`. Includes `re`, `math`, `os`, `os.path`, `sys`, `string`, `time` and `random` subsets. |
| `internal/variables` | Variable search (`${}`, `@{}`, `&{}`, `%{}`), escapes, item access, slicing, extended syntax, inline evaluation and global/suite/test/local scopes. |
| `internal/running` | Suite model from files, directories, `__init__` files and resources; keyword resolution (exact, embedded, BDD prefixes, full names, search order); argument binding (defaults, varargs, named-only, kwargs, named syntax); control flow (`FOR` all flavours, `WHILE` limits, `IF`/inline `IF`, `TRY`/`EXCEPT` patterns, `BREAK`, `CONTINUE`, `RETURN`, `VAR`, `GROUP`); setups, teardowns, templates, timeouts, skip, continue-on-failure, tag selection; the BuiltIn library. |
| `internal/stdlibs` | Native `Collections`, `String`, `OperatingSystem`, `DateTime`, `Process` and `Remote` (XML-RPC) libraries. |
| `internal/pybridge` | Python keyword provider: a long-lived Python subprocess (JSON-lines protocol) serving Python keyword libraries, Python/YAML variable files and listeners (API v2 and v3 stand-ins), with a minimal `robot.api` / `robot.libraries.BuiltIn` shim and re-entrant callbacks into the native engine. |
| `internal/output` | output.xml (schema 5, consumable by `rebot`), output.xml reader, native log.html/report.html, xUnit and console output (verbose, dotted, quiet, none). |

## Compatibility evidence

`compatibility/execution/` holds execution fixtures. The `execution-parity` CI job
runs every fixture with the pinned Robot Framework reference and with the native
binary, then compares per-test status, message and tags plus the return code
(`compatibility/execution_differential.py`). Any mismatch fails the job and is
published as `m5-execution-differential.json`.

Add a fixture before changing execution semantics, and record the reference
outcome rather than an assumed one.

## Known gaps

- JavaScript and TypeScript keyword providers (M10) are not available.
- Python libraries depending on Robot Framework internals beyond `robot.api` and
  `robot.libraries.BuiltIn` need `GOROBOT_USE_REAL_ROBOT=1` with Robot Framework installed.
- Telnet, Screenshot and Dialogs libraries are not implemented.
- log.html and report.html are native GoRobot designs, not Robot Framework's
  JavaScript log; Robot Framework's `rebot` accepts GoRobot output.xml.
- Python expressions are a documented subset; regular expressions use RE2 semantics
  (no look-around or back-references).
- Built-in languages are supported; custom language modules (Python files given
  to `--language` or `Language:`) are not, and report "No language with name".
- Pre-run/pre-rebot modifiers and Go-native listeners are not implemented.

## Localisation

`internal/syntax/languages.json` is generated from Robot Framework's
`robot.conf.languages` with `python compatibility/generate_languages.py
internal/syntax/languages.json`. CI regenerates it with the pinned reference and
fails on any difference. As in Robot Framework, languages from `--language` and
from `Language:` lines share one process-wide configuration, so BDD prefixes of
any parsed file's language work everywhere.

## Local reference runs

A Robot Framework 7.5.1 checkout can be used for fast local parity checks:
`PYTHONPATH=<checkout>/src python3 compatibility/execution_differential.py
--gorobot <binary> --output out.json <fixtures>`.
