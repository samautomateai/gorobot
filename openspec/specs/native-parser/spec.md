# Native parser

## Purpose

Define native Robot Framework parsing and differential compatibility evidence.

## Requirements

### Requirement: Native parsing
The parser SHALL parse supported Robot Framework source without launching Python.

#### Scenario: Inspect a supported suite
- **WHEN** a supported suite is passed to the parse command
- **THEN** the command emits a JSON semantic model with source positions

### Requirement: Explicit compatibility scope
The project SHALL compare declared supported syntax against the pinned official reference parser.

#### Scenario: Differential mismatch
- **WHEN** a candidate differs within the declared comparison scope
- **THEN** the compatibility gate fails and publishes evidence
