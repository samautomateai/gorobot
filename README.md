# GoRobot

Native Go automation framework targeting Robot Framework 7.5.1. Suites,
variables, control flow and the standard libraries run in Go; Python is used
only as an optional keyword provider for Python libraries, variable files and
listeners.

## Usage

```
gorobot run [options] PATH...       # execute suites (output.xml, log.html, report.html)
gorobot rebot [options] OUTPUT...   # regenerate or combine results
gorobot parse FILE                  # dump the parsed model as JSON
gorobot --version
```

Common options mirror `robot`: `--test`, `--suite`, `--include`, `--exclude`,
`--variable`, `--variablefile`, `--argumentfile`, `--outputdir`, `--output`,
`--log`, `--report`, `--xunit`, `--loglevel`, `--dryrun`, `--rerunfailed`,
`--exitonfailure`, `--skip`, `--skiponfailure`, `--settag`, `--randomize`,
`--listener`, `--pythonpath`, `--console`. Run `gorobot` without arguments for
the full list.

## Status

- Native engine: suites, directories, `__init__` files, resources, user keywords
  (all argument kinds, embedded arguments, RF 7.3 typed variables), `FOR`,
  `WHILE`, `IF`/inline `IF`, `TRY`/`EXCEPT`, `VAR`, `GROUP`, `RETURN`, `BREAK`,
  `CONTINUE`, setups/teardowns, templates, timeouts, skip and continue-on-failure.
- Native libraries: BuiltIn, Collections, String, OperatingSystem, DateTime,
  Process and Remote.
- Python keyword libraries, Python/YAML variable files and Python listeners run
  through a JSON-lines provider bridge (no Robot Framework installation needed).
- Every change is checked by the `execution-parity` CI job, which runs the
  fixtures in `compatibility/execution` on both Robot Framework 7.5.1 and
  GoRobot and compares per-test status, message, tags and the return code.

Not yet available: Robot Framework's own log/report HTML format (native
log/report are GoRobot designs; `rebot` from Robot Framework accepts GoRobot's
output.xml), the XML/Telnet/Screenshot/Dialogs libraries, JavaScript/TypeScript
providers, localisation, parallel execution and the execution server. See
`docs/development/native-execution.md` and `engineering/data/progress.json`.

## Licence

GoRobot is licensed under the [Apache License 2.0](LICENSE).
