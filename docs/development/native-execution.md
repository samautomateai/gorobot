# Native execution (M3–M6, M11, M12 slice)

`gorobot run [options] PATH...` executes Robot Framework suites natively in Go.
Python is never launched for execution.

## Packages

| Package | Responsibility |
| --- | --- |
| `internal/pyexpr` | Python-compatible values (`str`/`repr`, truthiness, equality, ordering) and the expression subset used by `IF`/`WHILE` conditions, `Evaluate`, `Should Be True` and `${{ }}`. Includes `re`, `math`, `os`, `os.path`, `sys`, `string`, `time` and `random` subsets. |
| `internal/variables` | Variable search (`${}`, `@{}`, `&{}`, `%{}`), escapes, item access, slicing, extended syntax, inline evaluation and global/suite/test/local scopes. |
| `internal/running` | Suite model from files, directories, `__init__` files and resources; keyword resolution (exact, embedded, BDD prefixes, full names, search order); argument binding (defaults, varargs, named-only, kwargs, named syntax); control flow (`FOR` all flavours, `WHILE` limits, `IF`/inline `IF`, `TRY`/`EXCEPT` patterns, `BREAK`, `CONTINUE`, `RETURN`, `VAR`, `GROUP`); setups, teardowns, templates, timeouts, skip, continue-on-failure, tag selection; the BuiltIn library. |
| `internal/stdlibs` | Native `Collections` and `String` libraries. |
| `internal/output` | output.xml (schema 5, consumable by `rebot`) and verbose console output. |

## Compatibility evidence

`compatibility/execution/` holds execution fixtures. The `execution-parity` CI job
runs every fixture with the pinned Robot Framework reference and with the native
binary, then compares per-test status, message and tags plus the return code
(`compatibility/execution_differential.py`). Any mismatch fails the job and is
published as `m5-execution-differential.json`.

Add a fixture before changing execution semantics, and record the reference
outcome rather than an assumed one.

## Known gaps

- Python, JavaScript and TypeScript keyword libraries (M7–M10) are not available;
  importing them reports `No module named ...` as Robot Framework would for a missing module.
- Standard libraries other than BuiltIn, Collections and String are not implemented.
- log.html and report.html are not generated natively; run `rebot output.xml` to produce them.
- Variable files are supported for JSON only.
- Python expressions are a documented subset; regular expressions use RE2 semantics
  (no look-around or back-references).
- Parallel execution, listeners, pre-run modifiers, `--rerunfailed`, dry-run and
  `--randomize` are not implemented.
