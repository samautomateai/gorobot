# M2 upstream Robot Framework regression-pack migration

Source: the official Robot Framework repository's `atest/` acceptance-test tree at the **exact pinned upstream revision**. The upstream checkout and revision must be recorded before using its results as evidence. No complete upstream checkout has been imported into this repository.

Run `python3 engineering/regression_inventory.py /path/to/robotframework/atest --output build/robotframework-atest-inventory.json` to create a deterministic, SHA-256-indexed backlog of `.robot`, `.resource`, `.tsv` and `.rst` files. The inventory **does not** claim that the files have been converted, executed or passed.

Conversion policy: preserve each upstream fixture's relative path, semantics, dependencies and expected diagnostics; classify parser-only versus runtime-dependent cases; add differential reference tests against pinned Robot Framework 7.5.1; implement native Go parsing for the supported subset; record failures and exclusions explicitly. Never turn reference-only tests into native-execution certification.

The complete acceptance pack spans parsing, execution, libraries, tooling and platform-dependent behaviour. M2 owns parser/grammar cases; runtime and library cases belong to later milestones. A bulk file copy is not a compatibility implementation.

Acceptance requires an exact upstream revision and licence review, complete inventory, traceability for each applicable case, reproducible differential execution and green quality gates. Until then all imported cases are **not-converted** by default.

The inventory command now records the upstream Git HEAD revision and rejects directories without a Git checkout. Keep the revision and file hashes alongside every subsequent conversion report. A pinned revision alone does not prove a clean working tree or that the checkout matches an official upstream tag; verify both before certification.

## First upstream-derived native parser regression

`internal/syntax/parser_test.go::TestUpstreamTestTagsStructure` adapts the short upstream Robot Framework **v7.5.1** fixture `atest/testdata/tags/test_tags.robot`. It checks native Go section and cell preservation for suite-level `Test Tags` and per-test `[Tags]`. This is **structural parsing only**: it does not yet validate semantic tag inheritance, execution or complete differential parity. The upstream acceptance runner `atest/robot/tags/test_tags.robot` exercises those behaviours and remains pending conversion.

## Classification rules

Inventory records now distinguish `reference-runner` (under `robot/`), `fixture-dependency` (under `testdata/`, `testresources/` or `resources/`) and `review-required`. These are conservative path-based classifications, **not** statements that tests are converted or runnable natively. Conversion status stays `not-converted` until verified independently. Do not count runner and fixture files as equivalent test cases.

## First differential diagnostic probe

Build `go build -o build/gorobot ./cmd/gorobot` and install `compatibility/requirements.txt`, then run `python3 compatibility/parser_differential.py --gorobot build/gorobot --output build/parser-differential.json compatibility/fixtures/smoke.robot`. This compares only whether the pinned Robot parser and native parser report errors. It does **not** assert AST equality, diagnostic-message equality or execution compatibility. The reference error traversal must be broadened to nested AST nodes before it can serve as an acceptance gate. This probe is intentionally not added to required CI yet.

## Nested reference syntax diagnostics

The differential probe now traverses nested Robot Framework AST nodes, collecting node-level and token-level errors, with unit tests for nested syntax errors. The checker still compares error presence only: exact diagnostics, source spans, AST shape and execution semantics are outside its present scope. It remains an exploratory tool rather than a required compatibility gate.

The differential probe now fails closed if GoRobot returns an unexpected exit code (for example, CLI usage error 2), rather than treating any non-zero process result as a valid syntax rejection. Inputs and executable existence are checked before comparison. This is necessary but not sufficient for a formal AST parity gate.

## Batch differential execution (M2)

A new batch runner consumes the deterministic upstream inventory and evaluates `.robot` and `.resource` fixture dependencies only. It deliberately excludes upstream acceptance runner files, README files and other resources, which require different execution semantics. The runner checks paths against traversal and symlink escape, records every mismatch, writes JSON atomically, and supports resuming the same pinned revision.

```bash
python3 engineering/regression_inventory.py /src/robotframework/atest --output build/upstream-inventory.json
go build -o build/gorobot ./cmd/gorobot
python3 compatibility/regression_batch.py --inventory build/upstream-inventory.json --root /src/robotframework/atest --gorobot build/gorobot --output build/upstream-differential.json --limit 100
# Continue or broaden the same revision, retaining completed results:
python3 compatibility/regression_batch.py --inventory build/upstream-inventory.json --root /src/robotframework/atest --gorobot build/gorobot --output build/upstream-differential.json --resume
```

Exit 1 means at least one diagnostic mismatch; zero means only error-presence agreement for the selected files, **not** AST or runtime parity. The batch report records mismatches and explicitly sets both certification flags false. The `--limit` switch is useful for incremental investigation; a partial report is not complete upstream coverage.

## Integrity and CI gate

The batch runner now checks every selected fixture's SHA-256 against the inventory before comparison and binds resume reports to a fingerprint of the complete inventory. Modifying a fixture after inventory creation, or resuming against a changed manifest even at the same revision, fails closed. This prevents misleading reuse of earlier comparison results.

The CI reference job now runs the M2 diagnostic probe against the repository's existing smoke fixture and uploads its JSON evidence. This is a narrow error-presence gate, not full upstream regression coverage or AST equivalence. Full upstream batch execution remains operator-driven until the official checkout and case expectations are integrated.

## Structural AST projection and mismatch reports

The pinned reference harness now produces a schema-2 AST comparison report with bounded, deterministic structural differences. Each mismatch includes a JSON-pointer-style path (for example `/tests/0/calls/1/arguments/0`), reason, reference value and native value. The comparison covers declarations, keyword calls (including assignments and source lines) and the existing supported control-block projection. It does **not** claim to compare every RF AST node or certify execution. The existing reference CI job runs this projection comparison and fails on differences.

Run `python compatibility/parser_reference.py --binary build/gorobot --output build/ast-parity.json` to compare the maintained fixtures, or repeat `--fixture PATH` for specific upstream fixtures. Invalid native output and non-zero parser exit codes are recorded as failures, not matches. The report retains explicit false certification flags until full upstream coverage is demonstrated.

## Batch structural AST regression

The structural AST projection can now run across the entire pinned fixture-dependency inventory with content-integrity verification and resumable, atomic JSON reporting. Unlike the error-presence differential, this checks declaration names, kinds and lines, keyword calls and assignments, and supported control-flow block structure, retaining exact mismatch paths. The report explicitly records the projection and does not certify full AST or execution parity.

```bash
python compatibility/ast_regression_batch.py --inventory build/upstream-inventory.json --root /src/robotframework/atest --gorobot build/gorobot --output build/upstream-ast.json --limit 100
python compatibility/ast_regression_batch.py --inventory build/upstream-inventory.json --root /src/robotframework/atest --gorobot build/gorobot --output build/upstream-ast.json --resume
```

Upstream fixture dependencies may contain syntax outside the currently supported Go parser. Such files are recorded as mismatches, not silently skipped or counted as compatible. The batch runner is an investigation and conversion tool, not a release gate until the official corpus has been pinned, exercised and triaged.

## Evidence identity correction

The M1 evidence validator uses fixture basenames, while M2 batch reports retain checkout-relative paths. The default scoped AST report now emits basenames to preserve the existing M1 evidence contract; explicit upstream batch comparisons continue to retain their own relative path identity. This keeps the established CI evidence gate strict rather than weakening validation.

## Settings and variables AST projection (experimental)

A separate `compatibility/ast_declarations.py` projection now extracts semantic setting and variable tokens from the official RF parser and compares them with the native JSON model, retaining source lines and argument order. This is intentionally not yet added to the strict CI parity gate: the upstream corpus must first establish which setting token variants and continuation semantics are supported. The module and its unit tests provide a concrete starting point for closing those gaps without changing the established M1 evidence contract.

## Enforced M2 declaration parity

The settings and variables projection is now an executable, strict CI gate against the pinned Robot Framework 7.5.1 parser. It compares semantic names, ordered values and source lines for `compatibility/fixtures/variables.robot`, with actual reference-model tests for suite settings and scalar/list/dictionary variables. Parser failures, invalid native JSON and reference syntax errors fail closed. Evidence is uploaded as `m2-declarations.json` in the reference artifact. This is **scoped AST parity**, not full-language AST or execution certification. Expand fixture coverage only with verified upstream expectations.

## Nested control-flow AST body parity

The structural AST projection now compares keyword calls **inside** IF/FOR/WHILE/TRY/GROUP bodies and their branches, not only the control-block outlines. Each nested call is compared for keyword name, arguments, assignments and line number. The existing reference CI parser gate exercises the maintained control-flow fixture; regressions now report paths into nested bodies such as `/tests/0/blocks/0/body/0/name`. This remains a scoped projection and does not imply support for every statement type.

## Native control-flow correctness

The Go AST builder now explicitly enforces TRY branch ordering: EXCEPT branches precede an optional ELSE, and FINALLY can only terminate the branch sequence. It rejects EXCEPT or ELSE after FINALLY, duplicate ELSE, and EXCEPT after ELSE. Native regression tests cover valid and invalid transitions and nested TRY/IF ownership. This fixes a native parser acceptance gap independently of the reference projection; it does not certify all RF control-flow syntax.

## Shared native/reference fixture contracts

Go parser tests now read the same two M2 declaration fixtures as the Python reference parity gate. They verify exact declaration names and source-position availability. This prevents the Go-only tests and Python-only tests from silently drifting onto different examples. The executable fingerprint also binds resumable reports to the precise binary bytes; mismatches are retried on resume.
