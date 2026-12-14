# Native execution

## Purpose

Define native Go execution of Robot Framework suites and the evidence required before execution compatibility is claimed.

## Requirements

### Requirement: Native suite execution
The run command SHALL execute supported suites, resources, user keywords, control structures and native libraries without launching Python.

#### Scenario: Execute a suite
- **WHEN** a suite file or directory is passed to `gorobot run`
- **THEN** tests are executed natively, a Robot Framework compatible output.xml is written and the return code equals the number of failures capped at 250

### Requirement: Execution differential evidence
The project SHALL compare native per-test status, message and tags against the pinned official Robot Framework reference for every execution fixture.

#### Scenario: Execution mismatch
- **WHEN** native execution differs from the reference in status, message, tags or return code for a declared fixture
- **THEN** the execution-parity CI gate fails and publishes JSON evidence of every mismatch

### Requirement: No unsupported certification
Execution features without passing differential evidence MUST NOT be recorded as certified.

#### Scenario: Unverified feature
- **WHEN** a feature has native tests but no passing execution-parity evidence
- **THEN** the progress ledger records it as implemented and uncertified
