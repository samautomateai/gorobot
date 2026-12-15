# Roadmap: integrated tooling and multi-language library SDKs

These milestones start once Robot Framework 7.5.1 execution parity is reached.
They follow the M0-M24 plan in `engineering/data/progress.json` (referred to here as M25 and M26; the catalogue itself is fixed at 25 milestones).

## M25: integrated tooling (modelled on RobotCode)

Goal: GoRobot as an all-in-one test framework, with the editor and analysis
features that [RobotCode](https://github.com/robotcodedev/robotcode) provides
for Robot Framework, implemented natively on GoRobot's own parser, keyword
resolver and libdoc model.

- Language server (LSP): diagnostics, completion, hover, go to definition,
  references, rename, semantic tokens, document symbols and formatting.
- Debug adapter (DAP): breakpoints, stepping through keywords, variable
  inspection and evaluation during execution.
- Static analyzer and linter: the Robot Framework error messages GoRobot already
  reproduces (settings, structures, recommendations) reported without running.
- CLI: discovery, analysis and project configuration (`robot.toml` compatible).

Existing building blocks: `internal/syntax` (lenient parsing with RF errors),
`internal/running` keyword resolution and recommendations, `gorobot libdoc`.

## M26: multi-language library SDKs

Goal: users write keyword libraries in the scripting language they prefer.

- Generalise the JSON-lines provider protocol used by the Python bridge
  (`internal/pybridge`): keyword discovery, argument specs, calls, callbacks
  into BuiltIn, logging, listeners and object references.
- Publish SDKs per language, starting with JavaScript/TypeScript (M10), then
  further languages chosen by the project.
- Each SDK ships parity fixtures run by the execution-parity CI job.
